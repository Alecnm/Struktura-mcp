# Scale and Resource Evaluation Results

Date: 2026-12-27

## Setup

Measured with the Go library on two corpora:

- A real 2,053-supported-file PHP application subtree.
- A synthetic 20,000-file Go repository (small package files with one symbol
  each) for deterministic 20k-file scaling checks.

Each run records wall time, peak process RSS from `/proc/self/statm`, disk cache
bytes, and `Index.FootprintBytes()` (heuristic retained-memory estimate).
Ignore directories (`vendor`, `node_modules`, `_ai`, `vendor-rq`) were applied.
`REFRESH_TTL` was zero for the warm search check, so discovery still runs on
every query.

## 2,053-file PHP application

| Operation | Time | Peak RSS | Notes |
|---|---:|---:|---|
| Cold repo map (no cache) | 3.49 s | 153 MB | 2,053 parsed files, 4 warnings |
| Repo map with cache fill | 9.90 s | 178 MB | writes 4.2 MB per-file cache |
| Repo map with warm cache | 6.33 s | 187 MB | per-file gob cache reads |
| Index + first search (warm snapshot/cache) | 2.11 s | 258 MB | index footprint estimate 40.4 MB |
| Warm index search (zero TTL) | 171 ms | 234 MB | discovery/stat refresh included |

## 20,000-file synthetic Go repository

| Operation | Time | Peak RSS | Notes |
|---|---:|---:|---|
| Cold repo map (no cache) | 2.10 s | 95 MB | 20,000 parsed files |
| Repo map with cache fill | 4.08 s | 124 MB | writes 18.2 MB per-file cache |
| Repo map with warm cache | 2.97 s | 165 MB | 18.2 MB cache reused |
| Index + first search (warm snapshot/cache) | 1.39 s | 212 MB | index footprint estimate 30.8 MB, cache 30.1 MB |
| Warm index search (zero TTL) | 864 ms | 325 MB | discovery/stat refresh included |

## Findings and hardening changes

- A naive disk-cache size cap that rescanned the cache directory on every
  write made 20k-file cache fill scale poorly; the store now tracks approximate
  bytes and only scans/prunes oldest entries when the cap is exceeded.
  `DiskStore.GetEntries` reads cache entries concurrently for index refreshes.
- Index retained memory is estimated deterministically by
  `Index.FootprintBytes()`; the MCP pool evicts LRU entries by both entry count
  and estimated bytes (default cap 512 MiB).
- Concurrent pooled index operations are bounded (default 4) with
  `STRUKTURA_MCP_MAX_CONCURRENT_CALLS`; the HTTP `/metrics` endpoint reports pool
  estimated bytes, max bytes, evictions, and the concurrency limit.
- Watcher change batches are bounded (default 200 paths per poll, configurable
  with `STRUKTURA_MCP_WATCH_MAX_PATHS`); deferred paths remain queued for later
  polls and are counted in watcher stats.
- Zero-TTL warm queries still rediscover the tree; callers wanting sub-200 ms
  warm queries on large repositories should set `refresh_ttl_ms` or rely on the
  watcher to refresh only changed paths.

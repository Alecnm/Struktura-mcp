# Deploying struktura-mcp-http

The container image runs the remote Streamable HTTP binary. It requires a
bearer token and at least one canonical allowed root; it fails closed at
startup when either is missing.

## Build

`deploy/Dockerfile` targets release builds where `go.mod` pins a tagged
`github.com/alecnm/struktura` module with no local `replace` directive, and
builds a multi-stage distroless image from public module sources. Tag releases
publish the image automatically to `ghcr.io/<owner>/struktura-mcp-http` with
the release tag and `latest` via `.github/workflows/release.yml`.

Build and tag the image with release metadata:

```bash
docker build \
  -f deploy/Dockerfile \
  --build-arg VERSION=v0.8.0 \
  --build-arg COMMIT="$(git rev-parse --short HEAD)" \
  --build-arg BUILD_DATE="$(date -u +%Y-%m-%dT%H:%M:%SZ)" \
  -t ghcr.io/alecnm/struktura-mcp-http:v0.8.0 .
```

## Run locally

```bash
docker run --rm \
  -p 127.0.0.1:8765:8765 \
  -e STRUKTURA_HTTP_TOKEN='replace-with-a-long-random-token' \
  -v /srv/repos:/repos:ro \
  ghcr.io/alecnm/struktura-mcp-http:v0.8.0 \
  --listen=0.0.0.0:8765 \
  --allow-root=/repos
```

Environment variables and flags:

- `--listen` (default `127.0.0.1:8765`; use `0.0.0.0:8765` in a container).
- `--token` or `STRUKTURA_HTTP_TOKEN` (required).
- `--allow-root` repeatable or `STRUKTURA_HTTP_ALLOWED_ROOTS` comma-separated
  (required; canonicalized, deduplicated, and checked per tool call).
- `--max-indexes` or `STRUKTURA_MCP_MAX_INDEXES` (default 16).
- `--session-timeout` (default `30m`).
- `--watch-interval` or `STRUKTURA_MCP_WATCH_INTERVAL` (default `0` disabled;
  optional background index watcher polling interval).
- `--max-pool-bytes` / `STRUKTURA_MCP_MAX_POOL_BYTES` (default `512 MiB`;
  negative disables the cap).
- `--max-concurrent-calls` / `STRUKTURA_MCP_MAX_CONCURRENT_CALLS` (default `4`;
  negative disables the semaphore).
- `--cache-max-bytes` / `STRUKTURA_MCP_CACHE_MAX_BYTES` (library default
  `512 MiB`; negative disables the cap).
- `--watch-max-paths` / `STRUKTURA_MCP_WATCH_MAX_PATHS` (default `200`;
  negative leaves watcher batches unbounded).
- `--embeddings-file` / `STRUKTURA_MCP_EMBEDDINGS_FILE` — optional local
  embeddings index for offline hybrid search (disabled by default).
- `--semantic-url` / `STRUKTURA_MCP_SEMANTIC_URL` and optional
  `--semantic-token` / `STRUKTURA_MCP_SEMANTIC_TOKEN` — opt-in hybrid semantic
  search provider (disabled by default).

Mount repositories read-only. If callers use `cache_dir`, mount a writable
volume or `emptyDir` at that path; omitting `cache_dir` disables disk caching.
The container runs as the distroless nonroot user with a read-only root
filesystem in the example manifest.

## Health and readiness

- `GET`/`HEAD /healthz` is unauthenticated and returns `200 ok` while the
  process is serving. Other methods return `405`.
- `GET /metrics` requires bearer auth and exposes Prometheus-format pool and
  watcher counters.
- `/mcp` requires `Authorization: Bearer <token>` on every request (including
  session follow-ups). Missing or wrong credentials return `401` with
  `WWW-Authenticate: Bearer realm="struktura"`.
- Use `/healthz` for Kubernetes liveness and readiness probes and load-balancer
  health checks. It reports process liveness only, not upstream repository
  health.
- Terminate TLS at a trusted reverse proxy or service mesh; see
  [`nginx.conf.example`](nginx.conf.example). Keep the upstream listener bound
  to localhost or cluster-internal networking, preserve the `Authorization`
  header, and disable proxy buffering/caching for `/mcp` so standalone SSE
  streams work.

The server uses a 10s read-header timeout, 2m idle timeout, and 5s graceful
shutdown on `SIGINT`/`SIGTERM`. In-flight tool calls keep their pooled indexes
alive until release, then the pool closes.

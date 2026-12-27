# Changelog

## v0.9.1 — 2026-12-27

### Added
- Deterministic corpus expanded to 9 tasks with multi-file Python inventory
  and TypeScript invoice workflows, including impact/related-test assertions.
- `scripts/langreport` for reproducible unsupported-file reports from an
  external corpus manifest (Markdown/JSON, default redacted root names,
  candidate-extension threshold) and policy documentation in
  `docs/real-corpus-evaluation.md` / Struktura `docs/language-coverage.md`.
- 2-run live-agent confirmation recorded in `docs/agent-eval-results.md`:
  18/18 pass parity, provider tokens -7.3%, cost -16.0%, duration -10.1% vs
  baseline; native grep/read 43/85 -> 8/55.

### Changed
- Tightened corpus `min_avg_search_symbol_recall_at_5` gate to 0.90 for the
  9-task corpus; refreshed `docs/benchmark-corpus.md` and
  `docs/retrieval-gates.md`.
- `go.mod` still pins `github.com/alecnm/struktura v0.8.1`.

## v0.9.0 — 2026-12-27

### Added
- Compact model-facing text content for all successful MCP tools while
  preserving full typed responses in MCP `structuredContent`: tab-separated
  search/outline/neighborhood/impact rows, Markdown-like context items, concise
  symbol-body/map headers, and optional warning lines. Tests validate both
  representations and size reduction.
- `scripts/real_corpus_eval.sh`, `docs/real-corpus-evaluation.md`, and
  `scripts/eval -compare-before/-compare-after` Markdown report comparator for
  deterministic corpus and live-agent JSON reports.
- Protocol/host docs updated for `structuredContent` + compact text result
  shape; agent evaluation results updated for the compact-output run.

### Changed
- Live-agent 1-run spot check with compact output: pass parity 9/9, average
  provider tokens 104,498 -> 78,484 (+2.9% vs baseline, previously +37.0%),
  cost 0.0302 -> 0.0250 (-13.8% vs baseline), tool calls 7.78 -> 6.44.
- Follow-up corpus report on XML (14) and CSS (3) unsupported files found no
  material workflow impact; no XML/CSS coverage added.
- `go.mod` still pins `github.com/alecnm/struktura v0.8.1`.

## v0.8.1 — 2026-12-27

### Added
- Expanded deterministic corpus to 7 tasks with multi-file
  YAML/TOML/JSON/Markdown config/docs, Blade component/page, and Vue
  `defineProps`/`defineEmits`/template-expression fixtures; corpus gates and
  docs refreshed.
- Optional developer-machine `scripts/host_cli_smoke.sh` checks installed
  Claude Code/OpenCode/Codex CLIs with temporary home/project directories while
  CI stays hermetic; documented in `docs/host-compatibility.md` and
  `docs/protocol-conformance.md`.
- Real-corpus retrieval and 1-run live-agent spot-check updates after language
  coverage, including the `v0.8.0` ranking regression and `v0.8.1` mitigation
  in `docs/retrieval-eval-results.md` and `docs/agent-eval-results.md`.

### Changed
- `go.mod` pins `github.com/alecnm/struktura v0.8.1`, which deprioritizes
  auxiliary docs/config files in lexical search unless the query explicitly
  mentions docs/config terms. On the same real corpus, retrieval metrics
  returned to Iteration 4 levels (File NDCG@10 0.939, Symbol NDCG@10 0.843,
  context recall 9/9) while keeping Markdown/JSON/YAML/TOML coverage.
- Corpus context evidence recall now matches multi-word section headings and
  qualified keys in item text; gate threshold for symbol Recall@5 adjusted to
  0.85 for the expanded 7-task corpus.
- Live-agent spot check: baseline and MCP each passed 9/9; MCP reduced native
  grep/read calls 17/44 -> 12/23 while provider tokens stayed higher (~37%).

## v0.8.0 — 2026-12-27

### Added
- Host-config launch smoke tests for every generated `struktura-mcp init`
  config (Claude Desktop/Code, Cursor, VS Code, Codex, OpenCode): parse the
  generated JSON/TOML, launch the real compiled stdio binary with its
  command/args/env/cwd, list tools, and call `search_symbols` without `root`.
- Reproducible protocol conformance script `scripts/protocol_conformance.sh`
  and CI `conformance` job covering shared adapter contract, progress,
  cancellation, error semantics, stdio config launches, and Streamable HTTP
  auth/health/multi-root behavior; documented in
  [`docs/protocol-conformance.md`](docs/protocol-conformance.md).
- Retrieval-quality and token/latency regression gates for the deterministic
  corpus: `-gate` / `-gates-file` flags in `scripts/eval`,
  `scripts/eval/testdata/corpus/gates.json`, `scripts/eval_gate.sh`, CI
  `retrieval-gates` job, and [`docs/retrieval-gates.md`](docs/retrieval-gates.md).
- Eval corpus summary now reports average search latency/tokens and max
  per-task context/search/baseline durations.

### Changed
- `go.mod` pins `github.com/alecnm/struktura v0.8.0`, adding Markdown, JSON,
  YAML, and TOML definitions (selected from real-corpus unsupported-file
  reports; a 6-repository sample drops from 132 to 42 unsupported files).
- Refreshed `docs/benchmark-corpus.md` with current corpus metrics and added
  `docs/language-coverage.md` in the Struktura repository.
- CI now runs `conformance` and `retrieval-gates` jobs alongside the race test
  job.

## v0.7.0 — 2026-12-27

### Added
- `struktura-mcp init` config generator for Claude Desktop, Claude Code,
  Cursor, VS Code, Codex, and OpenCode (`--host`, `--name`, `--command`,
  `--root`, `--list`, `all`), plus `STRUKTURA_MCP_DEFAULT_ROOT` for local
  stdio default-root overrides.
- MCP tool annotations (`readOnlyHint`, `idempotentHint`, `openWorldHint`,
  display titles) for all seven tools.
- Monotonic progress notifications when clients send `_meta.progressToken`.
- Context cancellation checks before index open and protocol tests proving a
  canceled call leaves the session and pool usable.
- Vue `<script setup>` `defineProps`/`defineEmits` extraction (typed literals,
  interfaces/type aliases, runtime object/array forms) and Vue template
  expression references (`{{ }}`, `:prop`, `@event`, `v-if`, `v-for`,
  `v-model`, etc.), via Struktura `v0.7.0`.
- Blade template awareness: `.blade.php` component definitions/references,
  directives, echo expressions, inline `@php(...)`, and `@php...@endphp`
  blocks, plus Inertia/Vue page support, via Struktura `v0.7.0`.
- Release workflow `.github/workflows/release.yml` builds prebuilt
  `struktura-mcp`/`struktura-mcp-http` archives + checksums for Linux, macOS,
  and Windows and publishes the HTTP container image to GHCR.
- Host compatibility matrix in [`docs/host-compatibility.md`](docs/host-compatibility.md)
  and tests for annotations, progress, cancellation, and init output.

### Changed
- Upgraded `github.com/modelcontextprotocol/go-sdk` from `v1.3.1` to
  `v1.4.1` (fixes DNS-rebinding, cross-site tool execution, and null-Unicode
  JSON advisories) and moved `go.mod` to Go `1.25.0`.
- `go.mod` pins `github.com/alecnm/struktura v0.7.0`.
- Docker build image updated to `golang:1.25-bookworm`; deploy docs list all
  memory/concurrency/cache/watcher flags.

## v0.6.2 — 2026-12-27

### Added
- Memory-weighted index-pool eviction using deterministic
  `Index.FootprintBytes()`/`FileCount()` estimates; configurable with
  `STRUKTURA_MCP_MAX_POOL_BYTES` / `--max-pool-bytes` (512 MiB default).
- `STRUKTURA_MCP_MAX_CONCURRENT_CALLS` / `--max-concurrent-calls` semaphore
  (default 4) bounding concurrent pooled index operations.
- Disk cache byte cap/pruning (`cache.NewDiskStoreLimited`,
  `DefaultMaxBytes = 512 MiB`, `Input.CacheMaxBytes`,
  `IndexOptions.CacheMaxBytes`, `STRUKTURA_MCP_CACHE_MAX_BYTES`,
  `--cache-max-bytes`) and concurrent batch cache reads
  (`DiskStore.GetEntries`).
- Bounded watcher change batches (`WatchOptions.MaxChangedPaths`, default 200,
  `STRUKTURA_MCP_WATCH_MAX_PATHS`, `--watch-max-paths`) with deferred-path
  stats; deferred paths process on later polls.
- HTTP `/metrics` gauges/counters for pool estimated/max bytes, evictions, and
  max concurrent calls.
- Scale evaluation results in [`docs/scale-eval-results.md`](docs/scale-eval-results.md)
  (2,053-file real tree and 20,000-file synthetic tree).
- Unit tests for cache eviction/cap, batched reads, pool memory eviction,
  concurrency limits, watcher batching, index footprint/cache options, and env
  parsers.

### Changed
- `go.mod` pins `github.com/alecnm/struktura v0.6.1`.
- Cache size pruning only rescans the cache directory when the byte cap is
  exceeded (avoids O(n²) directory scans during 20k-file cache fill).

## v0.5.0 — 2026-12-27

### Added
- PHP receiver-aware method definitions, typed parameter/property bindings,
  member-call qualifiers, inheritance and type references, and typed method
  resolution in the graph (removes ambiguous PHP `status`-style fan-out and
  links related type files such as `GuardContext`/`WorkflowGuardEvaluator`).
- Precision exporter `-import` auto-detection for native precision JSON,
  PrecisionReference JSONL, SCIP JSON, and LSIF JSONL.
- `confidence` fields on impact and context items (`exact`, `inferred`, or
  `mixed`).
- `repomap.FileEmbeddingProvider` and `HashQueryEmbedder` for local/offline
  precomputed embedding files; MCP wiring via
  `STRUKTURA_MCP_EMBEDDINGS_FILE` / `--embeddings-file`.
- Tests for SCIP/LSIF/JSONL imports, PHP type bindings/member qualifiers,
  impact/context confidence, and file-backed hybrid concept search.

### Changed
- `go.mod` pins `github.com/alecnm/struktura v0.5.0`.
- Real-corpus retrieval update: symbol Recall@10 0.815 -> 0.859 and symbol
  NDCG@10 0.827 -> 0.843; `build_context` remains 9/9 full recall.
- Live-agent parity re-check on the same corpus: 18/18 pass for baseline and
  MCP; native glob/grep/read calls reduced from 19/33/77 to 1/15/46; provider
  cost within run-to-run variance.

## v0.4.0 — 2026-12-27

### Added
- Retrieval evaluation metrics in `scripts/eval -corpus`: file/symbol
  Recall@5, Recall@10, and NDCG@10 for `search_symbols`.
- Real-repository retrieval and agent evaluation results in
  [`docs/retrieval-eval-results.md`](docs/retrieval-eval-results.md) and
  [`docs/agent-eval-results.md`](docs/agent-eval-results.md).
- `build_context` anchor diversification, neighbor symbol/signature expansion,
  and context priority improvements.
- Opt-in graph ambiguity damping (`WeightOptions.DampAmbiguity`) for
  neighborhood queries.
- PHP parser extraction for class constants and properties.
- Optional local stdio root resolution: omitted `root` defaults to the server
  working directory; remote HTTP still requires an allowed root.

### Changed
- Natural-language search filters meta-instruction stopwords, applies weighted
  per-term and identifier-in-query boosts, reverse-prefix matching,
  test-file penalties, and same-file affinity.
- Agent-friendly MCP defaults and descriptions: `search_symbols` first for
  targeted questions, smaller token budgets (`search_symbols` 800,
  `file_outline`/`neighborhood`/`impact_analysis` 1000, `build_context` 1400,
  `generate_repo_map` 1500), optional `hops`/budget fields, compact schema
  descriptions, reordered tool registration, and guidance to avoid unnecessary
  broad maps or repeated searches.
- `go.mod` pins `github.com/alecnm/struktura v0.4.0`.

### Results
- Retrieval on the 9-task real corpus: file Recall@10 0.833 -> 0.963, symbol
  Recall@10 0.533 -> 0.815, `build_context` full recall 5/9 -> 9/9.
- Live-agent eval (same 6 repositories, 9 tasks, 2 runs each): pass rate 18/18
  for both baseline and MCP; average provider tokens -3.2%, cost -11.2%, tool
  calls -14.0%; native `glob`/`grep`/`read` calls reduced from 19/33/77 to
  1/8/37; MCP runs used `search_symbols` 28, `symbol_body` 31, and
  `build_context` 6 times with no `generate_repo_map` calls.

## v0.3.1 — 2026-12-27

### Fixed
- Container image build now compiles the tree-sitter cgo bindings in the build
  stage and runs the binary on a glibc-compatible distroless base image.

## v0.3.0 — 2026-12-27

### Changed
- Published as public Go modules; `go.mod` now pins
  `github.com/alecnm/struktura v0.3.0`.
- Removed credentialed module access requirements from CI, container builds, docs,
  and release scripts.
- Removed internal planning notes, environment-specific benchmark fixtures,
  and agent workflow files from the public tree.
- Optional frontend checkout regression test now runs only when
  `STRUKTURA_ENV_SRC` is explicitly set.

## v0.2.0 — 2026-12-27

### Added
- Vue SFC support in Struktura (script/script-setup symbols, component defs,
  template component refs, Vue graph resolution, parser/cache v6).
- Structured `skipped_files` stats on `generate_repo_map`.
- `build_context` and `impact_analysis` library APIs and MCP tools (budgeted
  cross-file context packing, signature/outline/body detail levels, related
  tests, reverse caller impact).
- BM25 + identifier/path tokenized search index persisted in snapshots, with
  lazily cached reusable vectors.
- `hybrid` search mode and optional HTTP semantic provider configuration
  (`STRUKTURA_MCP_SEMANTIC_URL` / `--semantic-url`, optional token).
- Optional background polling watcher per pooled index
  (`STRUKTURA_MCP_WATCH_INTERVAL` / `--watch-interval`), watcher stats, and
  bearer-protected `/metrics`.
- `Index.RefreshPaths` incremental refresh and `refresh_paths` tool argument.
- Optional precision JSON sidecar (`.struktura/precision.json`) with exact vs
  inferred edge confidence, plus Go AST precision exporter
  (`cmd/struktura-precision-export`) with method/type inference and `-import`
  merging for LSP/SCIP bridges.
- Benchmark/eval harness (`scripts/eval`) with fixed corpus and live-agent
  answer eval runner (`-agent-cmd`), plus baseline docs.

### Changed
- Lexical search now uses tokenized BM25 + exact/prefix/path boosts; multi-word
  identifier queries work lexically.
- PHP parser now captures interface declarations; `build_context` deduplicates
  file outlines and diversifies anchors per file.
- Snapshot format v3 includes search index, precision hash, and exact edges.

### Tested
- Real stdio/HTTP subprocess tests and live MCP host connection checks.
- Per-language precision gate: 9 languages at precision/recall 1.000 on the
  labeled fixture.
- Fixed corpus: `build_context` 4/4 with ~53% fewer tokens on comparable tasks.

## v0.1.0
- Initial shared MCP adapter, stdio + Streamable HTTP binaries, root guard,
  five tools, index pool, CI/deploy docs, pinned Struktura v0.1.0.

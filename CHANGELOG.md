# Changelog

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

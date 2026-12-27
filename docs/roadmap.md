# Struktura MCP Roadmap

## Purpose

This roadmap focuses on what makes Struktura MCP worth installing and using with
real coding agents: better retrieval quality, lower token consumption, lower
latency, predictable resource usage, and measurable improvements over built-in
agent tools such as ripgrep/read/LSP.

The current `v0.1.0` server is a solid deterministic context adapter, but it is
still mostly a tree-sitter symbol lookup + basic ranking layer. To become a
competitive agent context server it needs:

1. Complete language coverage for the target codebases (starting with Vue SFCs).
2. Precise definitions/references when an indexer or LSP is available.
3. Hybrid retrieval and budget-aware context packing, not just per-tool search.
4. Incremental, bounded, observable indexing with benchmark-driven tuning.

## Progress

Completed in `v0.2.0`:

- [x] Vue SFC support in Struktura (script/script-setup symbols, component
      definitions, template component references, Vue graph resolution,
      parser/cache version bump) with parser/graph tests and frontend
      regression tests.
- [x] Benchmark/eval harness (`scripts/eval`) with baseline metrics, memory
      RSS, and skipped-file stats.
- [x] Structured skipped-file counts in `generate_repo_map` results.
- [x] Incremental `Index.RefreshPaths` without full rediscovery and persistent
      search snapshot regression coverage.
- [x] `refresh_paths` single-file change notifications wired through the shared
      MCP adapter (stdio + HTTP) for neighborhood/search/context tools.
- [x] BM25 + identifier/path-tokenized search index persisted in index
      snapshots, with lazily cached reusable vectors for deterministic vector
      mode.
- [x] `build_context` and `impact_analysis` library APIs and MCP tools with
      token-budgeted cross-file packing, signature/outline/body detail levels,
      neighborhood hints, and related tests.

- [x] Optional polling watcher per pooled index (`Index.NewWatcher` +
      `PoolOptions.WatchInterval` / `STRUKTURA_MCP_WATCH_INTERVAL`) with stats,
      stdio/HTTP wiring, and bearer-protected `/metrics`.
- [x] Fixed task corpus benchmark (`scripts/eval -corpus`) comparing
      `build_context`/search/impact against literal-search + full-file-read
      baseline, with `docs/benchmark-corpus.md`.
- [x] Optional precision JSON sidecar (`.struktura/precision.json`) merging
      exact reference edges with `confidence: exact` vs `inferred`, plus
      pluggable `SemanticSearchProvider` and `hybrid` search fusion.

- [x] Wired optional HTTP semantic provider configuration into MCP stdio/HTTP
      (`STRUKTURA_MCP_SEMANTIC_URL` / `--semantic-url`, optional token) with
      JSON provider protocol and graceful degradation.
- [x] Added Go precision sidecar exporter
      (`cmd/struktura-precision-export`) generating exact local/package function
      edges for `.struktura/precision.json`; richer LSP/SCIP bridges can emit
      the same schema.

- [x] Per-language precision gate test (`pkg/repomap/precision_metrics_test.go`)
      over the multi-language labeled fixture: all 9 languages currently
      precision=1.000 recall=1.000.
- [x] Live-agent evaluation runner (`scripts/eval -agent-cmd`,
      `docs/agent-eval.md`) with prompt-on-stdin protocol, answer-term success
      checks, token/duration reporting, and fake-agent tests.
- [x] Precision exporter import/merge support (`-import`, `-skip-go`) for
      external LSP/SCIP-bridge JSON references.

- [x] Go precision exporter now resolves local and cross-package method calls
      via receiver, parameter, composite-literal, and constructor-return type
      inference in addition to package function calls.
- [x] Added `docs/precision-sidecar.md` LSP/SCIP bridge schema/merge workflow,
      `CHANGELOG.md` v0.2.0 notes, and `scripts/release-check.sh` local release
      validation script.

- [x] Added a live-agent evaluation runner (`scripts/eval -agent-cmd`) for
      baseline-vs-MCP comparisons on fixed fixture tasks.
- [x] Release boundary: Struktura `v0.2.0` pinned in `go.mod`; public release
      `v0.3.0` published with clean history.

Next planned work: run repeated/larger agent evaluations with token-billing
telemetry, extend the SCIP/LSP bridge converter, and tune watcher/resource
defaults from real workloads.

## Current Baseline (`v0.1.0`)

What is already working:

- Shared adapter for stdio and Streamable HTTP, same tool schemas across
  transports (five in v0.1.0; seven in the current local branch).
- Bounded LRU index pool, refcounted close, persistent per-file cache support,
  token budgets, truncation accounting, warnings.
- Deterministic lexical search, deterministic vector mode, symbol outline,
  one/two-hop neighborhood, exact symbol body.
- Real OpenCode V2 connection verified; real stdio and HTTP process tests pass.
- Go, PHP, JS, TS, and TSX tested across representative projects.
- Warm queries are typically 1-30ms after index build; cold indexing on
  a 2,053-file PHP project was ~3.3s map / ~5.6s first search.

Main gaps observed on real repositories:

- `.vue` files were unsupported in v0.1.0, so large frontend repositories
  skipped their Vue components during symbol search/outline/body. (Resolved in
  `v0.2.0`; see Progress above.)
- `neighborhood` is heuristic and can return large noisy sets (for example,
  Yii `Ticket` model had 138 edges dominated by generic `model()` calls).
- Lexical search is basic; vector mode is deterministic token matching, not
  semantic embeddings, and broad queries can rank generic build/config files.
- No benchmark proving token/latency/task-quality improvement over baseline
  agent tools.
- No structured metrics, request logging, rate limits, or memory-based pool
  eviction.
- Manual `root` argument; no MCP roots/cwd discovery.

## State of the Art and Where Struktura Should Fit

| Layer | State of practice | What Struktura has today | Target |
|---|---|---|---|
| Lexical retrieval | Ripgrep-style streaming; trigram indexes (Zoekt-style); BM25/SPLADE; symbol/path tokenization | Streaming tree-sitter tag search + simple matching | Symbol/path-aware BM25 + fast substring/trigram index with deterministic fallback |
| Structural precision | Tree-sitter tags; LSP; SCIP/LSIF indexes; stack-graphs-like name resolution | Tree-sitter tags + heuristic call/import edges | Tree-sitter default + optional SCIP/LSP precision layer; mark edges exact vs inferred |
| Graph ranking | Personalized PageRank over repo graphs (Aider-style repo maps), import/call graphs, git co-change | Weighted adjacency with chat/changed/git boosts | Budgeted personalized graph ranking with dedupe/confidence and co-change edges |
| Semantic retrieval | AST-aware chunks + code embeddings, hybrid dense+BM25, cross-encoder reranking | Deterministic token-similarity "vector" mode | Keep model-free default; optional external/local embedding index as a pluggable layer |
| Context assembly | Progressive disclosure, symbol signatures before bodies, budget allocation across files, MMR/dedupe, session working set | Per-tool token truncation; no cross-file packing | Budgeted context packer + detail levels + session/diff-aware ranking |
| Indexing/runtime | Incremental watchers/snapshots, compiled queries, mmap/compressed indexes, worker pools | Disk parse cache + in-memory snapshot + worker pool | File-watch/incremental refresh, memory-capped pool, persistent search index, fast single-file refresh |
| Observability/eval | Latency histograms, token/quality benchmarks, regression gates | Unit/contract/subprocess tests only | Benchmark harness + `/metrics` + nightly regression comparison |

Strategic position: **do not try to beat ripgrep on raw text matching or replace
LSP/compiler diagnostics.** Win on deterministic, token-budgeted, graph-aware
context assembly for agents, with optional precision indexes and pluggable
semantic retrieval when configured.

Note: the repository's current hard rule forbids LLM calls and model
credentials inside the server. Embeddings should either be produced by an
external/offline indexer artifact consumed by the server, or be introduced only
after a deliberate architecture/rule change. The default path must stay
deterministic and model-free.

## Success Metrics

These are the metrics every roadmap phase should move and report:

### Token efficiency

- Reduce input tokens needed for equivalent agent task success by 30-50%
  versus baseline `ripgrep` + `read` exploration on a labeled task set.
- Every response strictly honors declared `token_limit`/`token_budget`.
- Context pack output is predictable: signature/outline/body detail levels and
  per-file allocation visible in metadata.

### Speed

- Warm symbol/path search: p50 < 50ms, p95 < 200ms on 2k-file repos.
- Warm outline/body/neighborhood: p95 < 150ms.
- Warm repo map on 2k-file repo: p95 < 500ms with persistent index.
- Single-file change refresh: < 300ms (no full rediscovery).
- Cold first index on 2k PHP files: < 5s (already close).

### Resource usage

- Bounded memory: RSS cap/estimate per pooled index; evict by memory weight,
  not only entry count; default ceiling documented per 10k indexed files.
- Never read more than configured `max_file_size`; skip binary/huge files.
- Cap concurrent index builds/workers; propagate context cancellation and
  deadlines through parsing/search.
- Predictable disk cache cap and eviction for persistent indexes.

### Quality

- 100% of `.vue` SFCs discoverable/indexable with component and script symbols.
- Reference/neighborhood quality measured on labeled fixtures: recall/precision
  targets per language; exact/inferred edge confidence exposed.
- Search quality tracked with Recall@k / NDCG@10 on internal tasks and a public
  code-retrieval benchmark subset.
- Zero regression in golden outputs; deterministic results for same input.

## Roadmap Phases

### Phase 1 — Coverage and Measurement (`v0.2`)

Goal: close the largest real-codebase hole and establish measurement before
optimizing.

Workstreams:

1. **Vue SFC support in Struktura (P0)**
   - Parse `<script>` and `<script setup>` blocks as TS/JS symbols.
   - Index component name, exports, props/emits/composables where detectable.
   - Index template component references at least as file-level references.
   - Skip `<style>`; emit structured warnings only for malformed/unsupported
     blocks.
   - Add regression fixtures from `js-packages` and `next/resources/js`
     (`FlashMessage`, forms, pages) and verify search/outline/neighborhood/body.

2. **Benchmark harness (P0)**
   - Add `scripts/eval/` tasks against fixed representative projects (Go, PHP,
     TS, Vue, legacy PHP) and at least one public fixture.
   - Measure per tool: wall time, p50/p95, token_count, truncation, memory RSS,
     cache hit/miss, output payload bytes.
   - Compare against a documented baseline workflow: ripgrep + read + LSP/agent
     native search on the same tasks.
   - Store machine-readable results and fail CI on large regressions.

3. **Instrumentation basics (P1)**
   - Internal counters for tool calls, index builds, cache hits, refresh TTL
     hits, evictions, parse failures, unsupported extensions, bytes read.
   - Structured request metadata logs without source bodies or tokens.
   - Expose pool size/memory estimate and per-tool timing.

4. **Unsupported/ignored visibility (P1)**
   - Make warnings include a compact skipped-file summary and unsupported
     extension counts in every indexed-tool response or a dedicated index stats
     view.
   - Add `ignore_dirs` guidance/default presets for common monorepos
     (`vendor`, `_ai`, `dist`, `storage`), still explicit/configurable.

Exit criteria:

- Vue fixtures fully indexed and searchable; Vue gap closed.
- Baseline metrics recorded and compared; CI perf/quality regression gate in
  place.
- All existing tests plus new Vue/benchmark tests pass with `-race`.

### Phase 2 — Precision Indexing and Incremental Speed (`v0.3`)

Goal: make graph/search results trustworthy and keep warm paths fast as repos
grow.

Workstreams:

1. **Hybrid precision layer (P1)**
   - Keep tree-sitter as fast default.
   - Add optional ingestion of compiler/LSP-backed index data where available
     (priority: Go and TS; PHP via available indexer or LSP bridge; SCIP/LSIF
     compatible import).
   - Resolve imports/namespaces/classes for Go, PHP, TS/JS to reduce false
     edges; label every reference/edge `exact` vs `inferred`.
   - Expose confidence/edge kind in neighborhood/impact responses.

2. **Graph ranking improvements (P1)**
   - Personalized PageRank seeded by chat/changed/git hints and query matches.
   - Penalize/dedupe generic high-fanout calls (for example repeated `model()`
     call noise in legacy Yii) and cap per-symbol fanout contribution.
   - Add import/dependency graph and module-level summaries.
   - Add optional git co-change graph (files changed together) as a ranking
     boost, not a correctness claim.

3. **Incremental indexing and caching (P1)**
   - Single-file incremental refresh using stat/content-hash; avoid full
     rediscovery on edit.
   - Optional filesystem watcher mode for long-lived HTTP sessions/team daemon.
   - Persist compiled search index (symbols, paths, BM25/trigram terms) and
     reuse across sessions/process restarts.
   - Cache compiled tree-sitter queries and tokenizer results; release buffers.

4. **Resource-bounded runtime (P1)**
   - Memory budget per index/pool with weighted LRU eviction; cap concurrent
     index builds; per-call deadlines and cancellation checks in parse/search.
   - Skip binary files quickly (content sniff + extension), avoid loading whole
     files into memory when not needed.
   - Domain-aware worker sizing (`workers` plus runtime GOMAXPROCS cap).

Exit criteria:

- Labeled Go/PHP/TS fixtures show measurably better reference precision than
  v0.1 heuristic graph.
- Single-file edit refresh under 300ms on a 2k-file repository; persistent index warm
  start avoids full reparse.
- Memory stays within documented cap on large repositories.

### Phase 3 — Hybrid Search and Budgeted Context Packing (`v0.4`)

Goal: maximize useful context per token and make search feel competitive with
modern code retrieval without forcing a model dependency.

Workstreams:

1. **Search engine quality (P1)**
   - Symbol/path tokenization: camelCase, snake_case, kebab-case, prefixes,
     acronyms; path segment boosts; exact-match boosts.
   - BM25 over symbols, file paths, doc comments (and optional README/ADR/docs)
     plus fast substring/regex path; deterministic tie-breaking.
   - Query classifier/rewriter: identifier/path queries stay lexical; natural
     language can expand through graph neighbors, filename/comment tokens, and
     optional semantic index.
   - Response controls: `max_results`, `cursor` pagination, compact fields,
     `detail` level, include/exclude sections.

2. **Optional semantic layer (P2)**
   - AST-aware chunks (symbol boundaries, doc comments, small file summaries).
   - Offline/external embedding index format (file-backed; no secrets in
     server); local ONNX or external sidecar optional.
   - Hybrid retrieval: BM25 + dense candidates fused (RRF) and optional
     reranker; deterministic fallback when index is absent.
   - Keep `mode` explicit and report which backend served results.

3. **Budgeted context packer (P1)**
   - New high-value tool(s), kept minimal, for example:
     - `build_context`: given target/question/budget, assemble signatures,
       outlines, callers/callees, tests, docs across files with explicit
       per-item token costs.
     - `impact_analysis`: reverse dependency/symbol impact set with confidence
       and optional test files.
   - Detail levels: signature → outline → body; prefer signatures first, expand
     only highest-ranked items.
   - Cross-file dedupe, MMR-style diversity, changed/chat/session working-set
     boosts, test/doc inclusion controls.
   - Session-aware context: derive working set from recent tool calls or
     explicit session hints (not persistent across unrelated sessions).

4. **Agent workflow affordances (P2)**
   - MCP prompts/resources for standard flows (repo orientation, change
     impact, review prep).
   - Explainability in results: why an item ranked (path match, graph boost,
     changed hint, cache hit) without leaking source bodies.

Exit criteria:

- On benchmark tasks, `build_context`/search reduces tokens per successful
  task by target margin versus baseline.
- Search quality metrics improve materially over v0.3 lexical/vector baseline.
- Response payload never exceeds budget and pagination works across tools.

### Phase 4 — Agent-Native Operations and Scale (`v0.5` → `v1.0`)

Goal: production-grade internal/team service with zero-friction host setup and
observability.

Workstreams:

1. **MCP integration polish**
   - MCP `roots`/cwd discovery: use client-provided roots or server cwd when
     `root` is omitted/`"."`; canonical root validation remains mandatory for
     HTTP allowed roots.
   - Tool annotations (read-only, idempotent hints), progress notifications for
     long index builds, request cancellation.
   - Zero-config generator/init command for OpenCode, Claude Code/Desktop,
     Cursor, VS Code, Codex configs.

2. **Operational hardening**
   - Prometheus `/metrics` (tool latency, tokens, cache hit ratios, pool
     size/memory, active sessions, parse failures), structured logs with
     redaction, configurable log level.
   - Remote limits: concurrent call caps, per-session quotas, rate limiting,
     allowed `cache_dir` roots policy, request timeouts/load shedding.
   - Multiple read-only bearer tokens / proxy-friendly auth patterns; keep
     fail-closed root guard tests.
   - Release automation: prebuilt binaries, container images, version metadata,
     checksums, install docs.

3. **Scale and operations**
   - Sharded/mmap/lazy on-disk indexes for very large monorepos; background
     warmup; workspace registry for frequently used repos.
   - Index health/doctor command or tool to report stats, skipped files,
     unsupported languages, cache layout, memory usage.

4. **Continuous evaluation**
   - Nightly benchmark on representative repositories + public corpus; compare token savings and
     task success with/without MCP tools; publish trend report.
   - Quality gates per language/framework.

Exit criteria:

- SLOs documented and met; CI release artifacts published on tags.
- Agent benchmark shows statistically meaningful improvement over baseline
  agent exploration.
- A new developer can install, configure a host, and get working context in
  under five minutes.

## Other High-Value Ideas

Prioritized ideas not yet assigned to a phase:

| Priority | Idea | Payoff |
|---|---|---|
| P0 | Vue SFC support | Enables frontend symbol navigation/search |
| P0 | Eval/benchmark harness | Makes every optimization measurable and credible |
| P1 | SCIP/LSP optional precision layer | Exact refs vs heuristic; trustworthy impact analysis |
| P1 | Incremental watcher + persistent search index | Fast warm startup and edits on large repos |
| P1 | Budgeted cross-file context packer | Biggest token-efficiency win for agents |
| P1 | BM25 + symbol/path tokenizer + trigram | Better search speed/quality than streaming scan |
| P1 | Edge confidence + generic-fanout filtering | Fixes noisy Yii/Laravel neighborhoods |
| P2 | Optional local/external embeddings (pluggable) | Better concept search without violating default determinism |
| P2 | Git co-change graph hints | Better ranking for real edit patterns |
| P2 | Test impact mapping | `impact_analysis` can recommend relevant test suites |
| P2 | Blade/Inertia/template awareness | Connects PHP routes/controllers/views/Vue pages |
| P2 | Session working-set context memory | Avoid repeated lookups across multi-step agent tasks |
| P2 | Query explanation/ranking metadata | Trust/debug ranking and tune boosts on real tasks |
| P2 | Workspace registry & MCP roots discovery | Less manual `root` passing across projects |
| P3 | Multi-repo workspace views | Cross-service context for monorepos |
| P3 | Architecture summary/digest cache | Faster onboarding/review context for large repos |

## Anti-Goals

- Do not replace LSP/compiler diagnostics or build/test systems.
- Do not force an LLM/embedding credential into the deterministic default path.
- Do not bloat the tool list; prefer a few composable, budget-aware tools over
  dozens of narrow endpoints.
- Do not build language parsers from scratch; use tree-sitter, SCIP/LSP, and
  framework-aware adapters.
- Do not optimize only cold index speed; warm-query latency, memory, and
  token quality matter more for agents.

## Immediate Next Three PRs

1. [x] **Vue SFC support + frontend regression tests** (largest capability
   gap).
2. [x] **Benchmark harness + baseline metrics + skipped-file stats** (establish
   truth before tuning).
3. [x] **Incremental refresh and persistent symbol/search index** (improve speed
   and resource efficiency on large monorepos before adding more retrieval
   modes).

## Completed Frontier PRs

1. [x] **Refresh integration** — `refresh_paths` single-file change
   notifications wired through shared MCP/HTTP handlers; `Index.RefreshPaths`
   updates files, snapshot, cache, and deletion state incrementally.
2. [x] **BM25 + symbol/path token index** — tokenized identifiers/paths,
   persisted search index in snapshots, deterministic score ordering, cached
   vector representations reused across vector queries.
3. [x] **Budgeted context packer** — `build_context` with detail levels,
   neighborhood/test hints, greedy budget packing/truncation; `impact_analysis`
   with reverse BFS callers and related test detection.

## Next Three PR Candidates

1. **Automatic filesystem watcher** (optional polling watcher per pooled
   index that calls `RefreshPaths` in the background, plus watcher
   health/metrics).
2. **Task benchmark corpus** comparing `build_context`/search token use and
   task success against baseline ripgrep/read/LSP workflows on representative
   fixtures.
3. **Precision index layer** (optional SCIP/LSP import with exact/inferred edge
   confidence) and optional external/local semantic index provider.

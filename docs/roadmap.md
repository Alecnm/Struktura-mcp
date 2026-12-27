# Struktura Roadmap

## Direction

Build a local, deterministic, inspectable code-context tool that measurably goes
beyond native `grep`/`read`/`glob` for coding agents and human developers. The
goal is a tool we can defend with local experiments, study in depth, and use in
real repositories — not popularity or feature-list parity.

## Principles

- **Local and deterministic by default.** No LLM calls or model credentials in
  the library or MCP server. Optional semantic providers are explicit hooks.
- **Token-bounded and structured.** Every response honors a token budget and
  exposes token accounting, truncation, warnings, and file/symbol evidence.
- **Measured against native tools.** Retrieval quality and live-agent utility
  are evaluated on real repositories before and after each change.
- **Precision over breadth.** Prefer accurate definitions, callers, impact, and
  compact useful context over indexing every possible input type.
- **Safety and reproducibility.** Containment, symlink protection, size caps,
  deterministic ordering, and regression tests are part of the product.

## North-Star Measurements

### Retrieval and context quality

Measured by `scripts/eval -corpus` on a real multi-language corpus (Go, PHP,
TypeScript/JavaScript/Vue, Python; 9 workflow tasks; 1,400-token context
budget):

- File Recall@5 / Recall@10 and file NDCG@10 for `search_symbols`
- Symbol Recall@5 / Recall@10 and symbol NDCG@10 for `search_symbols`
- Full file+symbol recall for `build_context` and `impact_analysis`
- Deterministic golden outputs and precision gates

### Live-agent utility

Measured by `scripts/eval -agent-cmd` with repeated runs, isolated configs,
provider usage/cost, and tool-call attribution:

- Task pass rate for baseline native tools vs Struktura MCP
- Provider tokens and cost, wall-clock latency, and tool-call mix
- Per-tool attribution (native `grep`/`read` vs `struktura_*` calls)

Target: equal or better task success at materially lower context cost, or a
clear task-success gain on multi-file workflow tasks — never a regression on
simple tasks.

### Scale, resources, and operations

- Warm symbol search p50 < 50 ms, p95 < 200 ms on 2k-file repos
- Single-file refresh < 300 ms; bounded memory and disk cache eviction
- Fail-closed remote auth, canonical allowed-root containment, deterministic
  limits, and clear error messages

## Completed Iterations

### Iteration 1 — Evaluation harness and real-repository baseline

- Added repeated agent runs, provider token/cost reporting via
  `STRUKTURA_AGENT_METRICS_FILE`, per-tool attribution, per-run results, pass
  rates, and reliable process-group timeout handling.
- Ran baseline vs Struktura MCP on 6 real repositories / 9 tasks / 2 runs per
  task. Result: native tools solved 18/18; MCP did not yet beat them and native
  MCP cost more provider tokens because `generate_repo_map` was called with an
  8k-token map budget on small repos.
- Fixed OpenCode configuration guidance: `"codemode": false` belongs inside
  the `struktura` server entry to expose native tools.
- Details: [`agent-eval-results.md`](agent-eval-results.md).

### Iteration 2 — Retrieval, ranking, and context quality

- Search query analysis: English/meta-instruction stopword filtering with
  single-word fallback, weighted per-query-term boosts, identifier-in-query
  matching, reverse-prefix matching for plural/conjugated query terms, test-file
  penalty, and modest same-file affinity.
- PHP parser now extracts class constants and properties as definitions
  (`TYPE_REFURBISH`, `returnItems`, etc.).
- Graph query path now dampens ambiguous multi-definition references
  (`WeightOptions.DampAmbiguity`) so untyped receiver calls stop flooding
  neighborhoods.
- `build_context` now diversifies anchors (one anchor per symbol, max two per
  file, up to ten anchors), adds top neighbor symbols/signatures as candidates,
  and prioritizes related symbols above giant file outlines.
- Evaluation harness now reports file/symbol Recall@5, Recall@10, and NDCG@10
  for search plus the existing context/baseline comparisons.
- Results on the same 9-task real corpus at 1,400-token context budget:

| Metric | Before | After |
|---|---:|---:|
| File Recall@5 | 0.741 | 0.907 |
| File Recall@10 | 0.833 | 0.963 |
| File NDCG@10 | 0.808 | 0.939 |
| Symbol Recall@5 | 0.452 | 0.704 |
| Symbol Recall@10 | 0.533 | 0.815 |
| Symbol NDCG@10 | 0.548 | 0.827 |
| `build_context` full file+symbol recall | 5/9 | 9/9 |
| Avg context tokens (budget 1,400) | 1,128 | 1,257 |

Details: [`retrieval-eval-results.md`](retrieval-eval-results.md).

### Iteration 3 — Agent utility and MCP cost

- Auto-resolved `root` on local stdio to the server working directory; remote
  HTTP still requires an explicit allowed root.
- Reduced agent-facing defaults and compacted schemas: `search_symbols` 800,
  `file_outline`/`neighborhood`/`impact_analysis` 1000, `build_context` 1400,
  `generate_repo_map` 1500, `symbol_body` `max_lines` 120, `neighborhood` hops 1.
- Reordered tools and rewrote descriptions/instructions to route targeted
  questions to `search_symbols`/`build_context`, multi-symbol questions to one
  `build_context` call, and broad overview requests only to `generate_repo_map`.
- Released Struktura `v0.4.0` and pinned it in the MCP module.
- Re-ran the 9-task real-repository live-agent eval (2 runs each):
  - Pass rate 18/18 vs baseline 18/18
  - Avg provider tokens 79,080 -> 76,511 (-3.2%)
  - Avg provider cost $0.0274 -> $0.0243 (-11.2%)
  - Avg tool calls 7.17 -> 6.17 (-14.0%)
  - Native `glob` 19 -> 1, `grep` 33 -> 8, `read` 77 -> 37
  - MCP tool use: `search_symbols` 28, `symbol_body` 31, `build_context` 6
- Details: [`agent-eval-results.md`](agent-eval-results.md).

### Iteration 4 — Precision, impact, and semantic retrieval

- PHP parser now captures class/interface/trait method receivers, typed
  parameters/properties, member-call qualifiers, inheritance/type references,
  and `TypeBinding` entries; graph resolution uses them to resolve typed PHP
  member calls instead of ambiguous fan-out.
- `struktura-precision-export -import` auto-detects native precision JSON,
  PrecisionReference JSONL, SCIP JSON, and LSIF JSONL.
- `ImpactItem` and `ContextItem` now expose `confidence` (`exact`, `inferred`,
  or `mixed` across contributing edges).
- Added `repomap.FileEmbeddingProvider` + `HashQueryEmbedder` for local/offline
  precomputed embedding files (`STRUKTURA_MCP_EMBEDDINGS_FILE` /
  `--embeddings-file` in MCP); hybrid concept-query test passes without an
  external service.
- Real-corpus retrieval update: symbol Recall@10 0.815 -> 0.859, symbol
  NDCG@10 0.827 -> 0.843; `build_context` remains 9/9 full recall.
- Live-agent parity re-check (same corpus, 2 runs/task): 18/18 pass for both
  baseline and MCP; native `glob`/`grep`/`read` calls 1/15/46 vs 19/33/77;
  provider cost within run-to-run variance.
- Details: [`retrieval-eval-results.md`](retrieval-eval-results.md) and
  [`agent-eval-results.md`](agent-eval-results.md).

## Next Iterations

### Iteration 5 — Scale and resource hardening

- Added deterministic `Index.FootprintBytes()` / `FileCount()`; MCP pool evicts
  by entry count and estimated memory (`STRUKTURA_MCP_MAX_POOL_BYTES`, default
  512 MiB).
- Added `STRUKTURA_MCP_MAX_CONCURRENT_CALLS` semaphore (default 4) bounding
  concurrent pooled index operations; `/metrics` reports estimated bytes, max
  bytes, evictions, and concurrency.
- Added disk cache cap/pruning (`NewDiskStoreLimited`, `CacheMaxBytes` on
  `Input`/`IndexOptions`, `STRUKTURA_MCP_CACHE_MAX_BYTES`, 512 MiB default) and
  concurrent batch cache reads (`DiskStore.GetEntries`).
- Bounded watcher refresh batches (`WatchOptions.MaxChangedPaths`, default 200,
  `STRUKTURA_MCP_WATCH_MAX_PATHS`) with deferred-path accounting; deferred
  paths are processed on later polls.
- Measured 2,053-file real PHP tree and 20,000-file synthetic Go tree; added
  [`scale-eval-results.md`](scale-eval-results.md). Fixed cache pruning to avoid
  directory rescans on every write after the 20k run exposed O(n²) behavior.

### Iteration 6 — Coverage, onboarding, and release polish (complete)

- Vue `<script setup>` `defineProps`/`defineEmits` extraction (typed literals,
  interfaces/type aliases, runtime forms) and template expression references;
  Blade `.blade.php` component/directive/echo/`@php` extraction and Inertia Vue
  page coverage via Struktura `v0.7.0`; parser fixtures/tests added.
- `struktura-mcp init` config generator for Claude Desktop/Code, Cursor,
  VS Code, Codex, and OpenCode, plus `STRUKTURA_MCP_DEFAULT_ROOT`.
- Prebuilt MCP release binaries + checksums for Linux/macOS/Windows and GHCR
  `struktura-mcp-http` image publish in `.github/workflows/release.yml`.
- Read-only/idempotent/closed-world tool annotations, progress notifications
  with client tokens, cancellation checks and session-recovery tests, and
  [`host-compatibility.md`](host-compatibility.md).
- Upgraded MCP SDK to `v1.4.1` (clears reported high-severity advisories) and
  Go to `1.25.0`; docs, changelog, and release notes updated.

### Post-roadmap candidates (complete)

- Host-config launch smoke tests for every generated config and a reproducible
  CI protocol-conformance job (`scripts/protocol_conformance.sh`,
  `conformance` CI job, [`protocol-conformance.md`](protocol-conformance.md)).
- Language coverage expansion driven by real-corpus unsupported-file reports:
  Markdown, JSON, YAML, and TOML extraction in Struktura `v0.8.0`; 6-repository
  sample unsupported files 132 -> 42 ([`language-coverage.md`](https://github.com/Alecnm/Struktura/blob/main/docs/language-coverage.md)).
- Automated retrieval-quality, token, and latency gates in CI
  (`scripts/eval_gate.sh`, corpus `gates.json`, `retrieval-gates` job,
  [`retrieval-gates.md`](retrieval-gates.md)).

### Corpus, host CLI, and real-corpus evaluation pass (complete)

- Expanded the deterministic corpus to 7 tasks with multi-file
  YAML/TOML/JSON/Markdown config/docs, Blade component/page, and Vue
  `defineProps`/`defineEmits`/template-expression fixtures; gates updated and
  corpus docs refreshed.
- Added optional local `scripts/host_cli_smoke.sh` for installed Claude
  Code/OpenCode/Codex CLIs using temp home/project/config directories; CI stays
  hermetic and continues to run all-host config launch smoke.
- Re-ran the real-corpus retrieval and 1-run agent spot check after language
  coverage. `v0.8.0` showed a ranking regression from docs/config competition;
  Struktura `v0.8.1` auxiliary-file penalty restored retrieval NDCG/recall to
  Iteration 4 levels. Agent parity held (9/9), native grep/read dropped
  17/44 -> 12/23, while provider tokens stayed higher (~37%) from tool output
  context. Deltas recorded in
  [`retrieval-eval-results.md`](retrieval-eval-results.md) and
  [`agent-eval-results.md`](agent-eval-results.md).

### Tool-output compaction, coverage review, and reproducible evaluation (complete)

- MCP success results now preserve full typed responses in
  `structuredContent` and return compact budget-aligned text content to the
  model. Agent spotlight: provider tokens +37.0% -> +2.9% vs baseline, cost
  -13.8%, tool calls -20.5%, pass parity 9/9.
- Follow-up unsupported-file report confirmed XML (14) and CSS (3) are not
  material to workflow tasks; no XML/CSS coverage added (`docs/language-coverage.md`).
- Added external real-corpus recipe `docs/real-corpus-evaluation.md`,
  `scripts/real_corpus_eval.sh`, and `scripts/eval -compare-before/-compare-after`
  Markdown report comparator for corpus and agent reports.

### Release confirmation, coverage gate, and corpus expansion (complete)

- Confirmed compact MCP tool output with a 2-run live-agent comparison
  (18/18 parity; provider tokens -7.3%, cost -16.0%, duration -10.1% vs
  baseline; native grep/read 43/85 -> 8/55). Recorded in
  `docs/agent-eval-results.md`; release-to-release comparison uses
  `scripts/eval -compare-before/-compare-after`.
- Added `scripts/langreport` for reproducible unsupported-file reports from an
  external corpus manifest (Markdown/JSON, default redacted roots, candidate
  threshold) and documented the language-addition policy in
  `docs/real-corpus-evaluation.md` / Struktura `docs/language-coverage.md`;
  XML/CSS remain deferred.
- Expanded the deterministic corpus to 9 tasks with multi-file Python
  inventory and TypeScript invoice workflows (including impact/related-test
  assertions); tightened symbol Recall@5 gate to 0.90 and refreshed
  `docs/benchmark-corpus.md` / `docs/retrieval-gates.md`.

### Release tracking and language gate policy (complete)

- Added the release-time 2-run external-corpus check to
  `docs/release.md` and `docs/real-corpus-evaluation.md`. Current 2-run
  compact-output result is favorable (provider tokens -7.3%, cost -16.0%), so
  no further `symbol_body` trimming is planned unless regression appears.
- Added `scripts/langreport` policy and pre-PR/release guidance to both
  repositories' `CONTRIBUTING.md`; public corpus fixture coverage is tested to
  contain no unsupported files. XML/CSS remain deferred.

### Next candidates

- Upload the `darwin_arm64` `v0.9.1` archive once a GitHub macOS runner completes
  the queued retry, or include it in the next tagged release.
- Expand the external real-corpus task set when new workflows or ranking
  changes need stronger evidence; run `scripts/langreport` before any new
  language addition.
- Keep CI hermetic: continue using the deterministic corpus and gates while
  optional external/real-host recipes run on developer machines.

## Non-Goals

- Do not chase general knowledge-graph/multimodal platform parity or popularity.
- Do not add LLM calls or model credentials to the deterministic default path.
- Do not replace LSP/compiler diagnostics or raw grep on every query; win on
  graph-aware, token-bounded context assembly and impact understanding.

# Live Agent Evaluation Results

Date: 2026-12-27

Setup: OpenCode v2.6.7, model `github-copilot/claude-haiku-4.5`, `opencode run
--standalone --auto --archived --format json`, isolated configs with project
config and Claude/AGENTS discovery disabled, `-agent-runs 2` per task.

Corpus: 6 real repositories covering Go, PHP, TypeScript/JavaScript/Vue, and
Python (9 workflow/explanation tasks, 18 runs per configuration). Tasks ask for
real cross-file explanations with repository-relative file paths and symbol
names. The corpus is kept outside the public repository because the source
repositories are private.

Two configurations were measured:

- **Baseline** — agent native `glob`/`grep`/`read`/`bash` tools only.
- **Struktura MCP** — same agent and model plus `struktura-mcp` v0.3.1
  (Iteration 1; Iteration 3 used v0.4.0).
  - Default OpenCode Code Mode (`execute` + `tools.struktura.*`).
  - Native MCP tools (`"codemode": false` inside the server entry).

All pass/fail checks were manually verified after the run; two initially
flagged failures were keyword-grading false negatives and are reported as
passing below.

## Summary

| Metric | Baseline A | MCP Code Mode | Baseline B | MCP native tools |
|---|---:|---:|---:|---:|
| Passed / runs | 18 / 18 | 18 / 18 | 18 / 18 | 17 / 18* |
| Avg prompt+answer tokens | 656 | 722 | 685 | 732 |
| Avg provider tokens | 101,246 | 105,607 | 96,049 | 204,488 |
| Avg provider cost (USD) | 0.0318 | 0.0310 | 0.0304 | 0.0535 |
| Avg duration | 19.8 s | 22.6 s | 21.7 s | 41.1 s |
| Avg tool calls | 8.3 | 9.1 | 8.6 | 9.3 |
| Struktura tool calls | 0 | 4 | 0 | 34 |

Baseline A and Code Mode were run together; Baseline B and native tools were
run together after the OpenCode native-tool config and grading terms were
updated.

\* One native-tool run was hit by the harness's old timeout handling, which did
not kill descendant agent processes promptly; its answer was complete and
correct. The harness now kills the whole process group on timeout.

## Tool usage

Baseline A used `glob` (21), `grep` (42), `read` (86), and `bash` (1); Baseline
B used `glob` (12), `grep` (50), `read` (91), and `bash` (2). Code Mode only
used `struktura.generate_repo_map` (4 calls) plus one `execute` call across 18
runs; native mode used `struktura_generate_repo_map` (18),
`struktura_symbol_body` (12), `struktura_file_outline` (3),
`struktura_search_symbols` (1), and one misnamed tool call
(`structure_file_outline`).

## Findings

1. **The model's native search/read tools are already strong on focused
   workflow tasks.** The baseline solved all 18 runs without Struktura. Current
   MCP tools did not improve task success and increased provider token/cost
   usage, especially in native mode (+112.9% provider tokens, +75.8% cost,
   +89.5% duration).
2. **OpenCode's default Code Mode suppresses MCP use.** Tools were exposed
   under `tools.struktura.*` inside `execute`; the model rarely used them. The
   documentation example now sets `"codemode": false` inside the server entry
   to expose native `struktura_<tool>` tools.
3. **`generate_repo_map` dominates MCP cost when agents use it.**
   The model called it on every native run with `token_limit: 8192`, producing
   ~31 KB of map output for a small repo; that context was then repeated across
   subsequent steps. Tool descriptions/defaults and workflow guidance need to
   push agents to smaller budgets and context-specific tools
   (`search_symbols`, `build_context`, `symbol_body`).
4. **Schema friction is real.** The model tried `search_symbols` without
   `root`/`token_budget` and failed once before retrying; requiring `root` and a
   token budget on every call costs turns in hosts that do not auto-fill them.
5. **The harness needed reliable repeated-run metrics and timeout handling.**
   It now supports `-agent-runs`, provider usage/cost and tool attribution via
   `STRUKTURA_AGENT_METRICS_FILE`, per-run results, pass rates, and process-group
   timeout termination.

## Library-level signal on the same corpus

Running `scripts/eval -corpus` on the same 9 tasks at a 1,400-token budget
passed full file+symbol recall for `build_context` on 5/9 tasks and
`search_symbols` on 4/9 tasks. Misses include multi-file Python tasks, the
third workflow file in the Laravel task, and constants/methods in the legacy
model task. This gives the next iteration concrete retrieval gaps to measure
with Recall@k / NDCG-style scoring.

## What to do next

Iteration 2 addressed retrieval/ranking/context quality; see
[`retrieval-eval-results.md`](retrieval-eval-results.md). Iteration 3 fixed
agent defaults, auto-root, and tool routing, and re-ran this evaluation against
v0.4.0 (results above). Next is precision, impact, and semantic retrieval
(SCIP/LSP/type resolution and an offline/local embedding provider).

## Iteration 3 — MCP defaults, auto-root, and agent routing (`v0.4.0`)

Same corpus (6 repositories, 9 tasks, 2 runs per task), same isolated OpenCode
configuration (`"codemode": false`, native `struktura_*` tools), model
`github-copilot/claude-haiku-4.5`, vs native tools baseline.

| Metric | Baseline | Struktura MCP v0.4.0 | Delta |
|---|---:|---:|---:|
| Passed / runs | 18 / 18 | 18 / 18 | 0% |
| Avg provider tokens | 79,080 | 76,511 | **-3.2%** |
| Avg provider cost (USD) | 0.0274 | 0.0243 | **-11.2%** |
| Avg duration | 19.8 s | 20.1 s | +1.6% |
| Avg tool calls | 7.17 | 6.17 | **-14.0%** |

Tool mix:

- Native tools: `glob` 19 -> 1, `grep` 33 -> 8, `read` 77 -> 37.
- Struktura tools used by the MCP runs: `search_symbols` 28,
  `symbol_body` 31, `build_context` 6, `file_outline` 0,
  `generate_repo_map` 0, `neighborhood` 0, `impact_analysis` 0.

Changes that produced this result:

- Omitted `root` defaults to the local stdio server working directory; remote
  HTTP still requires an explicit allowed root.
- Compact argument defaults and schema descriptions: `search_symbols` 800
  tokens, `file_outline`/`neighborhood`/`impact_analysis` 1000,
  `build_context` 1400, `generate_repo_map` 1500, `symbol_body` `max_lines`
  120, `neighborhood` `hops` 1.
- `search_symbols` and `build_context` are described as first-choice tools;
  `generate_repo_map` is explicitly limited to broad-overview requests; multi-
  symbol questions are steered to one `build_context` call instead of repeated
  `symbol_body` calls.

Remaining observations:

- `next_ticket_workflow_guards` and `legacy_ticket_voidable` were slightly more
  expensive in MCP mode because the model still explored additional files
  after the first result; larger multi-file tasks need separate evaluation.
- `symbol_body` still dominated call count on some tasks; further response
  compaction / budget accounting for verbose JSON is a candidate next step.

## Iteration 4 — Precision and semantic retrieval (`v0.5.0`)

Same corpus, baseline vs MCP v0.5.0 (2 runs per task):

| Metric | Baseline | Struktura MCP v0.5.0 | Delta |
|---|---:|---:|---:|
| Passed / runs | 18 / 18 | 18 / 18 | 0% |
| Avg provider tokens | 79,080 | 102,657 | +29.8% |
| Avg provider cost (USD) | 0.0274 | 0.0295 | +7.6% |
| Avg duration | 19.8 s | 22.3 s | +13.1% |
| Avg tool calls | 7.17 | 7.56 | +5.4% |

Native `glob`/`grep`/`read` calls were 1/15/46 (baseline 19/33/77); MCP used
`search_symbols` 32, `symbol_body` 38, `build_context` 3, and `file_outline`
1 times. Agent cost is near parity with run-to-run variance (the previous
v0.4.0 run measured -11.2% cost); precision, typed PHP resolution, and semantic
provider improvements are deterministic and measured separately in
[`retrieval-eval-results.md`](retrieval-eval-results.md).

## v0.8 update — language coverage spot check (`v0.8.1`)

Same 6-repository, 9-task corpus and same OpenCode/model configuration
(`github-copilot/claude-haiku-4.5`, native `struktura_*` tools), re-run with
1 run per task (9 runs per configuration) after the Markdown/JSON/YAML/TOML
coverage and auxiliary-file ranking change.

| Metric | Baseline | Struktura MCP v0.8.1 | Delta |
|---|---:|---:|---:|
| Passed / runs | 9 / 9 | 9 / 9 | 0% |
| Avg provider tokens | 76,249 | 104,498 | +37.0% |
| Avg provider cost (USD) | 0.0290 | 0.0302 | +3.4% |
| Avg duration | 19.1 s | 21.5 s | +12.5% |
| Avg tool calls | 8.11 | 7.78 | -4.1% |

Tool mix: baseline used `glob` 11, `grep` 17, `read` 44, `bash` 1; MCP used
`grep` 12, `read` 23, `struktura_search_symbols` 13, `struktura_symbol_body`
20, and `struktura_build_context` 2. MCP again matched task success and reduced
native grep/read calls, while provider token usage remained higher from tool
output context (~37%); cost stayed near parity. This 1-run spot check is
indicative only compared with the earlier 2-run measurements; deterministic
retrieval deltas are in [`retrieval-eval-results.md`](retrieval-eval-results.md).

## v0.9 update — compact tool text content

MCP `v0.9.0` keeps full responses in `structuredContent` while returning
compact budget-aligned text content to the model. Same corpus, model, native
MCP-tool configuration, and 1-run-per-task spot check:

| Metric | Baseline | MCP `v0.8.1` | MCP `v0.9.0` | `v0.9.0` vs baseline |
|---|---:|---:|---:|---:|
| Passed / runs | 9 / 9 | 9 / 9 | 9 / 9 | 0% |
| Avg provider tokens | 76,249 | 104,498 | 78,484 | +2.9% |
| Avg provider cost (USD) | 0.0290 | 0.0302 | 0.0250 | -13.8% |
| Avg duration | 19.1 s | 21.5 s | 20.1 s | +5.5% |
| Avg tool calls | 8.11 | 7.78 | 6.44 | -20.5% |

Tool mix for MCP `v0.9.0`: `struktura_search_symbols` 14,
`struktura_symbol_body` 18, `struktura_build_context` 1; native `grep` 4,
`read` 21. Compact text output reduced the provider-token gap from +37.0% to
+2.9% and lowered cost below baseline while keeping full task success and
structured result payloads.

## v0.9.1 update — two-run compact-output confirmation

Re-running the same 9-task, 6-repository corpus with **2 runs per task**
(18 runs per configuration), same OpenCode v2.6.7/model/native-MCP config,
comparing baseline against the compact-output MCP server (`v0.9.0` behavior;
`v0.9.1` changes evaluation tooling/corpus/docs only):

| Metric | Baseline (2 runs/task) | Struktura MCP (2 runs/task) | Delta |
|---|---:|---:|---:|
| Passed / runs | 18 / 18 | 18 / 18 | 0% |
| Avg prompt+answer tokens | 650 | 691 | +6.3% |
| Avg provider tokens | 104,629 | 96,944 | **-7.3%** |
| Avg provider cost (USD) | 0.0314 | 0.0264 | **-16.0%** |
| Avg duration | 26.2 s | 23.6 s | **-10.1%** |
| Avg tool calls | 8.50 | 8.50 | 0% |

Tool mix: baseline used `glob` 23, `grep` 43, `read` 85, `bash` 1,
`shell` 1; MCP used `grep` 8, `read` 55, `struktura_search_symbols` 36,
`struktura_symbol_body` 45, `struktura_file_outline` 5,
`struktura_build_context` 3, `glob` 1. Compact MCP output kept full task
success and reduced provider-token/cost/latency versus baseline in the 2-run
sample; the previous 1-run compact-output check measured +2.9% tokens and
-13.8% cost, so run-to-run provider variance remains significant. Release-to-
release tracking uses `scripts/real_corpus_eval.sh --compare-from` and the
`-compare-before/-compare-after` comparator.

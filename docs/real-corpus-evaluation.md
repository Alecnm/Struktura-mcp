# Optional Real-Corpus Evaluation Recipe

The public corpus (`scripts/eval/testdata/corpus`) is fast and hermetic for CI.
For realistic ranking and agent-cost deltas, run the same harness against an
external corpus of real repositories on a developer or evaluation machine. Do
not commit private repository paths, names, or task answers to this repository.

## Corpus manifest

Create a directory outside the repository with `tasks.json`:

```json
{
  "name": "external-corpus",
  "root": "/path/to/repos",
  "tasks": [
    {
      "id": "workflow_example",
      "root": "repo-name",
      "query": "Explain how ... Name the files and key symbols.",
      "expected_files": ["src/example.go"],
      "expected_symbols": ["Example", "Run"],
      "answer_terms": ["example.go", "Example", "Run"],
      "token_budget": 1400
    }
  ]
}
```

Task `root` values are relative to the manifest root or absolute paths. Keep
the manifest and source repositories outside version control. Use neutral task
IDs in public reports.

## One-command evaluation

`scripts/real_corpus_eval.sh` always runs deterministic retrieval evaluation
and optionally runs baseline and MCP agent evaluations plus comparisons against
a previous run directory:

```bash
./scripts/real_corpus_eval.sh \
  --corpus /path/to/external-corpus \
  --out-dir /tmp/struktura-eval/$(date +%F) \
  --runs 1 \
  --base-cmd /path/to/baseline-wrapper.sh \
  --mcp-cmd /path/to/mcp-wrapper.sh \
  --compare-from /tmp/struktura-eval/<previous-date>
```

- `retrieval.json` — deterministic `scripts/eval -corpus` report.
- `agent-baseline.json` / `agent-mcp.json` — live-agent reports when both
  `--base-cmd` and `--mcp-cmd` are supplied (wrapper contract in
  [`agent-eval.md`](agent-eval.md)).
- `retrieval-delta.md`, `agent-baseline-delta.md`, `agent-mcp-delta.md` —
  Markdown comparison tables when `--compare-from` is supplied.

The script never adds files to git and does not depend on private paths. Agent
wrappers own model/provider credentials and configuration; the harness and
script contain no model calls.

## Language coverage gate

Before adding a new parser/grammar language, run the unsupported-file report
against the external corpus so the decision is driven by actual gaps:

```bash
go run ./scripts/langreport -corpus /path/to/external-corpus
go run ./scripts/langreport -corpus /path/to/external-corpus -format json
```

The report scans every unique task root, groups unsupported files by extension
using the same summary format as the eval harness, and prints per-root counts.
Markdown and JSON output flag candidate extensions at or above `-min-count`
(default 10 files); root names are redacted to `root-N` unless
`-show-root-names` is passed. Candidate status is a review prompt, not automatic approval:
add a language only when corpus evidence is material by count **and** by
workflow task impact (expected files/symbols or repeated query failures).
Files that are rare or unrelated to workflow tasks stay deferred and are
documented instead of adding unused grammar/maintenance surface.

Current decision from the 6-repository sample: `.xml` (14 files) is above the
count threshold but remains deferred because no workflow task expects XML
symbols and the count is tiny relative to source symbols; `.css` (3 files) is
below threshold. See the Struktura repository's `docs/language-coverage.md`.

## Manual comparison

Any two corpus or agent JSON reports can be compared directly:

```bash
go run ./scripts/eval \
  -compare-before /tmp/eval/<old>/retrieval.json \
  -compare-after /tmp/eval/<new>/retrieval.json

go run ./scripts/eval \
  -compare-before /tmp/eval/<old>/agent-mcp.json \
  -compare-after /tmp/eval/<new>/agent-mcp.json
```

The comparator auto-detects corpus vs agent reports and emits:

- Summary deltas for retrieval quality, context tokens, latency, pass rate,
  provider tokens, cost, duration, and tool calls.
- Per-task ranking/token deltas for corpus reports.
- Per-task pass/provider-token/cost/duration deltas for agent reports.

## Release cadence and record keeping

- For releases that affect provider-facing tool output/defaults, run a **2-run**
  baseline/MCP comparison at release time (`--runs 2 --compare-from <previous>`)
  and keep the delta report with the release records; do not add extra response
  trimming unless the 2-run comparison shows token/cost regression.
- Run before and after changes that affect parsing, search ranking, context
  packing, MCP tool contracts/defaults, or provider-facing tool text.
- Keep the raw JSON reports in a local or private archive; record anonymized
  summary tables and meaningful per-task findings in
  [`retrieval-eval-results.md`](retrieval-eval-results.md) and
  [`agent-eval-results.md`](agent-eval-results.md).
- Use the same model, host config, task manifest, and wrapper settings for
  baseline and MCP runs. Note sample size (`--runs`) because provider token/cost
  differences have run-to-run variance.
- Verify any keyword-grading failures manually before treating them as model
  failures.
- For deterministic retrieval, differences are independent of provider
  variance; latency budgets in CI should remain generous for shared runners.

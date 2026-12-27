# Struktura MCP Evaluation Harness

`scripts/eval` measures one repository root with the same `pkg/repomap` APIs
the MCP server uses. Corpus mode also reports file/symbol Recall@5, Recall@10,
and NDCG@10 for `search_symbols` alongside `build_context` and
literal-search/read baseline comparisons. It reports JSON with:

- `generate_repo_map` duration, token count/limit, truncation, warning count,
  and skipped-file stats (`unsupported` counts by extension, `oversize`,
  `other`).
- First and warm lexical search latency (first search builds the index unless a
  persistent `-cache-dir` snapshot exists).
- Optional vector search latency and item count.
- `file_outline`, `neighborhood`, and `symbol_body` latency/item counts for the
  first definition match.
- Process RSS and Go heap allocation snapshots.

Run from the repository root:

```bash
go run ./scripts/eval \
  -root /path/to/repository \
  -query Ticket -vector-query "ticket workflow services" \
  -token-budget 4096
```

Common flags:

- `-root` (required): repository root.
- `-query`: lexical query (default `Target`).
- `-vector-query`: optional deterministic vector query.
- `-ignore`: comma-separated ignore directories, e.g.
  `node_modules,dist,vendor,_ai`.
- `-token-budget`: budget for map/search (default 4096).
- `-cache-dir`: enable the persistent parse cache and index snapshot; run twice
  to compare cold vs persistent warm start.
- `-max-file-size`, `-workers`: cap per-file bytes and map parse workers.

Live-agent answer mode (`-agent-cmd` reads prompt on stdin, prints answer;
checks expected `answer_terms`): see
[`docs/agent-eval.md`](../../docs/agent-eval.md).

Task corpus mode (fixed fixtures with expected files/symbols, `build_context`,
search, impact, and a literal-search/full-file-read baseline across PHP, Vue,
Go, Python, TypeScript, Blade, and YAML/TOML/JSON/Markdown config/documentation
tasks):

```bash
go run ./scripts/eval -corpus ./scripts/eval/testdata/corpus
```

Use it to compare baseline agent tools and gate regressions. Add `-gate` to
enforce retrieval-quality and latency budgets from a JSON gate file (default
`<corpus>/gates.json` when `-gate` is set, or pass `-gates-file`):

```bash
./scripts/eval_gate.sh
# or:
go run ./scripts/eval -corpus ./scripts/eval/testdata/corpus \
  -gate -gates-file ./scripts/eval/testdata/corpus/gates.json
```

The gate JSON supports minimum pass rates and retrieval metrics
(`min_context_pass_rate`, `min_impact_pass_rate`,
`min_avg_search_file_recall_at_5/10`, `min_avg_search_symbol_recall_at_5/10`,
`min_avg_search_file_ndcg_at_10`, `min_avg_search_symbol_ndcg_at_10`), token
budgets (`max_avg_context_tokens`, `max_avg_search_tokens`,
`max_avg_context_to_baseline_ratio`), and latency budgets
(`max_avg_context_ms`, `max_avg_search_ms`, `max_avg_baseline_ms`,
`max_task_context_ms`, `max_task_search_ms`, `max_task_baseline_ms`). Zero
thresholds disable individual checks. A failed gate prints the failing checks
to stderr, includes a `gates` section in the JSON report, and exits non-zero.

Current corpus results and gate thresholds are recorded in
[`docs/benchmark-corpus.md`](../../docs/benchmark-corpus.md) and
[`docs/retrieval-gates.md`](../../docs/retrieval-gates.md).

Report comparison is built in for corpus and agent JSON reports:

```bash
go run ./scripts/eval -compare-before before.json -compare-after after.json
```

For an external real-repository corpus recipe, optional one-command runner
(`scripts/real_corpus_eval.sh`), and the language-coverage gate report
(`scripts/langreport`), see
[`docs/real-corpus-evaluation.md`](../../docs/real-corpus-evaluation.md).

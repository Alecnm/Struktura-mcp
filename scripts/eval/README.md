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
search, impact, and a literal-search/full-file-read baseline):

```bash
go run ./scripts/eval -corpus ./scripts/eval/testdata/corpus
```

Use it to compare baseline agent tools and gate regressions. Current corpus
results are recorded in
[`docs/benchmark-corpus.md`](../../docs/benchmark-corpus.md).

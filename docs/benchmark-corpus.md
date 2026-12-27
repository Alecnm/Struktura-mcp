# Task Corpus Benchmark

Fixture corpus: `scripts/eval/testdata/corpus` (7 tasks covering PHP, Vue/TS,
Go, multi-file YAML/TOML/JSON/Markdown config/docs, Blade templates, and Vue
`defineProps`/`defineEmits`/template expressions). Run with:

```bash
go run ./scripts/eval -corpus ./scripts/eval/testdata/corpus
```

The baseline simulates literal search + full-file reads under the same token
budget; `build_context` uses outline detail with the configured per-task budget.

## Summary

| Metric | Result |
|---|---:|
| Tasks | 7 |
| `build_context` passed (all expected files + symbols) | 7 / 7 |
| Baseline literal-search + read passed | 3 / 7 |
| `impact_analysis` passed (impact files + related tests) | 3 / 3 |
| Average `build_context` tokens | 476.57 |
| Average baseline read tokens | 525.14 |
| Average `build_context` tokens vs baseline | 9.3% lower |
| Average `build_context` latency | ~59 ms (first task includes cold index build) |
| Average search latency | ~1.4 ms |
| Average baseline latency | ~4.6 ms |
| Average search file recall@5 / @10 | 1.0 / 1.0 |
| Average search symbol recall@5 / @10 | 0.887 / 1.0 |
| Average search file NDCG@10 | 1.0 |
| Average search symbol NDCG@10 | 0.98 |

## Per-task results

| Task | Context tokens / passed | Search tokens / passed | Impact passed | Baseline tokens / passed |
|---|---:|---:|---:|---:|
| `discount_flow` | 664 / yes | 211 / yes | yes | 268 / yes |
| `payment_retry` | 574 / yes | 249 / yes | — | 183 / yes |
| `flash_message` | 263 / yes | 93 / yes | yes | 217 / no |
| `sandbox_create` | 298 / yes | 100 / yes | yes | 227 / yes |
| `deployment_config_docs` | 932 / yes | 366 / yes | — | 1,192 / no |
| `blade_notice_banner` | 263 / yes | 92 / yes | — | 800 / no |
| `vue_notice_badge` | 342 / yes | 229 / yes | — | 789 / no |

`build_context` achieves full expected evidence recall on all seven tasks while
the literal-search/read baseline passes three. On the tasks where the baseline
passes, it reads a small subset of files cheaply; across all tasks the average
context package uses fewer tokens than the baseline.

After the first task builds the index, warm `build_context` calls take ~5–10 ms
on this fixture. Corpus reports also include search ranking metrics
(`*_recall_at_5`, `*_recall_at_10`, `*_ndcg_at_10`) for files and symbols. The
corpus test (`scripts/eval/corpus_test.go`) runs as part of `go test ./...` and
asserts full context/impact pass and lower average token usage than the
baseline. CI additionally enforces retrieval and latency thresholds from
`scripts/eval/testdata/corpus/gates.json` via `./scripts/eval_gate.sh`; see
[`retrieval-gates.md`](retrieval-gates.md).

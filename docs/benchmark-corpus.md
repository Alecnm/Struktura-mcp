# Task Corpus Benchmark

Fixture corpus: `scripts/eval/testdata/corpus` (9 tasks covering PHP, Vue/TS,
Go, Python, multi-file YAML/TOML/JSON/Markdown config/docs, Blade templates,
and Vue `defineProps`/`defineEmits`/template expressions). Run with:

```bash
go run ./scripts/eval -corpus ./scripts/eval/testdata/corpus
```

The baseline simulates literal search + full-file reads under the same token
budget; `build_context` uses outline detail with the configured per-task budget.

## Summary

| Metric | Result |
|---|---:|
| Tasks | 9 |
| `build_context` passed (all expected files + symbols) | 9 / 9 |
| Baseline literal-search + read passed | 4 / 9 |
| `impact_analysis` passed (impact files + related tests) | 5 / 5 |
| Average `build_context` tokens | 523.33 |
| Average baseline read tokens | 631.22 |
| Average `build_context` tokens vs baseline | 17.1% lower |
| Average `build_context` latency | ~59 ms (first task includes cold index build) |
| Average search latency | ~2.3 ms |
| Average baseline latency | ~6.7 ms |
| Average search file recall@5 / @10 | 1.0 / 1.0 |
| Average search symbol recall@5 / @10 | 0.940 / 1.0 |
| Average search file NDCG@10 | 1.0 |
| Average search symbol NDCG@10 | 0.989 |

## Per-task results

| Task | Context tokens / passed | Search tokens / passed | Impact passed | Baseline tokens / passed |
|---|---:|---:|---:|---:|
| `discount_flow` | 694 / yes | 280 / yes | yes | 268 / yes |
| `payment_retry` | 623 / yes | 281 / yes | — | 183 / yes |
| `flash_message` | 263 / yes | 93 / yes | yes | 217 / no |
| `sandbox_create` | 298 / yes | 100 / yes | yes | 227 / yes |
| `deployment_config_docs` | 589 / yes | 399 / yes | — | 1,199 / yes |
| `blade_notice_banner` | 386 / yes | 137 / yes | — | 800 / no |
| `vue_notice_badge` | 419 / yes | 255 / yes | — | 791 / no |
| `inventory_reserve` | 769 / yes | 354 / yes | yes | 999 / no |
| `invoice_totals` | 669 / yes | 219 / yes | yes | 997 / no |

`build_context` achieves full expected evidence recall on all nine tasks and
`impact_analysis` resolves related tests on all five impact tasks while the
literal-search/read baseline passes four. Across all tasks the average context
package uses 17.1% fewer tokens than the baseline.

After the first task builds the index, warm `build_context` calls take ~5–10 ms
on this fixture. Corpus reports also include search ranking metrics
(`*_recall_at_5`, `*_recall_at_10`, `*_ndcg_at_10`) for files and symbols. The
corpus test (`scripts/eval/corpus_test.go`) runs as part of `go test ./...` and
asserts full context/impact pass and lower average token usage than the
baseline. CI additionally enforces retrieval and latency thresholds from
`scripts/eval/testdata/corpus/gates.json` via `./scripts/eval_gate.sh`; see
[`retrieval-gates.md`](retrieval-gates.md).

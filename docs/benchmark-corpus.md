# Task Corpus Benchmark

Fixture corpus: `scripts/eval/testdata/corpus` (PHP, Vue/TS, Go files with
expected files/symbols and impact targets). Run with:

```bash
go run ./scripts/eval -corpus ./scripts/eval/testdata/corpus
```

The baseline simulates literal search + full-file reads under the same token
budget; `build_context` uses outline detail with the configured per-task budget.

## Summary

| Metric | Result |
|---|---:|
| Tasks | 4 |
| `build_context` passed (all expected files + symbols) | 4 / 4 |
| Baseline literal-search + read passed | 3 / 4 |
| `impact_analysis` passed (impact files + related tests) | 3 / 3 |
| Average `build_context` tokens | 303.25 |
| Average baseline read tokens | 649.0 |
| Average token reduction | 50.8% |
| Average `build_context` latency | 77.2 ms (first task includes cold index build) |
| Average baseline latency | 2.0 ms |

## Per-task results

| Task | Context tokens / passed | Search tokens / passed | Impact passed | Baseline tokens / passed | Token reduction |
|---|---:|---:|---:|---:|---:|
| `discount_flow` | 323 / yes | 126 / yes | yes | 655 / no | 50.7% |
| `payment_retry` | 309 / yes | 100 / yes | — | 621 / yes | 50.2% |
| `flash_message` | 254 / yes | 81 / yes | yes | 655 / yes | 61.2% |
| `sandbox_create` | 327 / yes | 100 / yes | yes | 665 / yes | 50.8% |

After the first task builds the index, warm `build_context` calls take ~5–7 ms
on this fixture. Corpus reports also include search ranking metrics
(`*_recall_at_5`, `*_recall_at_10`, `*_ndcg_at_10`) for files and symbols. The
corpus test (`scripts/eval/corpus_test.go`) runs as part of `go test ./...` and
asserts full context/impact pass and lower average token usage than the
baseline.

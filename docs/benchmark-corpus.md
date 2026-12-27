# Task Corpus Benchmark

Fixture corpus: `scripts/eval/testdata/corpus` (PHP, Vue/TS, and Go files with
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
| Baseline literal-search + read passed | 2 / 4 |
| `impact_analysis` passed (impact files + related tests) | 3 / 3 |
| Average `build_context` tokens | 395.25 |
| Average baseline read tokens | 457.25 |
| Average `build_context` tokens vs baseline | 13.6% lower |
| Average `build_context` latency | ~85 ms (first task includes cold index build) |
| Average search latency | ~0.8 ms |
| Average baseline latency | ~2.5 ms |
| Average search file recall@5 / @10 | 1.0 / 1.0 |
| Average search symbol recall@5 / @10 | 1.0 / 1.0 |
| Average search file NDCG@10 | 1.0 |
| Average search symbol NDCG@10 | 0.98 |

## Per-task results

| Task | Context tokens / passed | Search tokens / passed | Impact passed | Baseline tokens / passed |
|---|---:|---:|---:|---:|
| `discount_flow` | 589 / yes | 191 / yes | yes | 268 / yes |
| `payment_retry` | 455 / yes | 179 / yes | — | 183 / yes |
| `flash_message` | 239 / yes | 81 / yes | yes | 688 / no |
| `sandbox_create` | 298 / yes | 100 / yes | yes | 690 / no |

`build_context` achieves full expected evidence recall on all four tasks while
the literal-search/read baseline passes two. On the two tasks where the
baseline passes, the baseline reads a small subset of files cheaply; across all
four tasks the average context package uses fewer tokens than the baseline
because the baseline reads entire files for the failing tasks.

After the first task builds the index, warm `build_context` calls take ~5–7 ms
on this fixture. Corpus reports also include search ranking metrics
(`*_recall_at_5`, `*_recall_at_10`, `*_ndcg_at_10`) for files and symbols. The
corpus test (`scripts/eval/corpus_test.go`) runs as part of `go test ./...` and
asserts full context/impact pass and lower average token usage than the
baseline. CI additionally enforces retrieval and latency thresholds from
`scripts/eval/testdata/corpus/gates.json` via `./scripts/eval_gate.sh`; see
[`retrieval-gates.md`](retrieval-gates.md).

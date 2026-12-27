# Retrieval-Quality and Latency Gates

The deterministic corpus in `scripts/eval/testdata/corpus` is checked in CI by
the `retrieval-gates` job. The same check runs locally through:

```bash
./scripts/eval_gate.sh
```

`scripts/eval_gate.sh` runs:

```bash
go run ./scripts/eval \
  -corpus ./scripts/eval/testdata/corpus \
  -gate \
  -gates-file ./scripts/eval/testdata/corpus/gates.json
```

The eval command emits the normal JSON corpus report plus a `gates` object
containing every checked metric, threshold, comparison, and pass/fail result.
If any gate fails, the failed checks are printed to stderr and the command exits
non-zero.

## Current budgets (`scripts/eval/testdata/corpus/gates.json`)

### Retrieval quality

| Gate | Threshold | Current |
|---|---:|---:|
| `context_pass_rate` | `>= 1.0` | `1.0` (7/7) |
| `impact_pass_rate` | `>= 1.0` | `1.0` (3/3) |
| `avg_search_file_recall_at_5` | `>= 0.95` | `1.0` |
| `avg_search_file_recall_at_10` | `>= 0.95` | `1.0` |
| `avg_search_symbol_recall_at_5` | `>= 0.85` | `0.887` |
| `avg_search_symbol_recall_at_10` | `>= 0.95` | `1.0` |
| `avg_search_file_ndcg_at_10` | `>= 0.95` | `1.0` |
| `avg_search_symbol_ndcg_at_10` | `>= 0.90` | `0.98` |

### Token and latency budgets

| Gate | Threshold | Current |
|---|---:|---:|
| `max_avg_context_tokens` | `<= 650` | `477` |
| `max_avg_search_tokens` | `<= 500` | `191` |
| `max_avg_context_to_baseline_ratio` | `<= 1.0` | `0.91` |
| `max_avg_context_ms` | `<= 2000 ms` | ~60 ms |
| `max_avg_search_ms` | `<= 1000 ms` | ~1.4 ms |
| `max_avg_baseline_ms` | `<= 1000 ms` | ~4.6 ms |
| `max_task_context_ms` | `<= 5000 ms` | ~375 ms |
| `max_task_search_ms` | `<= 3000 ms` | ~1.8 ms |
| `max_task_baseline_ms` | `<= 2000 ms` | ~10 ms |

Latency thresholds are deliberately generous to keep CI deterministic across
runners while still failing obvious regressions (for example an accidental
quadratic scan or unbounded context expansion). Token and retrieval metrics are
deterministic and can be tightened when the corpus expands.

Zero thresholds disable individual checks in a gate file, so derivative corpora
can enforce only the metrics they need.

# Retrieval Evaluation Results

Date: 2026-12-27

## Setup

- Corpus: 6 real repositories covering Go, PHP, TypeScript/JavaScript/Vue, and
  Python; 9 workflow/explanation tasks; 1,400-token `build_context` budget.
- Before: Struktura `v0.3.0`.
- After: Iteration 2 changes released in Struktura `v0.4.0` (query
  analysis/ranking, PHP constants/properties, graph ambiguity damping, context
  anchor diversity and neighbor expansion).
- Metrics from `scripts/eval -corpus`:
  - File/symbol Recall@5 and Recall@10: fraction of expected repository files
    or defined symbols present in the top k unique ranked results.
  - File/symbol NDCG@10: binary-relevance normalized discounted cumulative gain
    over top 10 unique ranked results.
  - `build_context`: full expected file and symbol recall within the token
    budget.

## Results

| Metric | Before | After |
|---|---:|---:|
| File Recall@5 | 0.741 | 0.907 |
| File Recall@10 | 0.833 | 0.963 |
| File NDCG@10 | 0.808 | 0.939 |
| Symbol Recall@5 | 0.452 | 0.704 |
| Symbol Recall@10 | 0.533 | 0.815 |
| Symbol NDCG@10 | 0.548 | 0.827 |
| `build_context` full file+symbol recall | 5/9 | 9/9 |
| Avg context tokens | 1,128 | 1,257 |

Remaining ranking gaps are concentrated in:

- Symbols not named in the query but implied by a file match (for example
  helper methods/classes in the same file or a related type file) — these need
  graph/type-aware expansion rather than lexical boosts.
- Very small `build_context` token budgets where large file outlines compete
  with related-symbol signatures; context packing still prioritizes top
  anchors, file outlines, and neighbor signatures deterministically.
- Semantic/concept queries where the query and symbol share no lexical tokens;
  the next semantic-retrieval iteration should address this with an explicit
  local/offline provider contract.

## Notes

- The corpus is kept outside the public repository because the source
  repositories are private. Task labels were reviewed so expected symbols are
  definitions or type/constant declarations rather than arbitrary identifiers
  mentioned in prose.
- All runs are deterministic for the same inputs; results are reproducible with
  the same manifest and `scripts/eval -corpus <corpus-dir>`.

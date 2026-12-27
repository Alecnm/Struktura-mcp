# Precision Sidecar

Struktura can merge exact reference edges from an external precision source
(LSP/SCIP bridge or the bundled Go exporter) through
`<root>/.struktura/precision.json` or `IndexOptions.PrecisionIndexPath`.

## Schema

```json
{
  "version": "1",
  "references": [
    {
      "file": "src/caller.ts",
      "line": 12,
      "symbol": "Target",
      "target_file": "src/target.ts",
      "target_symbol": "Target",
      "weight": 1
    }
  ]
}
```

- `file` / `target_file` are repository-relative POSIX paths.
- `line` is the referencing call/reference line (used for neighborhood items).
- `symbol` (or `target_symbol`) is the referenced definition symbol.
- `weight` defaults to `1`.
- Edges are merged into the graph and through hinted/weighted graph rebuilds.
- Neighborhood items from precision edges carry `confidence: "exact"`;
  tree-sitter-derived edges carry `confidence: "inferred"`.

## Go exporter

```bash
go run github.com/alecnm/struktura/cmd/struktura-precision-export@v0.5.0 -root /path/to/go-module
```

The exporter resolves local/package function calls, local method calls, and
cross-package constructor/method calls with simple type inference. It writes
`.struktura/precision.json` by default and invalidates persistent snapshots via
a content hash.

## Merging LSP/SCIP bridge output

Any external bridge can emit the same JSON schema and be merged:

```bash
go run ./cmd/struktura-precision-export \
  -root /path/to/repo \
  -import /tmp/lsp-bridge-references.json \
  -out .struktura/precision.json
```

Use `-skip-go` to only normalize/merge external imports. Normalization trims
and cleans paths, defaults weights/symbols, deduplicates, and sorts
deterministically.

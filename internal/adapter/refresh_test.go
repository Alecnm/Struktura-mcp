package adapter

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/alecnm/struktura/pkg/model"
)

func TestRefreshPathsArgumentUpdatesStaleIndexIncrementally(t *testing.T) {
	t.Parallel()

	root := writeFixture(t)
	session := newTestSessionWithPool(t, NewPool(PoolOptions{MaxEntries: 2}))
	ctx := testContext(t)
	args := map[string]any{
		"root":           root,
		"target":         "Target",
		"hops":           1,
		"token_budget":   8192,
		"refresh_ttl_ms": 60000,
	}

	first := decodeToolResult[model.NeighborhoodResponse](t, callTool(t, ctx, session, "neighborhood", args))
	if weight := neighborWeight(first, "caller.go", "Target"); weight != 2 {
		t.Fatalf("initial caller weight = %v, want 2", weight)
	}
	if err := os.WriteFile(filepath.Join(root, "caller.go"), []byte("package main\n\nfunc Caller() {\n\tTarget()\n\tTarget()\n\tTarget()\n\tTarget()\n\tTarget()\n}\n"), 0o644); err != nil {
		t.Fatalf("rewrite caller.go: %v", err)
	}

	withinTTL := decodeToolResult[model.NeighborhoodResponse](t, callTool(t, ctx, session, "neighborhood", args))
	if weight := neighborWeight(withinTTL, "caller.go", "Target"); weight != 2 {
		t.Fatalf("within-TTL caller weight = %v, want stale 2", weight)
	}

	refreshArgs := map[string]any{
		"root":           root,
		"target":         "Target",
		"hops":           1,
		"token_budget":   8192,
		"refresh_ttl_ms": 60000,
		"refresh_paths":  []string{"caller.go"},
	}
	refreshed := decodeToolResult[model.NeighborhoodResponse](t, callTool(t, ctx, session, "neighborhood", refreshArgs))
	if weight := neighborWeight(refreshed, "caller.go", "Target"); weight != 5 {
		t.Fatalf("refreshed caller weight = %v, want 5", weight)
	}

	// Search should also pick up a newly added file when told to refresh it.
	if err := os.WriteFile(filepath.Join(root, "extra.go"), []byte("package main\n\nfunc ExtraSymbol() {}\n"), 0o644); err != nil {
		t.Fatalf("write extra.go: %v", err)
	}
	search := decodeToolResult[model.SearchSymbolsResponse](t, callTool(t, ctx, session, "search_symbols", map[string]any{
		"root":           root,
		"query":          "ExtraSymbol",
		"token_budget":   2000,
		"refresh_ttl_ms": 60000,
		"refresh_paths":  []string{"extra.go"},
	}))
	found := false
	for _, item := range search.Items {
		if item.Symbol == "ExtraSymbol" && item.File == "extra.go" {
			found = true
		}
	}
	if !found {
		t.Fatalf("search after refresh_paths missing ExtraSymbol: %#v", search.Items)
	}
}

func neighborWeight(resp model.NeighborhoodResponse, file, symbol string) float64 {
	for _, item := range resp.Items {
		if item.Direction == model.NeighborCaller && item.File == file && item.Symbol == symbol {
			return item.Weight
		}
	}
	return 0
}

package adapter

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/alecnm/struktura/pkg/model"
)

func TestWatchIntervalFromEnv(t *testing.T) {
	t.Parallel()

	cases := map[string]time.Duration{
		"":      0,
		"250ms": 250 * time.Millisecond,
		"2s":    2 * time.Second,
		"bad":   0,
		"0s":    0,
		"-1s":   0,
	}
	for raw, want := range cases {
		got := WatchIntervalFromEnv(func(string) string { return raw })
		if got != want {
			t.Fatalf("WatchIntervalFromEnv(%q) = %v, want %v", raw, got, want)
		}
	}
}

func TestPoolWatcherAutoRefreshesAndReportsStats(t *testing.T) {
	t.Parallel()

	root := writeFixture(t)
	pool := NewPool(PoolOptions{MaxEntries: 2, WatchInterval: 20 * time.Millisecond})
	session := newTestSessionWithPool(t, pool)
	ctx := testContext(t)
	args := map[string]any{
		"root":           root,
		"target":         "Target",
		"hops":           1,
		"token_budget":   8192,
		"refresh_ttl_ms": 60000,
	}

	initial := decodeToolResult[model.NeighborhoodResponse](t, callTool(t, ctx, session, "neighborhood", args))
	if weight := neighborWeight(initial, "caller.go", "Target"); weight != 2 {
		t.Fatalf("initial caller weight = %v, want 2", weight)
	}
	// Wait for the watcher's initial scan/poll before changing the fixture.
	deadline := time.Now().Add(3 * time.Second)
	for {
		stats := pool.WatcherStats()
		if len(stats) > 0 && stats[0].Polls > 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("pool watcher did not complete initial poll")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err := os.WriteFile(filepath.Join(root, "caller.go"), []byte("package main\n\nfunc Caller() {\n\tTarget()\n\tTarget()\n\tTarget()\n\tTarget()\n\tTarget()\n}\n"), 0o644); err != nil {
		t.Fatalf("rewrite caller.go: %v", err)
	}
	deadline = time.Now().Add(3 * time.Second)
	for {
		resp := decodeToolResult[model.NeighborhoodResponse](t, callTool(t, ctx, session, "neighborhood", args))
		if weight := neighborWeight(resp, "caller.go", "Target"); weight == 5 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("timed out waiting for pool watcher auto-refresh")
		}
		time.Sleep(25 * time.Millisecond)
	}
	stats := pool.WatcherStats()
	if len(stats) == 0 || stats[0].Refreshes == 0 || stats[0].RefreshedPaths == 0 {
		t.Fatalf("unexpected watcher stats: %+v", stats)
	}
}

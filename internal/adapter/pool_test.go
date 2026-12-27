package adapter

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestPoolLimitFromEnv(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		raw  string
		want int
	}{
		{name: "unset", raw: "", want: DefaultMaxPooledIndexes},
		{name: "valid", raw: " 3 ", want: 3},
		{name: "zero", raw: "0", want: DefaultMaxPooledIndexes},
		{name: "negative", raw: "-2", want: DefaultMaxPooledIndexes},
		{name: "invalid", raw: "many", want: DefaultMaxPooledIndexes},
	}
	for _, tc := range tests {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			getenv := func(string) string { return tc.raw }
			if got := PoolLimitFromEnv(getenv); got != tc.want {
				t.Fatalf("PoolLimitFromEnv(%q) = %d, want %d", tc.raw, got, tc.want)
			}
		})
	}
	if got := PoolLimitFromEnv(nil); got != DefaultMaxPooledIndexes {
		t.Fatalf("PoolLimitFromEnv(nil) = %d, want %d", got, DefaultMaxPooledIndexes)
	}
}

type stubPolicy struct {
	calls   int
	allowed string
	reject  bool
}

func (p *stubPolicy) Validate(root string) (string, error) {
	p.calls++
	if p.reject {
		return "", errors.New("root is not within configured allowed roots")
	}
	if p.allowed != "" {
		return p.allowed, nil
	}
	return root, nil
}

func TestPoolAppliesRootPolicyBeforeLibraryCall(t *testing.T) {
	t.Parallel()

	root := writeFixture(t)
	denied := &stubPolicy{reject: true}
	pool := NewPool(PoolOptions{MaxEntries: 2, RootPolicy: denied})
	defer pool.Close()

	if _, _, err := pool.getWithTTL(root, 0, nil, "", 0); err == nil {
		t.Fatal("expected policy rejection")
	}
	if denied.calls != 1 {
		t.Fatalf("policy calls = %d, want 1", denied.calls)
	}
	pool.mu.Lock()
	entries := len(pool.indexes)
	pool.mu.Unlock()
	if entries != 0 {
		t.Fatalf("pool entries = %d after rejected root, want 0", entries)
	}

	canonicalRoot := root
	allowed := &stubPolicy{allowed: canonicalRoot}
	allowedPool := NewPool(PoolOptions{MaxEntries: 2, RootPolicy: allowed})
	defer allowedPool.Close()
	idx, release, err := allowedPool.getWithTTL(root, 0, nil, "", 0)
	if err != nil {
		t.Fatalf("allowed getWithTTL returned error: %v", err)
	}
	release()
	if idx == nil || allowed.calls != 1 {
		t.Fatalf("idx=%v policy calls=%d, want non-nil index and 1 call", idx, allowed.calls)
	}
}

func TestPoolRefcountedCloseOnRelease(t *testing.T) {
	t.Parallel()

	root := writeFixture(t)
	pool := NewPool(PoolOptions{MaxEntries: 1})
	defer pool.Close()

	_, releaseFirst, err := pool.get(root, 0, nil, "")
	if err != nil {
		t.Fatalf("get first: %v", err)
	}
	pool.mu.Lock()
	first := pool.indexes[indexKey{root: root}]
	pool.mu.Unlock()

	_, releaseSecond, err := pool.get(root, 1024, nil, "")
	if err != nil {
		t.Fatalf("get second: %v", err)
	}
	pool.mu.Lock()
	evicted, refs := first.evicted, first.refs
	pool.mu.Unlock()
	if !evicted || refs != 1 {
		t.Fatalf("after eviction first.evicted=%v first.refs=%d, want true/1", evicted, refs)
	}

	releaseFirst()
	pool.mu.Lock()
	refs = first.refs
	_, present := pool.indexes[indexKey{root: root, maxFileSize: 1024}]
	pool.mu.Unlock()
	if refs != 0 {
		t.Fatalf("first.refs after release = %d, want 0", refs)
	}
	if !present {
		t.Fatal("second index should still be pooled")
	}
	releaseSecond()
}

func writeManySymbolsFixture(t *testing.T, count int) string {
	t.Helper()
	root := t.TempDir()
	var content strings.Builder
	content.WriteString("package main\n\n")
	for i := 0; i < count; i++ {
		fmt.Fprintf(&content, "func Symbol%d() {}\n", i)
	}
	if err := os.WriteFile(filepath.Join(root, "many.go"), []byte(content.String()), 0o644); err != nil {
		t.Fatalf("write fixture: %v", err)
	}
	return root
}

func TestPoolMemoryWeightedEviction(t *testing.T) {
	t.Parallel()

	rootA := writeManySymbolsFixture(t, 80)
	rootB := writeManySymbolsFixture(t, 80)
	pool := NewPool(PoolOptions{MaxEntries: 10, MaxTotalBytes: 2000, MaxConcurrentCalls: -1})
	defer pool.Close()

	idxA, releaseA, err := pool.get(rootA, 0, nil, "")
	if err != nil {
		t.Fatalf("get A: %v", err)
	}
	if _, err := idxA.SearchSymbols(context.Background(), "Symbol0", 1000, false); err != nil {
		t.Fatalf("search A: %v", err)
	}
	releaseA()
	if pool.EstimatedBytes() == 0 {
		t.Fatal("expected non-zero estimated bytes after index build")
	}

	idxB, releaseB, err := pool.get(rootB, 0, nil, "")
	if err != nil {
		t.Fatalf("get B: %v", err)
	}
	if _, err := idxB.SearchSymbols(context.Background(), "Symbol0", 1000, false); err != nil {
		t.Fatalf("search B: %v", err)
	}
	releaseB()

	if pool.Evictions() == 0 {
		t.Fatalf("expected memory-weighted eviction, len=%d bytes=%d", pool.Len(), pool.EstimatedBytes())
	}
	if pool.Len() != 1 {
		t.Fatalf("pool len = %d, want 1 after memory eviction (bytes=%d)", pool.Len(), pool.EstimatedBytes())
	}
	if pool.EstimatedBytes() <= 0 {
		t.Fatalf("estimated bytes = %d, want > 0", pool.EstimatedBytes())
	}
}

func TestPoolConcurrentCallLimit(t *testing.T) {
	t.Parallel()

	root := writeFixture(t)
	pool := NewPool(PoolOptions{MaxEntries: 2, MaxConcurrentCalls: 1})
	defer pool.Close()

	_, _, releaseFirst, err := pool.openIndex(context.Background(), root, 0, nil, "", 0)
	if err != nil {
		t.Fatalf("openIndex first: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Millisecond)
	defer cancel()
	if _, _, _, err := pool.openIndex(ctx, root, 0, nil, "", 0); err == nil {
		t.Fatal("expected second concurrent openIndex to respect semaphore timeout")
	}
	releaseFirst()
	_, _, releaseSecond, err := pool.openIndex(context.Background(), root, 0, nil, "", 0)
	if err != nil {
		t.Fatalf("openIndex after release: %v", err)
	}
	releaseSecond()
}

func TestPoolResourceEnvParsers(t *testing.T) {
	t.Parallel()

	getenv := func(values map[string]string) func(string) string {
		return func(key string) string { return values[key] }
	}
	if got := PoolBytesFromEnv(getenv(map[string]string{"STRUKTURA_MCP_MAX_POOL_BYTES": "4096"})); got != 4096 {
		t.Fatalf("PoolBytesFromEnv = %d, want 4096", got)
	}
	if got := PoolBytesFromEnv(getenv(map[string]string{"STRUKTURA_MCP_MAX_POOL_BYTES": "bad"})); got != DefaultMaxPooledBytes {
		t.Fatalf("PoolBytesFromEnv invalid = %d, want default", got)
	}
	if got := MaxConcurrentCallsFromEnv(getenv(map[string]string{"STRUKTURA_MCP_MAX_CONCURRENT_CALLS": "2"})); got != 2 {
		t.Fatalf("MaxConcurrentCallsFromEnv = %d, want 2", got)
	}
	if got := CacheMaxBytesFromEnv(getenv(map[string]string{"STRUKTURA_MCP_CACHE_MAX_BYTES": "2048"})); got != 2048 {
		t.Fatalf("CacheMaxBytesFromEnv = %d, want 2048", got)
	}
	if got := WatchMaxPathsFromEnv(getenv(map[string]string{"STRUKTURA_MCP_WATCH_MAX_PATHS": "3"})); got != 3 {
		t.Fatalf("WatchMaxPathsFromEnv = %d, want 3", got)
	}
}

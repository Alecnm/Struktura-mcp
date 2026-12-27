package adapter

import (
	"errors"
	"testing"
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

package adapter

import (
	"container/list"
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/alecnm/struktura/pkg/repomap"
)

// RootPolicy validates and canonicalizes a requested repository root before
// any library call. Remote transports supply an allowed-root policy; local
// stdio leaves it nil.
type RootPolicy interface {
	Validate(root string) (string, error)
}

// PoolOptions configures the bounded index pool.
type PoolOptions struct {
	// MaxEntries bounds the number of cached indexes. Non-positive values use
	// DefaultMaxPooledIndexes.
	MaxEntries int

	// RootPolicy is applied to every requested root before indexing or
	// mapping. Nil accepts caller-selected roots.
	RootPolicy RootPolicy

	// AllowQueryOverrideDir permits non-empty query_override_dir arguments.
	// It is disabled by default; trusted local stdio enables it, while remote
	// HTTP keeps embedded queries only.
	AllowQueryOverrideDir bool

	// WatchInterval enables an optional background polling watcher per pooled
	// index. Non-positive values disable automatic watching.
	WatchInterval time.Duration

	// SemanticProvider optionally supplies hybrid search candidates for all
	// pooled indexes.
	SemanticProvider repomap.SemanticSearchProvider

	// DefaultRoot is used when a tool call omits root. Local stdio sets this to
	// the server process working directory; remote HTTP leaves it empty so root
	// remains mandatory and subject to the allowed-root policy.
	DefaultRoot string

	// MaxTotalBytes bounds the combined estimated memory footprint of pooled
	// indexes. Zero uses DefaultMaxPooledBytes; negative disables the cap.
	MaxTotalBytes int64

	// MaxConcurrentCalls bounds concurrent pooled index operations. Zero uses
	// DefaultMaxConcurrentCalls; negative disables the semaphore.
	MaxConcurrentCalls int

	// CacheMaxBytes caps per-index disk parse caches. Zero uses the library
	// default; negative disables the disk cache cap.
	CacheMaxBytes int64

	// WatchMaxPaths bounds changed paths refreshed per watcher poll. Zero uses
	// the library default; negative leaves it unbounded.
	WatchMaxPaths int
}

type indexKey struct {
	root        string
	maxFileSize int64
	ignoreDirs  string
	cacheDir    string
	refreshTTL  time.Duration
}

type pooledIndex struct {
	key     indexKey
	index   *repomap.Index
	elem    *list.Element
	refs    int
	weight  int64
	evicted bool
	watcher *repomap.Watcher
	cancel  context.CancelFunc
}

// Pool is a bounded LRU cache of query indexes with refcounted close on
// release.
type Pool struct {
	mu                    sync.Mutex
	maxEntries            int
	indexes               map[indexKey]*pooledIndex
	order                 *list.List
	policy                RootPolicy
	allowQueryOverrideDir bool
	watchInterval         time.Duration
	semanticProvider      repomap.SemanticSearchProvider
	defaultRoot           string
	maxTotalBytes         int64
	totalBytes            int64
	evictions             int64
	maxConcurrentCalls    int
	semaphore             chan struct{}
	cacheMaxBytes         int64
	watchMaxPaths         int
}

// NewPool returns a bounded index pool. A non-positive MaxEntries uses 16.
func NewPool(opts PoolOptions) *Pool {
	maxEntries := opts.MaxEntries
	if maxEntries <= 0 {
		maxEntries = DefaultMaxPooledIndexes
	}
	defaultRoot := strings.TrimSpace(opts.DefaultRoot)
	if defaultRoot != "" {
		if abs, err := filepath.Abs(defaultRoot); err == nil {
			defaultRoot = abs
		}
	}
	maxTotalBytes := opts.MaxTotalBytes
	if maxTotalBytes == 0 {
		maxTotalBytes = DefaultMaxPooledBytes
	} else if maxTotalBytes < 0 {
		maxTotalBytes = 0
	}
	maxConcurrentCalls := opts.MaxConcurrentCalls
	if maxConcurrentCalls == 0 {
		maxConcurrentCalls = DefaultMaxConcurrentCalls
	} else if maxConcurrentCalls < 0 {
		maxConcurrentCalls = 0
	}
	var semaphore chan struct{}
	if maxConcurrentCalls > 0 {
		semaphore = make(chan struct{}, maxConcurrentCalls)
	}
	return &Pool{
		maxEntries:            maxEntries,
		indexes:               make(map[indexKey]*pooledIndex),
		order:                 list.New(),
		policy:                opts.RootPolicy,
		allowQueryOverrideDir: opts.AllowQueryOverrideDir,
		watchInterval:         opts.WatchInterval,
		semanticProvider:      opts.SemanticProvider,
		defaultRoot:           defaultRoot,
		maxTotalBytes:         maxTotalBytes,
		maxConcurrentCalls:    maxConcurrentCalls,
		semaphore:             semaphore,
		cacheMaxBytes:         opts.CacheMaxBytes,
		watchMaxPaths:         opts.WatchMaxPaths,
	}
}

// MaxEntries returns the configured pool capacity.
func (p *Pool) MaxEntries() int {
	return p.maxEntries
}

// MaxTotalBytes returns the configured estimated pooled memory cap (0 means unlimited).
func (p *Pool) MaxTotalBytes() int64 {
	return p.maxTotalBytes
}

// EstimatedBytes returns the current estimated memory footprint of pooled indexes.
func (p *Pool) EstimatedBytes() int64 {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.totalBytes
}

// Evictions returns the cumulative number of evicted pooled indexes.
func (p *Pool) Evictions() int64 {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.evictions
}

// MaxConcurrentCalls returns the configured operation concurrency limit (0 means unlimited).
func (p *Pool) MaxConcurrentCalls() int {
	return p.maxConcurrentCalls
}

// Len returns the number of currently pooled indexes.
func (p *Pool) Len() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.indexes)
}

// WatchIntervalFromEnv parses STRUKTURA_MCP_WATCH_INTERVAL as a duration.
// Empty, invalid, or non-positive values disable automatic watching.
func WatchIntervalFromEnv(getenv func(string) string) time.Duration {
	if getenv == nil {
		return 0
	}
	raw := strings.TrimSpace(getenv("STRUKTURA_MCP_WATCH_INTERVAL"))
	if raw == "" {
		return 0
	}
	value, err := time.ParseDuration(raw)
	if err != nil || value <= 0 {
		return 0
	}
	return value
}

// WatcherStats returns current stats for all active pooled watchers.
func (p *Pool) WatcherStats() []repomap.WatcherStats {
	p.mu.Lock()
	watchers := make([]*repomap.Watcher, 0, len(p.indexes))
	for _, pooled := range p.indexes {
		if pooled.watcher != nil {
			watchers = append(watchers, pooled.watcher)
		}
	}
	p.mu.Unlock()
	stats := make([]repomap.WatcherStats, 0, len(watchers))
	for _, watcher := range watchers {
		stats = append(stats, watcher.Stats())
	}
	return stats
}

// PoolLimitFromEnv returns the configured STRUKTURA_MCP_MAX_INDEXES value when
// it is a positive integer, otherwise 16.
func PoolLimitFromEnv(getenv func(string) string) int {
	if getenv == nil {
		return DefaultMaxPooledIndexes
	}
	raw := strings.TrimSpace(getenv("STRUKTURA_MCP_MAX_INDEXES"))
	if raw == "" {
		return DefaultMaxPooledIndexes
	}
	value, err := strconv.Atoi(raw)
	if err != nil || value <= 0 {
		return DefaultMaxPooledIndexes
	}
	return value
}

func PoolBytesFromEnv(getenv func(string) string) int64 {
	if getenv == nil {
		return DefaultMaxPooledBytes
	}
	raw := strings.TrimSpace(getenv("STRUKTURA_MCP_MAX_POOL_BYTES"))
	if raw == "" {
		return DefaultMaxPooledBytes
	}
	value, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || value <= 0 {
		return DefaultMaxPooledBytes
	}
	return value
}

func MaxConcurrentCallsFromEnv(getenv func(string) string) int {
	if getenv == nil {
		return DefaultMaxConcurrentCalls
	}
	raw := strings.TrimSpace(getenv("STRUKTURA_MCP_MAX_CONCURRENT_CALLS"))
	if raw == "" {
		return DefaultMaxConcurrentCalls
	}
	value, err := strconv.Atoi(raw)
	if err != nil || value <= 0 {
		return DefaultMaxConcurrentCalls
	}
	return value
}

func CacheMaxBytesFromEnv(getenv func(string) string) int64 {
	if getenv == nil {
		return 0
	}
	raw := strings.TrimSpace(getenv("STRUKTURA_MCP_CACHE_MAX_BYTES"))
	if raw == "" {
		return 0
	}
	value, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return 0
	}
	if value < 0 {
		return -1
	}
	return value
}

func WatchMaxPathsFromEnv(getenv func(string) string) int {
	if getenv == nil {
		return 0
	}
	raw := strings.TrimSpace(getenv("STRUKTURA_MCP_WATCH_MAX_PATHS"))
	if raw == "" {
		return 0
	}
	value, err := strconv.Atoi(raw)
	if err != nil {
		return 0
	}
	return value
}

func (p *Pool) validateRoot(root string) (string, error) {
	if p.policy == nil {
		return root, nil
	}
	return p.policy.Validate(root)
}

func (p *Pool) resolveRoot(root string) (string, error) {
	root = strings.TrimSpace(root)
	if root == "" {
		if p.defaultRoot == "" {
			return "", errors.New("root is required")
		}
		root = p.defaultRoot
	}
	return p.validateRoot(root)
}

// openIndex resolves root (applying DefaultRoot when omitted), validates it
// with RootPolicy once, and returns the pooled index together with the
// canonical root to use in library requests.
func (p *Pool) acquire(ctx context.Context) error {
	if p.semaphore == nil {
		return nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	select {
	case p.semaphore <- struct{}{}:
		return nil
	case <-ctx.Done():
		return fmt.Errorf("pool concurrency limit: %w", ctx.Err())
	}
}

func (p *Pool) releasePermit() {
	if p.semaphore != nil {
		<-p.semaphore
	}
}

func (p *Pool) openIndex(ctx context.Context, root string, maxFileSize int64, ignoreDirs []string, cacheDir string, refreshTTL time.Duration) (string, *repomap.Index, func(), error) {
	resolvedRoot, err := p.resolveRoot(root)
	if err != nil {
		return "", nil, nil, err
	}
	if err := p.acquire(ctx); err != nil {
		return "", nil, nil, err
	}
	if ctx != nil {
		if err := ctx.Err(); err != nil {
			p.releasePermit()
			return "", nil, nil, err
		}
	}
	idx, release, err := p.getResolvedWithTTL(resolvedRoot, maxFileSize, ignoreDirs, cacheDir, refreshTTL)
	if err != nil {
		p.releasePermit()
		return "", nil, nil, err
	}
	var once sync.Once
	releaseAll := func() {
		once.Do(func() {
			release()
			p.releasePermit()
		})
	}
	return resolvedRoot, idx, releaseAll, nil
}

func (p *Pool) get(root string, maxFileSize int64, ignoreDirs []string, cacheDir string) (*repomap.Index, func(), error) {
	return p.getWithTTL(root, maxFileSize, ignoreDirs, cacheDir, 0)
}

func (p *Pool) getWithTTL(root string, maxFileSize int64, ignoreDirs []string, cacheDir string, refreshTTL time.Duration) (*repomap.Index, func(), error) {
	validatedRoot, err := p.resolveRoot(root)
	if err != nil {
		return nil, nil, err
	}
	return p.getResolvedWithTTL(validatedRoot, maxFileSize, ignoreDirs, cacheDir, refreshTTL)
}

func (p *Pool) getResolvedWithTTL(validatedRoot string, maxFileSize int64, ignoreDirs []string, cacheDir string, refreshTTL time.Duration) (*repomap.Index, func(), error) {
	if refreshTTL < 0 {
		refreshTTL = 0
	}
	normalizedIgnoreDirs := normalizeIgnoreDirs(ignoreDirs)
	key := indexKey{
		root:        validatedRoot,
		maxFileSize: maxFileSize,
		ignoreDirs:  strings.Join(normalizedIgnoreDirs, "\x00"),
		cacheDir:    strings.TrimSpace(cacheDir),
		refreshTTL:  refreshTTL,
	}

	p.mu.Lock()
	defer p.mu.Unlock()

	if pooled := p.indexes[key]; pooled != nil {
		p.order.MoveToFront(pooled.elem)
		pooled.refs++
		return pooled.index, p.releaseFunc(pooled), nil
	}

	// Evict before creating the new index so the pool never exceeds its entry
	// or memory cap after a successful creation.
	if p.maxEntries > 0 {
		for len(p.indexes) >= p.maxEntries {
			back := p.order.Back()
			if back == nil {
				break
			}
			p.evictPooledLocked(back.Value.(*pooledIndex))
		}
	}
	if p.maxTotalBytes > 0 {
		for p.totalBytes > p.maxTotalBytes && len(p.indexes) > 0 {
			back := p.order.Back()
			if back == nil {
				break
			}
			p.evictPooledLocked(back.Value.(*pooledIndex))
		}
	}

	idx, err := repomap.NewIndex(validatedRoot, repomap.IndexOptions{
		MaxFileSize:      maxFileSize,
		IgnoreDirs:       normalizedIgnoreDirs,
		CacheDir:         key.cacheDir,
		CacheMaxBytes:    p.cacheMaxBytes,
		RefreshTTL:       refreshTTL,
		SemanticProvider: p.semanticProvider,
	})
	if err != nil {
		return nil, nil, err
	}
	pooled := &pooledIndex{key: key, index: idx, refs: 1}
	if p.watchInterval > 0 {
		watchCtx, cancel := context.WithCancel(context.Background())
		watcher := idx.NewWatcher(repomap.WatchOptions{Interval: p.watchInterval, MaxChangedPaths: p.watchMaxPaths})
		pooled.watcher = watcher
		pooled.cancel = cancel
		go func() { _ = watcher.Run(watchCtx) }()
	}
	pooled.elem = p.order.PushFront(pooled)
	p.indexes[key] = pooled
	return idx, p.releaseFunc(pooled), nil
}

func (p *Pool) evictPooledLocked(old *pooledIndex) {
	if old == nil || old.evicted {
		return
	}
	p.order.Remove(old.elem)
	delete(p.indexes, old.key)
	old.evicted = true
	p.evictions++
	p.totalBytes -= old.weight
	if p.totalBytes < 0 {
		p.totalBytes = 0
	}
	old.weight = 0
	old.stopWatcher()
	if old.refs == 0 {
		old.index.Close()
	}
}

func (p *Pool) enforcePoolLimitsLocked(protect *pooledIndex) {
	for {
		overEntries := p.maxEntries > 0 && len(p.indexes) > p.maxEntries
		overBytes := p.maxTotalBytes > 0 && p.totalBytes > p.maxTotalBytes
		if !overEntries && !overBytes {
			return
		}
		var candidate *pooledIndex
		for elem := p.order.Back(); elem != nil; elem = elem.Prev() {
			pooled := elem.Value.(*pooledIndex)
			if pooled == protect && len(p.indexes) <= 1 {
				break
			}
			if pooled != protect {
				candidate = pooled
				break
			}
		}
		if candidate == nil {
			return
		}
		p.evictPooledLocked(candidate)
	}
}

func (p *pooledIndex) stopWatcher() {
	if p.cancel != nil {
		p.cancel()
		p.cancel = nil
	}
}

func (p *Pool) releaseFunc(pooled *pooledIndex) func() {
	var once sync.Once
	return func() {
		once.Do(func() {
			p.mu.Lock()
			defer p.mu.Unlock()
			if !pooled.evicted {
				weight := pooled.index.FootprintBytes()
				p.totalBytes += weight - pooled.weight
				if p.totalBytes < 0 {
					p.totalBytes = 0
				}
				pooled.weight = weight
			}
			pooled.refs--
			if pooled.evicted && pooled.refs == 0 {
				pooled.index.Close()
			}
			p.enforcePoolLimitsLocked(pooled)
		})
	}
}

func normalizeIgnoreDirs(ignoreDirs []string) []string {
	if len(ignoreDirs) == 0 {
		return nil
	}
	normalized := make([]string, 0, len(ignoreDirs))
	for _, raw := range ignoreDirs {
		value := strings.Trim(strings.TrimSpace(filepath.ToSlash(raw)), "/")
		if value == "" || value == "." {
			continue
		}
		normalized = append(normalized, value)
	}
	if len(normalized) == 0 {
		return nil
	}
	slices.Sort(normalized)
	return slices.Compact(normalized)
}

// Close marks every pooled index for closure and closes entries that have no
// in-flight references. In-flight releases close evicted indexes when their
// last reference returns.
func (p *Pool) Close() {
	p.mu.Lock()
	defer p.mu.Unlock()

	for _, pooled := range p.indexes {
		pooled.evicted = true
		pooled.stopWatcher()
		if pooled.refs == 0 {
			pooled.index.Close()
		}
	}
	p.order.Init()
	p.indexes = make(map[indexKey]*pooledIndex)
	p.totalBytes = 0
}

// Command struktura-mcp-http serves the Struktura MCP tools over streamable
// HTTP with bearer authentication and allowed-root containment. Protocol and
// tool behavior live in internal/adapter; this binary only handles HTTP
// configuration, auth, root policy, sessions, and shutdown.
package main

import (
	"context"
	"crypto/subtle"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/alecnm/struktura-mcp/internal/adapter"
	"github.com/alecnm/struktura-mcp/internal/rootguard"
	"github.com/alecnm/struktura/pkg/repomap"
)

const (
	defaultListenAddress  = "127.0.0.1:8765"
	defaultSessionTimeout = 30 * time.Minute
)

type stringSliceFlag []string

func (f *stringSliceFlag) String() string { return strings.Join(*f, ",") }
func (f *stringSliceFlag) Set(value string) error {
	*f = append(*f, value)
	return nil
}

type config struct {
	listen         string
	token          string
	allowedRoots   []string
	maxIndexes     int
	sessionTimeout time.Duration
	watchInterval  time.Duration
	semanticURL    string
	semanticToken  string
	embeddingsFile string
	maxPoolBytes   int64
	maxConcurrent  int
	cacheMaxBytes  int64
	watchMaxPaths  int
}

func parseConfig(args []string, getenv func(string) string, stderr io.Writer) (config, error) {
	fs := flag.NewFlagSet("struktura-mcp-http", flag.ContinueOnError)
	fs.SetOutput(stderr)
	var (
		listen         string
		token          string
		allowed        stringSliceFlag
		maxIndexes     int
		sessionTimeout time.Duration
		watchInterval  time.Duration
		semanticURL    string
		semanticToken  string
		embeddingsFile string
		maxPoolBytes   int64
		maxConcurrent  int
		cacheMaxBytes  int64
		watchMaxPaths  int
	)
	fs.StringVar(&listen, "listen", defaultListenAddress, "HTTP listen address")
	fs.StringVar(&token, "token", strings.TrimSpace(getenv("STRUKTURA_HTTP_TOKEN")), "bearer auth token (or STRUKTURA_HTTP_TOKEN)")
	fs.Var(&allowed, "allow-root", "repository root allowed for tool calls (repeatable; or STRUKTURA_HTTP_ALLOWED_ROOTS comma-separated)")
	fs.IntVar(&maxIndexes, "max-indexes", adapter.PoolLimitFromEnv(getenv), "maximum pooled indexes")
	fs.DurationVar(&sessionTimeout, "session-timeout", defaultSessionTimeout, "idle MCP HTTP session timeout")
	fs.DurationVar(&watchInterval, "watch-interval", adapter.WatchIntervalFromEnv(getenv), "optional background index watcher polling interval (0 disables)")
	fs.Int64Var(&maxPoolBytes, "max-pool-bytes", adapter.PoolBytesFromEnv(getenv), "estimated pooled index memory cap in bytes (0/default 512MiB, negative unlimited)")
	fs.IntVar(&maxConcurrent, "max-concurrent-calls", adapter.MaxConcurrentCallsFromEnv(getenv), "maximum concurrent pooled index operations (0/default 4, negative unlimited)")
	fs.Int64Var(&cacheMaxBytes, "cache-max-bytes", adapter.CacheMaxBytesFromEnv(getenv), "per-index disk cache byte cap (0 uses library default, negative unlimited)")
	fs.IntVar(&watchMaxPaths, "watch-max-paths", adapter.WatchMaxPathsFromEnv(getenv), "maximum changed paths refreshed per watcher poll (0 uses library default, negative unlimited)")
	semanticDefaults := adapter.SemanticHTTPConfigFromEnv(getenv)
	fs.StringVar(&semanticURL, "semantic-url", semanticDefaults.URL, "optional semantic search provider URL (or STRUKTURA_MCP_SEMANTIC_URL)")
	fs.StringVar(&semanticToken, "semantic-token", semanticDefaults.Token, "optional semantic provider bearer token (or STRUKTURA_MCP_SEMANTIC_TOKEN)")
	fs.StringVar(&embeddingsFile, "embeddings-file", strings.TrimSpace(getenv("STRUKTURA_MCP_EMBEDDINGS_FILE")), "optional local JSON embeddings index (or STRUKTURA_MCP_EMBEDDINGS_FILE)")
	if err := fs.Parse(args); err != nil {
		return config{}, err
	}
	if len(allowed) == 0 {
		for _, entry := range strings.Split(getenv("STRUKTURA_HTTP_ALLOWED_ROOTS"), ",") {
			if value := strings.TrimSpace(entry); value != "" {
				allowed = append(allowed, value)
			}
		}
	}
	if strings.TrimSpace(token) == "" {
		return config{}, errors.New("bearer token is required via --token or STRUKTURA_HTTP_TOKEN")
	}
	if len(allowed) == 0 {
		return config{}, errors.New("at least one allowed root is required via --allow-root or STRUKTURA_HTTP_ALLOWED_ROOTS")
	}
	return config{
		listen:         listen,
		token:          token,
		allowedRoots:   []string(allowed),
		maxIndexes:     maxIndexes,
		sessionTimeout: sessionTimeout,
		watchInterval:  watchInterval,
		semanticURL:    semanticURL,
		semanticToken:  semanticToken,
		embeddingsFile: embeddingsFile,
		maxPoolBytes:   maxPoolBytes,
		maxConcurrent:  maxConcurrent,
		cacheMaxBytes:  cacheMaxBytes,
		watchMaxPaths:  watchMaxPaths,
	}, nil
}

func requireBearer(token string, next http.Handler) http.Handler {
	tokenBytes := []byte(token)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		parts := strings.Fields(r.Header.Get("Authorization"))
		if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") ||
			subtle.ConstantTimeCompare([]byte(parts[1]), tokenBytes) != 1 {
			w.Header().Set("WWW-Authenticate", `Bearer realm="struktura"`)
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func newHandler(pool *adapter.Pool, token string, sessionTimeout time.Duration) http.Handler {
	server := adapter.NewServer(pool)
	mcpHandler := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server {
		return server
	}, &mcp.StreamableHTTPOptions{SessionTimeout: sessionTimeout})

	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		w.Header().Set("Content-Type", "text/plain")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok\n"))
	})
	mux.Handle("/mcp", requireBearer(token, mcpHandler))
	mux.Handle("/metrics", requireBearer(token, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var polls, refreshes, refreshedPaths, errors int64
		for _, stats := range pool.WatcherStats() {
			polls += stats.Polls
			refreshes += stats.Refreshes
			refreshedPaths += stats.RefreshedPaths
			errors += stats.Errors
		}
		w.Header().Set("Content-Type", "text/plain; version=0.0.4")
		fmt.Fprintf(w, "# TYPE struktura_mcp_pool_indexes gauge\nstruktura_mcp_pool_indexes %d\n", pool.Len())
		fmt.Fprintf(w, "# TYPE struktura_mcp_pool_capacity gauge\nstruktura_mcp_pool_capacity %d\n", pool.MaxEntries())
		fmt.Fprintf(w, "# TYPE struktura_mcp_pool_estimated_bytes gauge\nstruktura_mcp_pool_estimated_bytes %d\n", pool.EstimatedBytes())
		fmt.Fprintf(w, "# TYPE struktura_mcp_pool_max_bytes gauge\nstruktura_mcp_pool_max_bytes %d\n", pool.MaxTotalBytes())
		fmt.Fprintf(w, "# TYPE struktura_mcp_pool_evictions_total counter\nstruktura_mcp_pool_evictions_total %d\n", pool.Evictions())
		fmt.Fprintf(w, "# TYPE struktura_mcp_pool_max_concurrent_calls gauge\nstruktura_mcp_pool_max_concurrent_calls %d\n", pool.MaxConcurrentCalls())
		fmt.Fprintf(w, "# TYPE struktura_mcp_watcher_polls_total counter\nstruktura_mcp_watcher_polls_total %d\n", polls)
		fmt.Fprintf(w, "# TYPE struktura_mcp_watcher_refreshes_total counter\nstruktura_mcp_watcher_refreshes_total %d\n", refreshes)
		fmt.Fprintf(w, "# TYPE struktura_mcp_watcher_refreshed_paths_total counter\nstruktura_mcp_watcher_refreshed_paths_total %d\n", refreshedPaths)
		fmt.Fprintf(w, "# TYPE struktura_mcp_watcher_errors_total counter\nstruktura_mcp_watcher_errors_total %d\n", errors)
	})))
	return mux
}

func main() {
	cfg, err := parseConfig(os.Args[1:], os.Getenv, os.Stderr)
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return
		}
		fmt.Fprintf(os.Stderr, "struktura-mcp-http: %v\n", err)
		os.Exit(2)
	}
	allowed, err := rootguard.New(cfg.allowedRoots)
	if err != nil {
		fmt.Fprintf(os.Stderr, "struktura-mcp-http: %v\n", err)
		os.Exit(2)
	}
	var semanticProvider repomap.SemanticSearchProvider
	if strings.TrimSpace(cfg.embeddingsFile) != "" {
		provider, providerErr := repomap.LoadFileEmbeddingProvider(cfg.embeddingsFile, nil)
		if providerErr != nil {
			fmt.Fprintf(os.Stderr, "struktura-mcp-http: %v\n", providerErr)
			os.Exit(2)
		}
		semanticProvider = provider
	} else if strings.TrimSpace(cfg.semanticURL) != "" {
		semanticProvider = adapter.NewHTTPSemanticProvider(cfg.semanticURL, cfg.semanticToken, nil)
	}
	pool := adapter.NewPool(adapter.PoolOptions{
		MaxEntries:         cfg.maxIndexes,
		RootPolicy:         allowed,
		WatchInterval:      cfg.watchInterval,
		SemanticProvider:   semanticProvider,
		MaxTotalBytes:      cfg.maxPoolBytes,
		MaxConcurrentCalls: cfg.maxConcurrent,
		CacheMaxBytes:      cfg.cacheMaxBytes,
		WatchMaxPaths:      cfg.watchMaxPaths,
	})
	defer pool.Close()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	httpServer := &http.Server{
		Addr:              cfg.listen,
		Handler:           newHandler(pool, cfg.token, cfg.sessionTimeout),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}
	errCh := make(chan error, 1)
	go func() {
		errCh <- httpServer.ListenAndServe()
	}()
	log.Printf("struktura-mcp-http listening on %s (MCP endpoint /mcp)", cfg.listen)

	select {
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = httpServer.Shutdown(shutdownCtx)
	case serveErr := <-errCh:
		if serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
			fmt.Fprintf(os.Stderr, "struktura-mcp-http: %v\n", serveErr)
			os.Exit(1)
		}
	}
}

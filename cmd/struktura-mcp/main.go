// Command struktura-mcp is the local stdio MCP server over the Struktura
// pkg/repomap library. It contains only stdio process wiring; schemas,
// handlers, and the index pool live in internal/adapter.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/alecnm/struktura-mcp/internal/adapter"
	"github.com/alecnm/struktura-mcp/internal/version"
)

func newPoolFromEnv() *adapter.Pool {
	pool, _ := newPoolFromEnvWithError()
	return pool
}

func newPoolFromEnvWithError() (*adapter.Pool, error) {
	defaultRoot := ""
	if wd, err := os.Getwd(); err == nil {
		defaultRoot = wd
	}
	semanticProvider, err := adapter.SemanticProviderFromEnv(os.Getenv)
	if err != nil {
		return nil, err
	}
	return adapter.NewPool(adapter.PoolOptions{
		MaxEntries:            adapter.PoolLimitFromEnv(os.Getenv),
		AllowQueryOverrideDir: true,
		WatchInterval:         adapter.WatchIntervalFromEnv(os.Getenv),
		SemanticProvider:      semanticProvider,
		DefaultRoot:           defaultRoot,
		MaxTotalBytes:         adapter.PoolBytesFromEnv(os.Getenv),
		MaxConcurrentCalls:    adapter.MaxConcurrentCallsFromEnv(os.Getenv),
		CacheMaxBytes:         adapter.CacheMaxBytesFromEnv(os.Getenv),
		WatchMaxPaths:         adapter.WatchMaxPathsFromEnv(os.Getenv),
	}), nil
}

func run(ctx context.Context, transport mcp.Transport, pool *adapter.Pool) error {
	return adapter.Run(ctx, transport, pool)
}

func printVersionIfRequested(args []string, stdout io.Writer) bool {
	if len(args) == 0 {
		return false
	}
	switch args[0] {
	case "version", "--version", "-version":
		fmt.Fprintln(stdout, version.String())
		return true
	}
	return false
}

func main() {
	if printVersionIfRequested(os.Args[1:], os.Stdout) {
		return
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := newPoolFromEnvWithError()
	if err != nil {
		fmt.Fprintf(os.Stderr, "struktura-mcp: %v\n", err)
		os.Exit(1)
	}
	if err := run(ctx, &mcp.StdioTransport{}, pool); err != nil && !errors.Is(err, context.Canceled) {
		fmt.Fprintf(os.Stderr, "struktura-mcp: %v\n", err)
		os.Exit(1)
	}
}

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/alecnm/struktura-mcp/internal/adapter"
)

func TestVersionFlag(t *testing.T) {
	t.Parallel()

	t.Run("requested", func(t *testing.T) {
		for _, args := range [][]string{{"--version"}, {"-version"}, {"version"}} {
			var out bytes.Buffer
			if !printVersionIfRequested(args, &out) {
				t.Fatalf("printVersionIfRequested(%q) = false, want true", args)
			}
			line := strings.TrimSpace(out.String())
			if !strings.HasPrefix(line, "struktura-mcp ") || !strings.Contains(line, "commit ") || !strings.Contains(line, "built ") {
				t.Fatalf("version output %q missing expected metadata", line)
			}
		}
	})
	t.Run("not requested", func(t *testing.T) {
		var out bytes.Buffer
		if printVersionIfRequested(nil, &out) {
			t.Fatal("printVersionIfRequested(nil) = true, want false")
		}
		if printVersionIfRequested([]string{"other"}, &out) {
			t.Fatal("printVersionIfRequested([other]) = true, want false")
		}
		if out.Len() != 0 {
			t.Fatalf("unexpected output: %q", out.String())
		}
	})
}

func TestNewPoolFromEnv(t *testing.T) {
	t.Run("valid limit", func(t *testing.T) {
		t.Setenv("STRUKTURA_MCP_MAX_INDEXES", "3")
		if got := newPoolFromEnv().MaxEntries(); got != 3 {
			t.Fatalf("MaxEntries() = %d, want 3", got)
		}
	})
	t.Run("invalid limit falls back", func(t *testing.T) {
		t.Setenv("STRUKTURA_MCP_MAX_INDEXES", "invalid")
		if got := newPoolFromEnv().MaxEntries(); got != adapter.DefaultMaxPooledIndexes {
			t.Fatalf("MaxEntries() = %d, want default", got)
		}
	})
}

func TestRunWiresSharedAdapterOverInMemoryTransport(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "target.go"), []byte("package main\n\nfunc Target() {}\n"), 0o644); err != nil {
		t.Fatalf("write fixture: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	serverTransport, clientTransport := mcp.NewInMemoryTransports()
	pool := newPoolFromEnv()
	serverDone := make(chan error, 1)
	go func() {
		serverDone <- run(ctx, serverTransport, pool)
	}()

	client := mcp.NewClient(&mcp.Implementation{Name: "stdio-test", Version: "1.0.0"}, nil)
	session, err := client.Connect(ctx, clientTransport, nil)
	if err != nil {
		cancel()
		t.Fatalf("connect test client: %v", err)
	}
	t.Cleanup(func() {
		_ = session.Close()
		cancel()
		select {
		case err := <-serverDone:
			if err != nil && !errors.Is(err, context.Canceled) {
				t.Errorf("run returned error: %v", err)
			}
		case <-time.After(5 * time.Second):
			t.Errorf("timed out waiting for run to stop")
		}
	})

	callCtx, callCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer callCancel()

	listRes, err := session.ListTools(callCtx, nil)
	if err != nil {
		t.Fatalf("ListTools returned error: %v", err)
	}
	names := make([]string, 0, len(listRes.Tools))
	for _, tool := range listRes.Tools {
		names = append(names, tool.Name)
	}
	sort.Strings(names)
	want := []string{"build_context", "file_outline", "generate_repo_map", "impact_analysis", "neighborhood", "search_symbols", "symbol_body"}
	if strings.Join(names, ",") != strings.Join(want, ",") {
		t.Fatalf("tool names = %v, want %v", names, want)
	}

	res, err := session.CallTool(callCtx, &mcp.CallToolParams{
		Name:      "generate_repo_map",
		Arguments: map[string]any{"root": root},
	})
	if err != nil {
		t.Fatalf("CallTool returned protocol error: %v", err)
	}
	if res.IsError {
		t.Fatalf("generate_repo_map returned tool error: %s", resultText(t, res))
	}
	var out struct {
		TokenLimit  int    `json:"token_limit"`
		RenderedMap string `json:"rendered_map"`
		TokenCount  int    `json:"token_count"`
		Truncated   bool   `json:"truncated"`
	}
	if err := json.Unmarshal([]byte(resultText(t, res)), &out); err != nil {
		t.Fatalf("decode result: %v", err)
	}
	if out.TokenLimit != adapter.DefaultMaxContextWindow || !strings.Contains(out.RenderedMap, "Target") {
		t.Fatalf("unexpected result: %+v", out)
	}

	// root is optional for local stdio and defaults to the server working directory.
	defaultRootRes, err := session.CallTool(callCtx, &mcp.CallToolParams{
		Name:      "search_symbols",
		Arguments: map[string]any{"query": "main"},
	})
	if err != nil {
		t.Fatalf("CallTool without root returned protocol error: %v", err)
	}
	if defaultRootRes.IsError {
		t.Fatalf("stdio search_symbols without root should use cwd default: %s", resultText(t, defaultRootRes))
	}

	overrideRes, err := session.CallTool(callCtx, &mcp.CallToolParams{
		Name: "generate_repo_map",
		Arguments: map[string]any{
			"root":               root,
			"query_override_dir": t.TempDir(),
		},
	})
	if err != nil {
		t.Fatalf("CallTool with query override returned protocol error: %v", err)
	}
	if overrideRes.IsError {
		t.Fatalf("stdio query_override_dir should be allowed: %s", resultText(t, overrideRes))
	}
}

func resultText(t *testing.T, res *mcp.CallToolResult) string {
	t.Helper()
	if res.StructuredContent != nil {
		raw, err := json.Marshal(res.StructuredContent)
		if err != nil {
			t.Fatalf("marshal structured content: %v", err)
		}
		return string(raw)
	}
	if len(res.Content) == 0 {
		t.Fatal("tool result has no content")
	}
	text, ok := res.Content[0].(*mcp.TextContent)
	if !ok {
		t.Fatalf("content type = %T, want *mcp.TextContent", res.Content[0])
	}
	return text.Text
}

func TestNewPoolDefaultsRootFromEnv(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "envtarget.go"), []byte("package main\n\nfunc EnvTarget() {}\n"), 0o644); err != nil {
		t.Fatalf("write fixture: %v", err)
	}
	t.Setenv("STRUKTURA_MCP_DEFAULT_ROOT", root)

	ctx, cancel := context.WithCancel(context.Background())
	serverTransport, clientTransport := mcp.NewInMemoryTransports()
	pool := newPoolFromEnv()
	serverDone := make(chan error, 1)
	go func() { serverDone <- run(ctx, serverTransport, pool) }()
	client := mcp.NewClient(&mcp.Implementation{Name: "default-root-test", Version: "1.0.0"}, nil)
	session, err := client.Connect(ctx, clientTransport, nil)
	if err != nil {
		cancel()
		t.Fatalf("connect test client: %v", err)
	}
	defer func() {
		_ = session.Close()
		cancel()
		select {
		case err := <-serverDone:
			if err != nil && !errors.Is(err, context.Canceled) {
				t.Errorf("run returned error: %v", err)
			}
		case <-time.After(5 * time.Second):
			t.Errorf("timed out waiting for run to stop")
		}
	}()

	callCtx, callCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer callCancel()
	res, err := session.CallTool(callCtx, &mcp.CallToolParams{
		Name:      "search_symbols",
		Arguments: map[string]any{"query": "EnvTarget"},
	})
	if err != nil {
		t.Fatalf("CallTool returned protocol error: %v", err)
	}
	if res.IsError {
		t.Fatalf("search_symbols with env default root returned tool error: %s", resultText(t, res))
	}
	if !strings.Contains(resultText(t, res), "EnvTarget") {
		t.Fatalf("search result missing EnvTarget from env default root: %s", resultText(t, res))
	}
}

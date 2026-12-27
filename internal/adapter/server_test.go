package adapter

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/alecnm/struktura-mcp/internal/version"
	"github.com/alecnm/struktura/pkg/model"
	"github.com/alecnm/struktura/pkg/repomap"
)

func writeFixture(t *testing.T) string {
	t.Helper()

	root := t.TempDir()
	files := map[string]string{
		"target.go": "package main\n\nfunc Target() {\n\tHelper()\n}\n",
		"caller.go": "package main\n\nfunc Caller() {\n\tTarget()\n\tTarget()\n}\n",
		"helper.go": "package main\n\nfunc Helper() {}\n",
	}
	for name, content := range files {
		path := filepath.Join(root, name)
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatalf("write fixture %q: %v", name, err)
		}
	}
	return root
}

func newTestSession(t *testing.T) *mcp.ClientSession {
	t.Helper()
	return newTestSessionWithPool(t, NewPool(PoolOptions{MaxEntries: PoolLimitFromEnv(os.Getenv)}))
}

func newTestSessionWithPool(t *testing.T, pool *Pool) *mcp.ClientSession {
	t.Helper()
	return connectTestSession(t, func(ctx context.Context, transport mcp.Transport) error {
		return Run(ctx, transport, pool)
	})
}

func connectTestSession(t *testing.T, start func(context.Context, mcp.Transport) error) *mcp.ClientSession {
	t.Helper()

	ctx, cancel := context.WithCancel(context.Background())
	serverTransport, clientTransport := mcp.NewInMemoryTransports()

	serverDone := make(chan error, 1)
	go func() {
		serverDone <- start(ctx, serverTransport)
	}()

	client := mcp.NewClient(&mcp.Implementation{Name: "struktura-test", Version: "0.1.0"}, nil)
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
			if err != nil && !errors.Is(err, context.Canceled) && !errors.Is(err, io.ErrClosedPipe) {
				t.Errorf("server run returned error: %v", err)
			}
		case <-time.After(5 * time.Second):
			t.Errorf("timed out waiting for server run to stop")
		}
	})

	return session
}

func testContext(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	t.Cleanup(cancel)
	return ctx
}

func callTool(t *testing.T, ctx context.Context, session *mcp.ClientSession, name string, args map[string]any) *mcp.CallToolResult {
	t.Helper()
	res, err := session.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("CallTool(%q) returned protocol error: %v", name, err)
	}
	if res == nil {
		t.Fatalf("CallTool(%q) returned nil result", name)
	}
	return res
}

func textContent(t *testing.T, res *mcp.CallToolResult) string {
	t.Helper()
	if res.StructuredContent != nil {
		raw, err := json.Marshal(res.StructuredContent)
		if err != nil {
			t.Fatalf("marshal structured content: %v", err)
		}
		return string(raw)
	}
	if len(res.Content) == 0 {
		t.Fatalf("tool result has no content")
	}
	text, ok := res.Content[0].(*mcp.TextContent)
	if !ok {
		t.Fatalf("tool result content[0] type = %T, want *mcp.TextContent", res.Content[0])
	}
	return text.Text
}

func TestServerInfoVersion(t *testing.T) {
	session := newTestSession(t)
	result := session.InitializeResult()
	if result == nil || result.ServerInfo == nil {
		t.Fatal("InitializeResult missing ServerInfo")
	}
	if result.ServerInfo.Name != serverName {
		t.Fatalf("serverInfo.name = %q, want %q", result.ServerInfo.Name, serverName)
	}
	if result.ServerInfo.Version != version.Current().Version {
		t.Fatalf("serverInfo.version = %q, want %q", result.ServerInfo.Version, version.Current().Version)
	}
}

func TestToolsList(t *testing.T) {
	t.Parallel()

	session := newTestSession(t)
	ctx := testContext(t)

	res, err := session.ListTools(ctx, nil)
	if err != nil {
		t.Fatalf("ListTools returned error: %v", err)
	}

	names := make([]string, 0, len(res.Tools))
	for _, tool := range res.Tools {
		names = append(names, tool.Name)
		if strings.TrimSpace(tool.Description) == "" {
			t.Errorf("tool %q has empty description", tool.Name)
		}
		if tool.InputSchema == nil {
			t.Errorf("tool %q has nil input schema", tool.Name)
		}
	}
	sort.Strings(names)

	want := []string{"build_context", "file_outline", "generate_repo_map", "impact_analysis", "neighborhood", "search_symbols", "symbol_body"}
	if !reflect.DeepEqual(names, want) {
		t.Fatalf("tool names = %v, want %v", names, want)
	}
}

func TestGenerateRepoMapTool(t *testing.T) {
	t.Parallel()

	session := newTestSession(t)
	ctx := testContext(t)
	root := writeFixture(t)

	t.Run("DefaultTokenLimit", func(t *testing.T) {
		res := callTool(t, ctx, session, "generate_repo_map", map[string]any{"root": root})
		if res.IsError {
			t.Fatalf("generate_repo_map returned tool error: %s", textContent(t, res))
		}
		var out generateRepoMapResult
		if err := json.Unmarshal([]byte(textContent(t, res)), &out); err != nil {
			t.Fatalf("decode generate_repo_map output: %v", err)
		}
		if out.TokenLimit != DefaultMaxContextWindow {
			t.Fatalf("TokenLimit = %d, want %d", out.TokenLimit, DefaultMaxContextWindow)
		}
		if out.TokenCount <= 0 || out.TokenCount > out.TokenLimit {
			t.Fatalf("TokenCount = %d, want in (0, %d]", out.TokenCount, out.TokenLimit)
		}
		if out.Truncated {
			t.Fatalf("Truncated = true for default budget, want false")
		}
		if !strings.Contains(out.RenderedMap, "Target") {
			t.Fatalf("RenderedMap missing Target: %q", out.RenderedMap)
		}
	})

	t.Run("ExplicitTokenLimit", func(t *testing.T) {
		res := callTool(t, ctx, session, "generate_repo_map", map[string]any{
			"root":        root,
			"token_limit": 32,
		})
		if res.IsError {
			t.Fatalf("generate_repo_map returned tool error: %s", textContent(t, res))
		}
		var out generateRepoMapResult
		if err := json.Unmarshal([]byte(textContent(t, res)), &out); err != nil {
			t.Fatalf("decode generate_repo_map output: %v", err)
		}
		if out.TokenLimit != 32 {
			t.Fatalf("TokenLimit = %d, want 32", out.TokenLimit)
		}
		if out.TokenCount > out.TokenLimit {
			t.Fatalf("TokenCount = %d exceeds limit %d", out.TokenCount, out.TokenLimit)
		}
	})

	t.Run("ChangedFiles", func(t *testing.T) {
		res := callTool(t, ctx, session, "generate_repo_map", map[string]any{
			"root":          root,
			"token_limit":   8192,
			"changed_files": []string{"caller.go"},
		})
		if res.IsError {
			t.Fatalf("generate_repo_map changed_files returned tool error: %s", textContent(t, res))
		}
		var out generateRepoMapResult
		if err := json.Unmarshal([]byte(textContent(t, res)), &out); err != nil {
			t.Fatalf("decode generate_repo_map changed output: %v", err)
		}
		if !reflect.DeepEqual(out.ChangedFiles, []string{"caller.go"}) {
			t.Fatalf("ChangedFiles = %v, want [caller.go]", out.ChangedFiles)
		}
	})

	t.Run("GitChangedOutsideRepository", func(t *testing.T) {
		res := callTool(t, ctx, session, "generate_repo_map", map[string]any{
			"root":        root,
			"token_limit": 8192,
			"git_changed": true,
		})
		if res.IsError == false {
			t.Fatal("expected git_changed outside repository to return tool error")
		}
	})

	t.Run("MaxLineLength", func(t *testing.T) {
		longRoot := t.TempDir()
		longLine := "var LongHidden = \"" + strings.Repeat("x", 80) + "\""
		if err := os.WriteFile(filepath.Join(longRoot, "short.go"), []byte("package main\nfunc ShortVisible() {}\n"), 0o644); err != nil {
			t.Fatalf("write short fixture: %v", err)
		}
		if err := os.WriteFile(filepath.Join(longRoot, "long.go"), []byte("package main\n"+longLine+"\n"), 0o644); err != nil {
			t.Fatalf("write long fixture: %v", err)
		}
		res := callTool(t, ctx, session, "generate_repo_map", map[string]any{
			"root":            longRoot,
			"token_limit":     8192,
			"max_line_length": 60,
		})
		if res.IsError {
			t.Fatalf("generate_repo_map returned tool error: %s", textContent(t, res))
		}
		var out generateRepoMapResult
		if err := json.Unmarshal([]byte(textContent(t, res)), &out); err != nil {
			t.Fatalf("decode generate_repo_map output: %v", err)
		}
		if strings.Contains(out.RenderedMap, "LongHidden") {
			t.Fatalf("expected long-line symbol to be skipped: %q", out.RenderedMap)
		}
		if !strings.Contains(out.RenderedMap, "ShortVisible") {
			t.Fatalf("expected normal symbol in map: %q", out.RenderedMap)
		}
		if !strings.Contains(strings.Join(out.Warnings, "\n"), "long.go") {
			t.Fatalf("expected long.go warning, got %v", out.Warnings)
		}
	})
}

func TestSearchSymbolsTool(t *testing.T) {
	t.Parallel()

	root := writeFixture(t)
	pool := NewPool(PoolOptions{MaxEntries: 4})
	session := newTestSessionWithPool(t, pool)
	ctx := testContext(t)
	args := map[string]any{
		"root":         root,
		"query":        "Target",
		"token_budget": 1000,
	}

	res := callTool(t, ctx, session, "search_symbols", args)
	if res.IsError {
		t.Fatalf("search_symbols returned tool error: %s", textContent(t, res))
	}
	var out model.SearchSymbolsResponse
	if err := json.Unmarshal([]byte(textContent(t, res)), &out); err != nil {
		t.Fatalf("decode search_symbols output: %v", err)
	}
	if out.Query != "Target" || out.Truncated || out.TokenCount <= 0 || out.TokenCount > 1000 {
		t.Fatalf("unexpected search response: %#v", out)
	}
	foundSymbol := false
	foundFile := false
	for _, item := range out.Items {
		if item.Kind == model.SearchMatchSymbol && item.Symbol == "Target" && item.TagKind == model.KindDef && item.File == "target.go" {
			foundSymbol = true
		}
		if item.Kind == model.SearchMatchFile && item.File == "target.go" {
			foundFile = true
		}
	}
	if !foundSymbol || !foundFile {
		t.Fatalf("search_symbols missing symbol/file items: %#v", out.Items)
	}

	// Repeated identical search reuses the pooled index.
	second := decodeToolResult[model.SearchSymbolsResponse](t, callTool(t, ctx, session, "search_symbols", args))
	if !reflect.DeepEqual(second, out) {
		t.Fatalf("second search_symbols mismatch\n first: %#v\nsecond: %#v", out, second)
	}
	pool.mu.Lock()
	pooled := len(pool.indexes)
	pool.mu.Unlock()
	if pooled != 1 {
		t.Fatalf("pool entries after repeated search = %d, want 1", pooled)
	}

	refsRes := callTool(t, ctx, session, "search_symbols", map[string]any{
		"root":               root,
		"query":              "Target",
		"token_budget":       1000,
		"include_references": true,
	})
	if refsRes.IsError {
		t.Fatalf("search_symbols with refs returned tool error: %s", textContent(t, refsRes))
	}
	var refs model.SearchSymbolsResponse
	if err := json.Unmarshal([]byte(textContent(t, refsRes)), &refs); err != nil {
		t.Fatalf("decode search_symbols refs output: %v", err)
	}
	foundRef := false
	for _, item := range refs.Items {
		if item.Kind == model.SearchMatchSymbol && item.TagKind == model.KindRef && item.File == "caller.go" && item.Symbol == "Target" {
			foundRef = true
		}
	}
	if !foundRef {
		t.Fatalf("search_symbols missing caller.go Target ref: %#v", refs.Items)
	}

	budgetRes := callTool(t, ctx, session, "search_symbols", map[string]any{
		"root":         root,
		"query":        "Target",
		"token_budget": 1,
	})
	if budgetRes.IsError {
		t.Fatalf("tight search_symbols returned tool error: %s", textContent(t, budgetRes))
	}
	var tight model.SearchSymbolsResponse
	if err := json.Unmarshal([]byte(textContent(t, budgetRes)), &tight); err != nil {
		t.Fatalf("decode tight search_symbols output: %v", err)
	}
	if !tight.Truncated || tight.TokenCount > 1 {
		t.Fatalf("tight search response = %#v, want truncated within budget 1", tight)
	}

	vectorRoot := t.TempDir()
	if err := os.MkdirAll(filepath.Join(vectorRoot, "inventory"), 0o755); err != nil {
		t.Fatalf("mkdir vector fixture: %v", err)
	}
	if err := os.WriteFile(filepath.Join(vectorRoot, "inventory", "tenant_cache.go"), []byte("package inventory\n\ntype TenantCache struct{}\n"), 0o644); err != nil {
		t.Fatalf("write vector fixture: %v", err)
	}
	vectorRes := callTool(t, ctx, session, "search_symbols", map[string]any{
		"root":         vectorRoot,
		"query":        "tenant cache",
		"token_budget": 1000,
		"mode":         "vector",
	})
	if vectorRes.IsError {
		t.Fatalf("vector search_symbols returned tool error: %s", textContent(t, vectorRes))
	}
	var vectorOut model.SearchSymbolsResponse
	if err := json.Unmarshal([]byte(textContent(t, vectorRes)), &vectorOut); err != nil {
		t.Fatalf("decode vector search_symbols output: %v", err)
	}
	if vectorOut.Mode != model.SearchModeVector || len(vectorOut.Items) == 0 {
		t.Fatalf("unexpected vector search response: %#v", vectorOut)
	}
	foundTenant := false
	for _, item := range vectorOut.Items {
		if strings.Contains(item.File, "tenant_cache.go") || item.Symbol == "TenantCache" {
			foundTenant = true
		}
	}
	if !foundTenant {
		t.Fatalf("vector search missing tenant cache: %#v", vectorOut.Items)
	}
}

func TestFileOutlineTool(t *testing.T) {
	t.Parallel()

	session := newTestSession(t)
	ctx := testContext(t)
	root := writeFixture(t)

	res := callTool(t, ctx, session, "file_outline", map[string]any{
		"root":         root,
		"file":         "target.go",
		"token_budget": 1000,
	})
	if res.IsError {
		t.Fatalf("file_outline returned tool error: %s", textContent(t, res))
	}
	var out model.FileOutlineResponse
	if err := json.Unmarshal([]byte(textContent(t, res)), &out); err != nil {
		t.Fatalf("decode file_outline output: %v", err)
	}
	if out.File != "target.go" || out.Truncated || out.TokenCount <= 0 || out.TokenCount > 1000 {
		t.Fatalf("unexpected file_outline response: %#v", out)
	}
	if len(out.Items) != 1 || out.Items[0].Symbol != "Target" || out.Items[0].Line != 3 || out.Items[0].EndLine != 5 {
		t.Fatalf("unexpected file_outline items: %#v", out.Items)
	}

	tightRes := callTool(t, ctx, session, "file_outline", map[string]any{
		"root":         root,
		"file":         "target.go",
		"token_budget": 1,
	})
	if tightRes.IsError {
		t.Fatalf("tight file_outline returned tool error: %s", textContent(t, tightRes))
	}
	var tight model.FileOutlineResponse
	if err := json.Unmarshal([]byte(textContent(t, tightRes)), &tight); err != nil {
		t.Fatalf("decode tight file_outline output: %v", err)
	}
	if !tight.Truncated || tight.TokenCount > 1 {
		t.Fatalf("tight file_outline response = %#v, want truncated within budget 1", tight)
	}
}

func TestSearchAndOutlineToolErrors(t *testing.T) {
	t.Parallel()

	session := newTestSession(t)
	ctx := testContext(t)
	root := writeFixture(t)

	tests := []struct {
		name    string
		tool    string
		args    map[string]any
		wantSub string
	}{
		{
			name:    "search blank query",
			tool:    "search_symbols",
			args:    map[string]any{"root": root, "query": " ", "token_budget": 100},
			wantSub: "required",
		},
		{
			name:    "search non-positive budget",
			tool:    "search_symbols",
			args:    map[string]any{"root": root, "query": "Target", "token_budget": 0},
			wantSub: "positive",
		},
		{
			name:    "search invalid mode",
			tool:    "search_symbols",
			args:    map[string]any{"root": root, "query": "Target", "token_budget": 100, "mode": "bogus"},
			wantSub: "mode",
		},
		{
			name:    "outline empty file",
			tool:    "file_outline",
			args:    map[string]any{"root": root, "file": " ", "token_budget": 100},
			wantSub: "required",
		},
		{
			name:    "outline non-positive budget",
			tool:    "file_outline",
			args:    map[string]any{"root": root, "file": "target.go", "token_budget": 0},
			wantSub: "positive",
		},
	}
	for _, tc := range tests {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			res := callTool(t, ctx, session, tc.tool, tc.args)
			if !res.IsError {
				t.Fatalf("%s expected tool error, got %s", tc.tool, textContent(t, res))
			}
			if !strings.Contains(strings.ToLower(textContent(t, res)), tc.wantSub) {
				t.Fatalf("%s error text missing %q: %s", tc.tool, tc.wantSub, textContent(t, res))
			}
		})
	}
}

func TestNeighborhoodTool(t *testing.T) {
	t.Parallel()

	session := newTestSession(t)
	ctx := testContext(t)
	root := writeFixture(t)

	res := callTool(t, ctx, session, "neighborhood", map[string]any{
		"root":         root,
		"target":       "Target",
		"hops":         1,
		"token_budget": 8192,
	})
	if res.IsError {
		t.Fatalf("neighborhood returned tool error: %s", textContent(t, res))
	}

	var out model.NeighborhoodResponse
	if err := json.Unmarshal([]byte(textContent(t, res)), &out); err != nil {
		t.Fatalf("decode neighborhood output: %v", err)
	}
	if !reflect.DeepEqual(out.TargetFiles, []string{"target.go"}) {
		t.Fatalf("TargetFiles = %v, want [target.go]", out.TargetFiles)
	}
	if out.Truncated {
		t.Fatalf("Truncated = true, want false")
	}
	if out.TokenCount <= 0 || out.TokenCount > 8192 {
		t.Fatalf("TokenCount = %d, want in (0, 8192]", out.TokenCount)
	}

	foundCaller := false
	for _, item := range out.Items {
		if item.Direction == model.NeighborCaller && item.File == "caller.go" && item.Symbol == "Target" {
			foundCaller = true
		}
	}
	if !foundCaller {
		t.Fatalf("neighborhood items missing caller.go Target: %+v", out.Items)
	}
}

func TestNeighborhoodToolIgnoreDirs(t *testing.T) {
	t.Parallel()

	session := newTestSession(t)
	ctx := testContext(t)
	root := writeFixture(t)
	if err := os.MkdirAll(filepath.Join(root, "vendor"), 0o755); err != nil {
		t.Fatalf("mkdir vendor: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, "vendor", "caller.go"), []byte("package vendor\n\nfunc VendorCaller() {\n\tTarget()\n}\n"), 0o644); err != nil {
		t.Fatalf("write vendor caller: %v", err)
	}

	res := callTool(t, ctx, session, "neighborhood", map[string]any{
		"root":         root,
		"target":       "Target",
		"hops":         1,
		"token_budget": 8192,
		"ignore_dirs":  []string{"vendor"},
	})
	if res.IsError {
		t.Fatalf("neighborhood returned tool error: %s", textContent(t, res))
	}
	var out model.NeighborhoodResponse
	if err := json.Unmarshal([]byte(textContent(t, res)), &out); err != nil {
		t.Fatalf("decode neighborhood output: %v", err)
	}
	for _, item := range out.Items {
		if strings.HasPrefix(item.File, "vendor/") {
			t.Fatalf("ignored vendor file appeared in neighborhood: %+v", out.Items)
		}
	}
}

func TestNeighborhoodChangedAndChatHintsTool(t *testing.T) {
	t.Parallel()

	session := newTestSession(t)
	ctx := testContext(t)
	root := t.TempDir()
	for name, content := range map[string]string{
		"target.go":   "package main\nfunc Target() {}\n",
		"a_caller.go": "package main\nfunc CallerA() { Target() }\n",
		"b_caller.go": "package main\nfunc CallerB() { Target() }\n",
	} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(content), 0o644); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}
	changedArgs := map[string]any{
		"root":          root,
		"target":        "Target",
		"hops":          1,
		"token_budget":  10000,
		"changed_files": []string{"b_caller.go"},
	}
	changed := decodeToolResult[model.NeighborhoodResponse](t, callTool(t, ctx, session, "neighborhood", changedArgs))
	if !reflect.DeepEqual(changed.ChangedFiles, []string{"b_caller.go"}) {
		t.Fatalf("ChangedFiles = %v, want [b_caller.go]", changed.ChangedFiles)
	}
	if len(changed.Items) != 2 || changed.Items[0].File != "b_caller.go" || changed.Items[0].Weight <= changed.Items[1].Weight {
		t.Fatalf("changed caller should be boosted first: %#v", changed.Items)
	}

	chat := decodeToolResult[model.NeighborhoodResponse](t, callTool(t, ctx, session, "neighborhood", map[string]any{
		"root":         root,
		"target":       "Target",
		"hops":         1,
		"token_budget": 10000,
		"chat_files":   []string{"a_caller.go"},
	}))
	if len(chat.Items) != 2 || chat.Items[0].File != "a_caller.go" || chat.Items[0].Weight <= chat.Items[1].Weight {
		t.Fatalf("chat caller should be boosted first: %#v", chat.Items)
	}

	gitError := callTool(t, ctx, session, "neighborhood", map[string]any{
		"root":         root,
		"target":       "Target",
		"hops":         1,
		"token_budget": 10000,
		"git_changed":  true,
	})
	if !gitError.IsError {
		t.Fatalf("expected git_changed outside repository to return tool error: %s", textContent(t, gitError))
	}
}

func TestSymbolBodyTool(t *testing.T) {
	t.Parallel()

	session := newTestSession(t)
	ctx := testContext(t)
	root := writeFixture(t)

	res := callTool(t, ctx, session, "symbol_body", map[string]any{
		"root":      root,
		"file":      "target.go",
		"symbol":    "Target",
		"max_lines": 2,
	})
	if res.IsError {
		t.Fatalf("symbol_body returned tool error: %s", textContent(t, res))
	}

	var out model.SymbolBodyResponse
	if err := json.Unmarshal([]byte(textContent(t, res)), &out); err != nil {
		t.Fatalf("decode symbol_body output: %v", err)
	}
	if out.StartLine != 3 || out.EndLine != 4 {
		t.Fatalf("range = %d-%d, want 3-4", out.StartLine, out.EndLine)
	}
	if len(out.Lines) != 2 || !out.Truncated {
		t.Fatalf("Lines=%d Truncated=%v, want 2 lines and truncated", len(out.Lines), out.Truncated)
	}
	if out.TokenCount <= 0 {
		t.Fatalf("TokenCount = %d, want > 0", out.TokenCount)
	}
}

func TestToolErrorsAreReportedAsToolResults(t *testing.T) {
	t.Parallel()

	session := newTestSession(t)
	ctx := testContext(t)
	root := writeFixture(t)

	tests := []struct {
		name     string
		tool     string
		args     map[string]any
		contains string
	}{
		{
			name: "invalid hops",
			tool: "neighborhood",
			args: map[string]any{
				"root":         root,
				"target":       "Target",
				"hops":         3,
				"token_budget": 8192,
			},
			contains: "out of range",
		},
		{
			name: "missing symbol",
			tool: "symbol_body",
			args: map[string]any{
				"root":   root,
				"file":   "target.go",
				"symbol": "Missing",
			},
			contains: "not found",
		},
	}

	for _, tc := range tests {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			res := callTool(t, ctx, session, tc.tool, tc.args)
			if !res.IsError {
				t.Fatalf("%s result IsError = false, want true", tc.tool)
			}
			if text := textContent(t, res); !strings.Contains(text, tc.contains) {
				t.Fatalf("%s error text = %q, want substring %q", tc.tool, text, tc.contains)
			}
		})
	}
}

func TestToolResultsReflectFileChanges(t *testing.T) {
	t.Parallel()

	session := newTestSession(t)
	ctx := testContext(t)
	root := writeFixture(t)

	t.Run("neighborhood refreshes changed file", func(t *testing.T) {
		res := callTool(t, ctx, session, "neighborhood", map[string]any{
			"root":         root,
			"target":       "Target",
			"hops":         1,
			"token_budget": 8192,
		})
		if res.IsError {
			t.Fatalf("initial neighborhood returned tool error: %s", textContent(t, res))
		}
		var before model.NeighborhoodResponse
		if err := json.Unmarshal([]byte(textContent(t, res)), &before); err != nil {
			t.Fatalf("decode initial neighborhood output: %v", err)
		}
		beforeWeight := 0.0
		for _, item := range before.Items {
			if item.Direction == model.NeighborCaller && item.File == "caller.go" && item.Symbol == "Target" {
				beforeWeight = item.Weight
			}
		}
		if beforeWeight != 2 {
			t.Fatalf("initial caller.go Target weight = %v, want 2", beforeWeight)
		}

		callerPath := filepath.Join(root, "caller.go")
		if err := os.WriteFile(callerPath, []byte("package main\n\nfunc Caller() {\n\tTarget()\n\tTarget()\n\tTarget()\n}\n"), 0o644); err != nil {
			t.Fatalf("rewrite caller.go: %v", err)
		}

		res = callTool(t, ctx, session, "neighborhood", map[string]any{
			"root":         root,
			"target":       "Target",
			"hops":         1,
			"token_budget": 8192,
		})
		if res.IsError {
			t.Fatalf("updated neighborhood returned tool error: %s", textContent(t, res))
		}
		var after model.NeighborhoodResponse
		if err := json.Unmarshal([]byte(textContent(t, res)), &after); err != nil {
			t.Fatalf("decode updated neighborhood output: %v", err)
		}
		afterWeight := 0.0
		for _, item := range after.Items {
			if item.Direction == model.NeighborCaller && item.File == "caller.go" && item.Symbol == "Target" {
				afterWeight = item.Weight
			}
		}
		if afterWeight != 3 {
			t.Fatalf("updated caller.go Target weight = %v, want 3", afterWeight)
		}
	})

	t.Run("symbol body refreshes changed file", func(t *testing.T) {
		res := callTool(t, ctx, session, "symbol_body", map[string]any{
			"root":   root,
			"file":   "target.go",
			"symbol": "Target",
		})
		if res.IsError {
			t.Fatalf("initial symbol_body returned tool error: %s", textContent(t, res))
		}
		var before model.SymbolBodyResponse
		if err := json.Unmarshal([]byte(textContent(t, res)), &before); err != nil {
			t.Fatalf("decode initial symbol_body output: %v", err)
		}
		if before.EndLine != 5 {
			t.Fatalf("initial EndLine = %d, want 5", before.EndLine)
		}

		writeFile := "package main\n\nfunc Target() {\n\tHelper()\n\tHelper()\n}\n"
		if err := os.WriteFile(filepath.Join(root, "target.go"), []byte(writeFile), 0o644); err != nil {
			t.Fatalf("rewrite target.go: %v", err)
		}

		res = callTool(t, ctx, session, "symbol_body", map[string]any{
			"root":   root,
			"file":   "target.go",
			"symbol": "Target",
		})
		if res.IsError {
			t.Fatalf("updated symbol_body returned tool error: %s", textContent(t, res))
		}
		var after model.SymbolBodyResponse
		if err := json.Unmarshal([]byte(textContent(t, res)), &after); err != nil {
			t.Fatalf("decode updated symbol_body output: %v", err)
		}
		if after.EndLine != 6 || len(after.Lines) != 4 {
			t.Fatalf("updated symbol_body EndLine=%d Lines=%d, want 6 and 4", after.EndLine, len(after.Lines))
		}
	})
}

func TestConcurrentToolCallsShareIndex(t *testing.T) {
	t.Parallel()

	root := writeFixture(t)
	neighborhoodArgs := map[string]any{
		"root":         root,
		"target":       "Target",
		"hops":         1,
		"token_budget": 8192,
	}
	symbolArgs := map[string]any{
		"root":   root,
		"file":   "target.go",
		"symbol": "Target",
	}

	t.Run("warm shared index", func(t *testing.T) {
		session := newTestSession(t)
		ctx := testContext(t)

		baseNeighborhood := decodeToolResult[model.NeighborhoodResponse](t, callTool(t, ctx, session, "neighborhood", neighborhoodArgs))
		baseSymbol := decodeToolResult[model.SymbolBodyResponse](t, callTool(t, ctx, session, "symbol_body", symbolArgs))

		runConcurrentToolCalls(t, ctx, session, 8, 12, func(worker, iteration int) error {
			if (worker+iteration)%2 == 0 {
				got, err := callToolResult[model.NeighborhoodResponse](ctx, session, "neighborhood", neighborhoodArgs)
				if err != nil {
					return err
				}
				if !reflect.DeepEqual(got, baseNeighborhood) {
					return fmt.Errorf("neighborhood mismatch: got %#v want %#v", got, baseNeighborhood)
				}
				return nil
			}
			got, err := callToolResult[model.SymbolBodyResponse](ctx, session, "symbol_body", symbolArgs)
			if err != nil {
				return err
			}
			if !reflect.DeepEqual(got, baseSymbol) {
				return fmt.Errorf("symbol_body mismatch: got %#v want %#v", got, baseSymbol)
			}
			return nil
		})
	})

	t.Run("cold concurrent calls", func(t *testing.T) {
		session := newTestSession(t)
		ctx := testContext(t)

		wantNeighborhood, err := repomap.NeighborhoodWithRequest(ctx, model.NeighborhoodRequest{
			Root:        root,
			Target:      "Target",
			Hops:        1,
			TokenBudget: 8192,
		})
		if err != nil {
			t.Fatalf("stateless NeighborhoodWithRequest returned error: %v", err)
		}
		wantNeighborhood = jsonRoundTrip(t, wantNeighborhood)
		wantSymbol, err := repomap.SymbolBodyWithRequest(ctx, model.SymbolBodyRequest{
			Root:   root,
			File:   "target.go",
			Symbol: "Target",
		})
		if err != nil {
			t.Fatalf("stateless SymbolBodyWithRequest returned error: %v", err)
		}
		wantSymbol = jsonRoundTrip(t, wantSymbol)

		runConcurrentToolCalls(t, ctx, session, 8, 12, func(worker, iteration int) error {
			if (worker+iteration)%2 == 0 {
				got, err := callToolResult[model.NeighborhoodResponse](ctx, session, "neighborhood", neighborhoodArgs)
				if err != nil {
					return err
				}
				if !reflect.DeepEqual(got, wantNeighborhood) {
					return fmt.Errorf("neighborhood mismatch: got %#v want %#v", got, wantNeighborhood)
				}
				return nil
			}
			got, err := callToolResult[model.SymbolBodyResponse](ctx, session, "symbol_body", symbolArgs)
			if err != nil {
				return err
			}
			if !reflect.DeepEqual(got, wantSymbol) {
				return fmt.Errorf("symbol_body mismatch: got %#v want %#v", got, wantSymbol)
			}
			return nil
		})
	})
}

func jsonRoundTrip[T any](t *testing.T, value T) T {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("marshal %T: %v", value, err)
	}
	var out T
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("unmarshal %T: %v", value, err)
	}
	return out
}

func decodeToolResult[T any](t *testing.T, res *mcp.CallToolResult) T {
	t.Helper()
	if res.IsError {
		t.Fatalf("tool returned error: %s", textContent(t, res))
	}
	var out T
	if err := json.Unmarshal([]byte(textContent(t, res)), &out); err != nil {
		t.Fatalf("decode tool result: %v", err)
	}
	return out
}

func callToolResult[T any](ctx context.Context, session *mcp.ClientSession, name string, args map[string]any) (T, error) {
	var out T
	res, err := session.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		return out, fmt.Errorf("CallTool(%q) protocol error: %w", name, err)
	}
	if res == nil {
		return out, fmt.Errorf("CallTool(%q) returned nil result", name)
	}
	if res.IsError {
		parts := make([]string, 0, len(res.Content))
		for _, content := range res.Content {
			if text, ok := content.(*mcp.TextContent); ok {
				parts = append(parts, text.Text)
			}
		}
		return out, fmt.Errorf("CallTool(%q) tool error: %s", name, strings.Join(parts, "\n"))
	}
	if res.StructuredContent != nil {
		raw, err := json.Marshal(res.StructuredContent)
		if err != nil {
			return out, fmt.Errorf("marshal %s structured content: %w", name, err)
		}
		if err := json.Unmarshal(raw, &out); err != nil {
			return out, fmt.Errorf("decode %s result: %w", name, err)
		}
		return out, nil
	}
	if len(res.Content) == 0 {
		return out, fmt.Errorf("CallTool(%q) result has no content", name)
	}
	text, ok := res.Content[0].(*mcp.TextContent)
	if !ok {
		return out, fmt.Errorf("CallTool(%q) content type = %T, want *mcp.TextContent", name, res.Content[0])
	}
	if err := json.Unmarshal([]byte(text.Text), &out); err != nil {
		return out, fmt.Errorf("decode %s result: %w", name, err)
	}
	return out, nil
}

func runConcurrentToolCalls(t *testing.T, ctx context.Context, session *mcp.ClientSession, workers, iterations int, fn func(worker, iteration int) error) {
	t.Helper()
	errs := make(chan error, workers)
	var wg sync.WaitGroup
	for worker := 0; worker < workers; worker++ {
		worker := worker
		wg.Add(1)
		go func() {
			defer wg.Done()
			for iteration := 0; iteration < iterations; iteration++ {
				if err := fn(worker, iteration); err != nil {
					errs <- fmt.Errorf("worker %d iteration %d: %w", worker, iteration, err)
					return
				}
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
}

func TestNeighborhoodToolRefreshTTLAndForceRefresh(t *testing.T) {
	t.Parallel()

	session := newTestSession(t)
	ctx := testContext(t)
	root := writeFixture(t)
	args := map[string]any{
		"root":           root,
		"target":         "Target",
		"hops":           1,
		"token_budget":   8192,
		"refresh_ttl_ms": 60000,
	}

	first := decodeToolResult[model.NeighborhoodResponse](t, callTool(t, ctx, session, "neighborhood", args))
	if len(first.Items) == 0 {
		t.Fatalf("expected non-empty first neighborhood: %#v", first)
	}

	if err := os.WriteFile(filepath.Join(root, "caller.go"), []byte("package main\n\nfunc Caller() {}\n"), 0o644); err != nil {
		t.Fatalf("edit caller fixture: %v", err)
	}
	withinTTL := decodeToolResult[model.NeighborhoodResponse](t, callTool(t, ctx, session, "neighborhood", args))
	if !reflect.DeepEqual(withinTTL, first) {
		t.Fatalf("within-TTL response should reuse snapshot\n got: %#v\nwant: %#v", withinTTL, first)
	}

	forceArgs := map[string]any{
		"root":           root,
		"target":         "Target",
		"hops":           1,
		"token_budget":   8192,
		"refresh_ttl_ms": 60000,
		"force_refresh":  true,
	}
	forced := decodeToolResult[model.NeighborhoodResponse](t, callTool(t, ctx, session, "neighborhood", forceArgs))
	stateless, err := repomap.NeighborhoodWithRequest(ctx, model.NeighborhoodRequest{
		Root:        root,
		Target:      "Target",
		Hops:        1,
		TokenBudget: 8192,
	})
	if err != nil {
		t.Fatalf("stateless NeighborhoodWithRequest returned error: %v", err)
	}
	stateless = jsonRoundTrip(t, stateless)
	if !reflect.DeepEqual(forced, stateless) {
		t.Fatalf("force_refresh response mismatch\n got: %#v\nwant: %#v", forced, stateless)
	}
}

func TestConcurrentMCPCallsDuringLRUEviction(t *testing.T) {
	t.Parallel()

	root := writeFixture(t)
	pool := NewPool(PoolOptions{MaxEntries: 2})
	session := newTestSessionWithPool(t, pool)
	ctx := testContext(t)
	configs := []int64{1 << 20, 1<<20 + 1, 1<<20 + 2, 1<<20 + 3}

	runConcurrentToolCalls(t, ctx, session, 8, 16, func(worker, iteration int) error {
		maxFileSize := configs[(worker+iteration)%len(configs)]
		got, err := callToolResult[model.NeighborhoodResponse](ctx, session, "neighborhood", map[string]any{
			"root":           root,
			"target":         "Target",
			"hops":           1,
			"token_budget":   8192,
			"max_file_size":  maxFileSize,
			"refresh_ttl_ms": 1000,
		})
		if err != nil {
			return err
		}
		if got.Target != "Target" || len(got.Items) == 0 {
			return fmt.Errorf("unexpected neighborhood response: %#v", got)
		}
		return nil
	})

	pool.mu.Lock()
	pooled := len(pool.indexes)
	pool.mu.Unlock()
	if pooled > pool.maxEntries {
		t.Fatalf("pool entries = %d, want <= %d", pooled, pool.maxEntries)
	}

	got := decodeToolResult[model.NeighborhoodResponse](t, callTool(t, ctx, session, "neighborhood", map[string]any{
		"root":         root,
		"target":       "Target",
		"hops":         1,
		"token_budget": 8192,
	}))
	if len(got.Items) == 0 {
		t.Fatalf("post-eviction query returned no items: %#v", got)
	}
}

func TestIndexPoolReusesIndexesByRootAndSize(t *testing.T) {
	t.Parallel()

	pool := NewPool(PoolOptions{})
	defer pool.Close()
	root := writeFixture(t)

	first, releaseFirst, err := pool.get(root, 0, nil, "")
	if err != nil {
		t.Fatalf("pool.get first returned error: %v", err)
	}
	releaseFirst()
	second, releaseSecond, err := pool.get(root, 0, nil, "")
	if err != nil {
		t.Fatalf("pool.get second returned error: %v", err)
	}
	releaseSecond()
	if first != second {
		t.Fatalf("pool.get returned a different index for the same root and max file size")
	}

	other, releaseOther, err := pool.get(root, 1024, nil, "")
	if err != nil {
		t.Fatalf("pool.get different size returned error: %v", err)
	}
	releaseOther()
	if other == first {
		t.Fatalf("pool.get reused an index across different max file sizes")
	}

	ignored, releaseIgnored, err := pool.get(root, 0, []string{"vendor", "_ai"}, "")
	if err != nil {
		t.Fatalf("pool.get ignored returned error: %v", err)
	}
	releaseIgnored()
	if ignored == first {
		t.Fatalf("pool.get reused an index across different ignore dirs")
	}
	ignoredAgain, releaseIgnoredAgain, err := pool.get(root, 0, []string{"_ai", "vendor", "vendor"}, "")
	if err != nil {
		t.Fatalf("pool.get reordered ignores returned error: %v", err)
	}
	releaseIgnoredAgain()
	if ignoredAgain != ignored {
		t.Fatalf("pool.get did not normalize ignore dirs for the pool key")
	}

	cacheDir := t.TempDir()
	cached, releaseCached, err := pool.get(root, 0, nil, cacheDir)
	if err != nil {
		t.Fatalf("pool.get cached returned error: %v", err)
	}
	releaseCached()
	if cached == first {
		t.Fatalf("pool.get reused an index across different cache dirs")
	}

	withTTL, releaseTTL, err := pool.getWithTTL(root, 0, nil, "", time.Second)
	if err != nil {
		t.Fatalf("pool.getWithTTL returned error: %v", err)
	}
	releaseTTL()
	if withTTL == first {
		t.Fatalf("pool.getWithTTL reused an index across different refresh TTLs")
	}
	withTTLAgain, releaseTTLAgain, err := pool.getWithTTL(root, 0, nil, "", time.Second)
	if err != nil {
		t.Fatalf("pool.getWithTTL second returned error: %v", err)
	}
	releaseTTLAgain()
	if withTTLAgain != withTTL {
		t.Fatalf("pool.getWithTTL did not reuse index for same refresh TTL")
	}
}

func TestIndexPoolEvictsLeastRecentlyUsed(t *testing.T) {
	t.Parallel()

	pool := NewPool(PoolOptions{MaxEntries: 2})
	defer pool.Close()
	root := writeFixture(t)

	a, releaseA, err := pool.get(root, 0, nil, "")
	if err != nil {
		t.Fatalf("get a: %v", err)
	}
	releaseA()
	b, releaseB, err := pool.get(root, 1024, nil, "")
	if err != nil {
		t.Fatalf("get b: %v", err)
	}
	releaseB()
	aAgain, releaseAAgain, err := pool.get(root, 0, nil, "")
	if err != nil {
		t.Fatalf("get a again: %v", err)
	}
	releaseAAgain()
	if aAgain != a {
		t.Fatalf("expected cached a index")
	}
	c, releaseC, err := pool.get(root, 2048, nil, "")
	if err != nil {
		t.Fatalf("get c: %v", err)
	}
	releaseC()

	pool.mu.Lock()
	_, aPresent := pool.indexes[indexKey{root: root}]
	_, bPresent := pool.indexes[indexKey{root: root, maxFileSize: 1024}]
	pool.mu.Unlock()
	if !aPresent || bPresent {
		t.Fatalf("pool state after eviction: aPresent=%v bPresent=%v, want true/false", aPresent, bPresent)
	}

	aStill, releaseAStill, err := pool.get(root, 0, nil, "")
	if err != nil {
		t.Fatalf("get a still: %v", err)
	}
	releaseAStill()
	if aStill != a {
		t.Fatalf("expected recently-used a to remain pooled")
	}
	cStill, releaseCStill, err := pool.get(root, 2048, nil, "")
	if err != nil {
		t.Fatalf("get c still: %v", err)
	}
	releaseCStill()
	if cStill != c {
		t.Fatalf("expected c to remain pooled")
	}

	bAgain, releaseBAgain, err := pool.get(root, 1024, nil, "")
	if err != nil {
		t.Fatalf("get b again: %v", err)
	}
	releaseBAgain()
	if bAgain == b {
		t.Fatalf("expected b to have been evicted")
	}
}

func TestDefaultRootAndTokenBudgets(t *testing.T) {
	t.Parallel()

	root := writeFixture(t)
	pool := NewPool(PoolOptions{MaxEntries: 4, DefaultRoot: root})
	session := newTestSessionWithPool(t, pool)
	ctx := testContext(t)

	t.Run("generate_repo_map", func(t *testing.T) {
		res := callTool(t, ctx, session, "generate_repo_map", map[string]any{})
		if res.IsError {
			t.Fatalf("generate_repo_map without root error: %s", textContent(t, res))
		}
		var out generateRepoMapResult
		if err := json.Unmarshal([]byte(textContent(t, res)), &out); err != nil {
			t.Fatalf("decode map: %v", err)
		}
		if out.TokenLimit != DefaultMaxContextWindow {
			t.Fatalf("TokenLimit = %d, want %d", out.TokenLimit, DefaultMaxContextWindow)
		}
		if !strings.Contains(out.RenderedMap, "Target") {
			t.Fatalf("map missing Target: %q", out.RenderedMap)
		}
	})

	t.Run("search_symbols", func(t *testing.T) {
		res := callTool(t, ctx, session, "search_symbols", map[string]any{"query": "Target"})
		if res.IsError {
			t.Fatalf("search_symbols without root/budget error: %s", textContent(t, res))
		}
		var out model.SearchSymbolsResponse
		if err := json.Unmarshal([]byte(textContent(t, res)), &out); err != nil {
			t.Fatalf("decode search: %v", err)
		}
		if out.TokenCount > DefaultSearchTokenBudget || len(out.Items) == 0 || out.Items[0].Symbol != "Target" {
			t.Fatalf("unexpected default search result: %+v", out)
		}
	})

	t.Run("file_outline", func(t *testing.T) {
		res := callTool(t, ctx, session, "file_outline", map[string]any{"file": "target.go"})
		if res.IsError {
			t.Fatalf("file_outline without root/budget error: %s", textContent(t, res))
		}
		var out model.FileOutlineResponse
		if err := json.Unmarshal([]byte(textContent(t, res)), &out); err != nil {
			t.Fatalf("decode outline: %v", err)
		}
		if out.TokenCount > DefaultOutlineTokenBudget || len(out.Items) == 0 {
			t.Fatalf("unexpected default outline: %+v", out)
		}
	})

	t.Run("neighborhood", func(t *testing.T) {
		res := callTool(t, ctx, session, "neighborhood", map[string]any{"target": "Target"})
		if res.IsError {
			t.Fatalf("neighborhood without root/hops/budget error: %s", textContent(t, res))
		}
		var out model.NeighborhoodResponse
		if err := json.Unmarshal([]byte(textContent(t, res)), &out); err != nil {
			t.Fatalf("decode neighborhood: %v", err)
		}
		if out.TokenCount > DefaultNeighborhoodTokenBudget || len(out.Items) == 0 {
			t.Fatalf("unexpected default neighborhood: %+v", out)
		}
		for _, item := range out.Items {
			if item.Hops != DefaultNeighborhoodHops {
				t.Fatalf("default neighborhood hop = %d, want %d", item.Hops, DefaultNeighborhoodHops)
			}
		}
	})

	t.Run("build_context", func(t *testing.T) {
		res := callTool(t, ctx, session, "build_context", map[string]any{"query": "Target"})
		if res.IsError {
			t.Fatalf("build_context without root/budget error: %s", textContent(t, res))
		}
		var out model.BuildContextResponse
		if err := json.Unmarshal([]byte(textContent(t, res)), &out); err != nil {
			t.Fatalf("decode context: %v", err)
		}
		if out.TokenCount > DefaultContextTokenBudget || len(out.Items) == 0 {
			t.Fatalf("unexpected default context: %+v", out)
		}
	})

	t.Run("impact_analysis", func(t *testing.T) {
		res := callTool(t, ctx, session, "impact_analysis", map[string]any{"target": "Target"})
		if res.IsError {
			t.Fatalf("impact_analysis without root/budget error: %s", textContent(t, res))
		}
		var out model.ImpactAnalysisResponse
		if err := json.Unmarshal([]byte(textContent(t, res)), &out); err != nil {
			t.Fatalf("decode impact: %v", err)
		}
		if out.TokenCount > DefaultImpactTokenBudget || len(out.Items) == 0 {
			t.Fatalf("unexpected default impact: %+v", out)
		}
	})
}

func TestMissingRootWithoutDefaultIsError(t *testing.T) {
	t.Parallel()

	pool := NewPool(PoolOptions{MaxEntries: 1})
	if _, err := pool.resolveRoot(""); err == nil || !strings.Contains(err.Error(), "root is required") {
		t.Fatalf("resolveRoot(\"\") error = %v, want root is required", err)
	}
}

func TestToolsListAnnotations(t *testing.T) {
	t.Parallel()
	session := newTestSession(t)
	ctx := testContext(t)
	res, err := session.ListTools(ctx, nil)
	if err != nil {
		t.Fatalf("ListTools returned error: %v", err)
	}
	for _, tool := range res.Tools {
		if tool.Annotations == nil {
			t.Errorf("tool %q has nil annotations", tool.Name)
			continue
		}
		if !tool.Annotations.ReadOnlyHint {
			t.Errorf("tool %q ReadOnlyHint = false, want true", tool.Name)
		}
		if !tool.Annotations.IdempotentHint {
			t.Errorf("tool %q IdempotentHint = false, want true", tool.Name)
		}
		if tool.Annotations.OpenWorldHint == nil || *tool.Annotations.OpenWorldHint {
			t.Errorf("tool %q OpenWorldHint = %v, want false", tool.Name, tool.Annotations.OpenWorldHint)
		}
		if strings.TrimSpace(tool.Annotations.Title) == "" {
			t.Errorf("tool %q has empty annotation title", tool.Name)
		}
	}
}

func TestProgressNotifications(t *testing.T) {
	t.Parallel()

	root := writeFixture(t)
	ctx, cancel := context.WithCancel(context.Background())
	serverTransport, clientTransport := mcp.NewInMemoryTransports()
	pool := NewPool(PoolOptions{MaxEntries: 2})
	serverDone := make(chan error, 1)
	go func() { serverDone <- Run(ctx, serverTransport, pool) }()

	progressCh := make(chan *mcp.ProgressNotificationClientRequest, 8)
	client := mcp.NewClient(&mcp.Implementation{Name: "progress-test", Version: "0.1.0"}, &mcp.ClientOptions{
		ProgressNotificationHandler: func(_ context.Context, req *mcp.ProgressNotificationClientRequest) {
			select {
			case progressCh <- req:
			default:
			}
		},
	})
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
			if err != nil && !errors.Is(err, context.Canceled) && !errors.Is(err, io.ErrClosedPipe) {
				t.Errorf("server run returned error: %v", err)
			}
		case <-time.After(5 * time.Second):
			t.Errorf("timed out waiting for server stop")
		}
	})

	callCtx, callCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer callCancel()
	params := &mcp.CallToolParams{
		Name:      "search_symbols",
		Arguments: map[string]any{"root": root, "query": "Target"},
		Meta:      mcp.Meta{"progressToken": "search-progress"},
	}
	res, err := session.CallTool(callCtx, params)
	if err != nil {
		t.Fatalf("CallTool returned protocol error: %v", err)
	}
	if res.IsError {
		t.Fatalf("search_symbols returned tool error: %s", textContent(t, res))
	}
	deadline := time.After(2 * time.Second)
	var progresses []float64
	var final float64
	for {
		select {
		case notification := <-progressCh:
			if notification.Params == nil || notification.Params.ProgressToken != "search-progress" {
				t.Fatalf("unexpected progress notification: %+v", notification.Params)
			}
			progresses = append(progresses, notification.Params.Progress)
			final = notification.Params.Total
			if notification.Params.Progress == notification.Params.Total && notification.Params.Total > 0 {
				goto done
			}
		case <-deadline:
			t.Fatalf("timed out waiting for final progress notification; got %v of total %v", progresses, final)
		}
	}
done:
	if len(progresses) < 2 {
		t.Fatalf("progress count = %d, want at least 2; %v", len(progresses), progresses)
	}
	for i := 1; i < len(progresses); i++ {
		if progresses[i] < progresses[i-1] {
			t.Fatalf("progress not monotonic: %v", progresses)
		}
	}
}

func TestCanceledToolCallDoesNotBreakSession(t *testing.T) {
	t.Parallel()

	root := writeFixture(t)
	session := newTestSession(t)

	canceledCtx, cancel := context.WithCancel(testContext(t))
	cancel()
	if _, err := session.CallTool(canceledCtx, &mcp.CallToolParams{
		Name:      "search_symbols",
		Arguments: map[string]any{"root": root, "query": "Target"},
	}); err == nil {
		t.Fatal("CallTool with canceled context returned nil error")
	}

	// The session remains usable after a canceled request.
	res := callTool(t, testContext(t), session, "search_symbols", map[string]any{"root": root, "query": "Target"})
	if res.IsError {
		t.Fatalf("search after cancel returned tool error: %s", textContent(t, res))
	}
}

func TestCanceledContextRejectedBeforeIndexOpen(t *testing.T) {
	t.Parallel()

	root := writeFixture(t)
	pool := NewPool(PoolOptions{MaxEntries: 2, MaxConcurrentCalls: 1})
	defer pool.Close()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, _, err := pool.openIndex(ctx, root, 0, nil, "", 0); !errors.Is(err, context.Canceled) {
		t.Fatalf("openIndex canceled error = %v, want context.Canceled", err)
	}
	// Permit must be released after the canceled call.
	releaseCtx := testContext(t)
	_, _, release, err := pool.openIndex(releaseCtx, root, 0, nil, "", 0)
	if err != nil {
		t.Fatalf("openIndex after cancel returned error: %v", err)
	}
	release()
}

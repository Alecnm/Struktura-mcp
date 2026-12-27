package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/alecnm/struktura-mcp/internal/adapter"
	"github.com/alecnm/struktura-mcp/internal/rootguard"
	"github.com/alecnm/struktura/pkg/model"
)

type authTransport struct {
	token string
	base  http.RoundTripper
}

func (t authTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	clone := req.Clone(req.Context())
	clone.Header.Set("Authorization", "Bearer "+t.token)
	base := t.base
	if base == nil {
		base = http.DefaultTransport
	}
	return base.RoundTrip(clone)
}

func writeFixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	files := map[string]string{
		"target.go": "package main\n\nfunc Target() {\n\tHelper()\n}\n",
		"caller.go": "package main\n\nfunc Caller() {\n\tTarget()\n}\n",
		"helper.go": "package main\n\nfunc Helper() {}\n",
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(root, name), []byte(content), 0o644); err != nil {
			t.Fatalf("write fixture %q: %v", name, err)
		}
	}
	return root
}

func startTestHTTP(t *testing.T, token string, allowedRoots ...string) (*httptest.Server, *adapter.Pool) {
	t.Helper()
	return startTestHTTPWithOptions(t, token, 4, time.Minute, allowedRoots...)
}

func startTestHTTPWithOptions(t *testing.T, token string, maxIndexes int, sessionTimeout time.Duration, allowedRoots ...string) (*httptest.Server, *adapter.Pool) {
	t.Helper()
	allowed, err := rootguard.New(allowedRoots)
	if err != nil {
		t.Fatalf("rootguard.New: %v", err)
	}
	pool := adapter.NewPool(adapter.PoolOptions{
		MaxEntries: maxIndexes,
		RootPolicy: allowed,
	})
	server := httptest.NewServer(newHandler(pool, token, sessionTimeout))
	t.Cleanup(func() {
		server.Close()
		pool.Close()
	})
	return server, pool
}

func connectHTTPClient(t *testing.T, serverURL, token string) (*mcp.ClientSession, context.Context) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	client := mcp.NewClient(&mcp.Implementation{Name: "http-test", Version: "1.0.0"}, nil)
	session, err := client.Connect(ctx, &mcp.StreamableClientTransport{
		Endpoint:             serverURL + "/mcp",
		HTTPClient:           &http.Client{Transport: authTransport{token: token}},
		DisableStandaloneSSE: true,
	}, nil)
	if err != nil {
		cancel()
		t.Fatalf("connect HTTP MCP client: %v", err)
	}
	t.Cleanup(func() {
		_ = session.Close()
		cancel()
	})
	return session, ctx
}

func callTool(t *testing.T, ctx context.Context, session *mcp.ClientSession, name string, args map[string]any) *mcp.CallToolResult {
	t.Helper()
	res, err := session.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("CallTool(%q) protocol error: %v", name, err)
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
		t.Fatalf("content type = %T, want *mcp.TextContent", res.Content[0])
	}
	return text.Text
}

func TestHTTPMCPToolsAndMultiRoot(t *testing.T) {
	t.Parallel()

	root1 := writeFixture(t)
	root2 := t.TempDir()
	if err := os.WriteFile(filepath.Join(root2, "other.go"), []byte("package main\nfunc Other() {}\n"), 0o644); err != nil {
		t.Fatalf("write other root fixture: %v", err)
	}
	server, _ := startTestHTTP(t, "secret-token", root1, root2)
	session, ctx := connectHTTPClient(t, server.URL, "secret-token")

	listRes, err := session.ListTools(ctx, nil)
	if err != nil {
		t.Fatalf("ListTools returned error: %v", err)
	}
	names := make([]string, 0, len(listRes.Tools))
	for _, tool := range listRes.Tools {
		names = append(names, tool.Name)
	}
	sort.Strings(names)
	wantNames := []string{"build_context", "file_outline", "generate_repo_map", "impact_analysis", "neighborhood", "search_symbols", "symbol_body"}
	if !reflect.DeepEqual(names, wantNames) {
		t.Fatalf("tool names = %v, want %v", names, wantNames)
	}

	res := callTool(t, ctx, session, "generate_repo_map", map[string]any{
		"root":        root1,
		"token_limit": 8192,
	})
	if res.IsError {
		t.Fatalf("generate_repo_map root1 error: %s", textContent(t, res))
	}
	if !strings.Contains(textContent(t, res), "Target") {
		t.Fatalf("generate_repo_map root1 missing Target: %s", textContent(t, res))
	}

	res = callTool(t, ctx, session, "generate_repo_map", map[string]any{
		"root":        root2,
		"token_limit": 8192,
	})
	if res.IsError {
		t.Fatalf("generate_repo_map root2 error: %s", textContent(t, res))
	}
	if !strings.Contains(textContent(t, res), "Other") {
		t.Fatalf("generate_repo_map root2 missing Other: %s", textContent(t, res))
	}

	res = callTool(t, ctx, session, "neighborhood", map[string]any{
		"root":         root1,
		"target":       "Target",
		"hops":         1,
		"token_budget": 1000,
	})
	if res.IsError {
		t.Fatalf("neighborhood error: %s", textContent(t, res))
	}
	var neighborhood model.NeighborhoodResponse
	if err := json.Unmarshal([]byte(textContent(t, res)), &neighborhood); err != nil {
		t.Fatalf("decode neighborhood: %v", err)
	}
	if len(neighborhood.Items) == 0 {
		t.Fatalf("expected neighborhood items: %#v", neighborhood)
	}

	res = callTool(t, ctx, session, "search_symbols", map[string]any{
		"root":         root1,
		"query":        "Target",
		"token_budget": 1000,
	})
	if res.IsError {
		t.Fatalf("search_symbols error: %s", textContent(t, res))
	}
	var search model.SearchSymbolsResponse
	if err := json.Unmarshal([]byte(textContent(t, res)), &search); err != nil {
		t.Fatalf("decode search_symbols: %v", err)
	}
	if len(search.Items) == 0 {
		t.Fatalf("expected search items: %#v", search)
	}

	res = callTool(t, ctx, session, "search_symbols", map[string]any{
		"root":         root1,
		"query":        "Target",
		"token_budget": 1000,
		"mode":         "vector",
	})
	if res.IsError {
		t.Fatalf("vector search_symbols error: %s", textContent(t, res))
	}
	var vectorSearch model.SearchSymbolsResponse
	if err := json.Unmarshal([]byte(textContent(t, res)), &vectorSearch); err != nil {
		t.Fatalf("decode vector search_symbols: %v", err)
	}
	if vectorSearch.Mode != model.SearchModeVector || len(vectorSearch.Items) == 0 {
		t.Fatalf("unexpected vector search response: %#v", vectorSearch)
	}

	res = callTool(t, ctx, session, "file_outline", map[string]any{
		"root":         root1,
		"file":         "target.go",
		"token_budget": 1000,
	})
	if res.IsError {
		t.Fatalf("file_outline error: %s", textContent(t, res))
	}
	var outline model.FileOutlineResponse
	if err := json.Unmarshal([]byte(textContent(t, res)), &outline); err != nil {
		t.Fatalf("decode file_outline: %v", err)
	}
	if len(outline.Items) == 0 || outline.Items[0].Symbol != "Target" {
		t.Fatalf("unexpected outline: %#v", outline)
	}

	res = callTool(t, ctx, session, "symbol_body", map[string]any{
		"root":   root1,
		"file":   "target.go",
		"symbol": "Target",
	})
	if res.IsError {
		t.Fatalf("symbol_body error: %s", textContent(t, res))
	}
	var body model.SymbolBodyResponse
	if err := json.Unmarshal([]byte(textContent(t, res)), &body); err != nil {
		t.Fatalf("decode symbol_body: %v", err)
	}
	if body.Symbol != "Target" || len(body.Lines) == 0 {
		t.Fatalf("unexpected symbol body: %#v", body)
	}
}

func TestHTTPMCPAuthAndHealth(t *testing.T) {
	t.Parallel()

	root := writeFixture(t)
	server, _ := startTestHTTP(t, "secret-token", root)

	healthResp, err := http.Get(server.URL + "/healthz")
	if err != nil {
		t.Fatalf("GET /healthz: %v", err)
	}
	_, _ = io.Copy(io.Discard, healthResp.Body)
	_ = healthResp.Body.Close()
	if healthResp.StatusCode != http.StatusOK {
		t.Fatalf("/healthz status = %d, want 200", healthResp.StatusCode)
	}

	post := func(auth string) int {
		req, err := http.NewRequest(http.MethodPost, server.URL+"/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}`))
		if err != nil {
			t.Fatalf("new request: %v", err)
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json, text/event-stream")
		if auth != "" {
			req.Header.Set("Authorization", auth)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("POST /mcp: %v", err)
		}
		_, _ = io.Copy(io.Discard, resp.Body)
		_ = resp.Body.Close()
		return resp.StatusCode
	}
	if status := post(""); status != http.StatusUnauthorized {
		t.Fatalf("missing auth status = %d, want 401", status)
	}
	if status := post("Bearer wrong-token"); status != http.StatusUnauthorized {
		t.Fatalf("wrong auth status = %d, want 401", status)
	}
	if status := post("Bearer secret-token"); status == http.StatusUnauthorized {
		t.Fatalf("valid auth unexpectedly returned 401")
	}

	req, err := http.NewRequest(http.MethodPost, server.URL+"/mcp", strings.NewReader(`{}`))
	if err != nil {
		t.Fatalf("new unauthorized request: %v", err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("POST /mcp unauthorized: %v", err)
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	_ = resp.Body.Close()
	if got := resp.Header.Get("WWW-Authenticate"); got != `Bearer realm="struktura"` {
		t.Fatalf("WWW-Authenticate = %q, want %q", got, `Bearer realm="struktura"`)
	}

	headResp, err := http.Head(server.URL + "/healthz")
	if err != nil {
		t.Fatalf("HEAD /healthz: %v", err)
	}
	_ = headResp.Body.Close()
	if headResp.StatusCode != http.StatusOK {
		t.Fatalf("HEAD /healthz status = %d, want 200", headResp.StatusCode)
	}
	postHealth, err := http.Post(server.URL+"/healthz", "text/plain", nil)
	if err != nil {
		t.Fatalf("POST /healthz: %v", err)
	}
	_ = postHealth.Body.Close()
	if postHealth.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("POST /healthz status = %d, want 405", postHealth.StatusCode)
	}
}

func TestHTTPMCPDisallowedRootReturnsToolError(t *testing.T) {
	t.Parallel()

	allowedRoot := writeFixture(t)
	outsideRoot := t.TempDir()
	if err := os.WriteFile(filepath.Join(outsideRoot, "secret.go"), []byte("package main\nfunc Secret() {}\n"), 0o644); err != nil {
		t.Fatalf("write outside fixture: %v", err)
	}
	server, _ := startTestHTTP(t, "secret-token", allowedRoot)
	session, ctx := connectHTTPClient(t, server.URL, "secret-token")

	res := callTool(t, ctx, session, "generate_repo_map", map[string]any{
		"root":        outsideRoot,
		"token_limit": 8192,
	})
	if !res.IsError {
		t.Fatalf("expected tool error for disallowed root, got %s", textContent(t, res))
	}
	if !strings.Contains(strings.ToLower(textContent(t, res)), "allowed root") {
		t.Fatalf("disallowed-root error missing explanation: %s", textContent(t, res))
	}

	res = callTool(t, ctx, session, "neighborhood", map[string]any{
		"root":         outsideRoot,
		"target":       "Secret",
		"hops":         1,
		"token_budget": 1000,
	})
	if !res.IsError {
		t.Fatalf("expected neighborhood tool error for disallowed root, got %s", textContent(t, res))
	}
}

func TestParseConfigValidation(t *testing.T) {
	t.Parallel()

	env := func(values map[string]string) func(string) string {
		return func(key string) string { return values[key] }
	}
	t.Run("env configuration", func(t *testing.T) {
		root := writeFixture(t)
		cfg, err := parseConfig(nil, env(map[string]string{
			"STRUKTURA_HTTP_TOKEN":         "env-token",
			"STRUKTURA_HTTP_ALLOWED_ROOTS": root,
			"STRUKTURA_MCP_MAX_INDEXES":    "3",
		}), os.Stderr)
		if err != nil {
			t.Fatalf("parseConfig env returned error: %v", err)
		}
		if cfg.token != "env-token" || cfg.maxIndexes != 3 || !reflect.DeepEqual(cfg.allowedRoots, []string{root}) {
			t.Fatalf("unexpected config: %#v", cfg)
		}
	})
	t.Run("missing token", func(t *testing.T) {
		root := writeFixture(t)
		if _, err := parseConfig([]string{"--allow-root", root}, env(nil), os.Stderr); err == nil {
			t.Fatal("expected missing token error")
		}
	})
	t.Run("missing allowed root", func(t *testing.T) {
		if _, err := parseConfig([]string{"--token", "tok"}, env(nil), os.Stderr); err == nil {
			t.Fatal("expected missing allowed root error")
		}
	})
}

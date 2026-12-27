package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/alecnm/struktura-mcp/internal/adapter"
	"github.com/alecnm/struktura/pkg/model"
)

func TestHTTPMCPAllowedSubroot(t *testing.T) {
	t.Parallel()

	allowedRoot := writeFixture(t)
	subRoot := filepath.Join(allowedRoot, "sub")
	if err := os.MkdirAll(subRoot, 0o755); err != nil {
		t.Fatalf("mkdir subroot: %v", err)
	}
	if err := os.WriteFile(filepath.Join(subRoot, "inner.go"), []byte("package sub\n\nfunc Inner() {}\n"), 0o644); err != nil {
		t.Fatalf("write subroot fixture: %v", err)
	}

	server, _ := startTestHTTP(t, "secret-token", allowedRoot)
	session, ctx := connectHTTPClient(t, server.URL, "secret-token")
	res := callTool(t, ctx, session, "generate_repo_map", map[string]any{
		"root":        subRoot,
		"token_limit": 8192,
	})
	if res.IsError {
		t.Fatalf("generate_repo_map allowed subroot error: %s", textContent(t, res))
	}
	if !strings.Contains(textContent(t, res), "Inner") {
		t.Fatalf("allowed subroot map missing Inner: %s", textContent(t, res))
	}
}

func TestHTTPMCPDisallowedRootAllTools(t *testing.T) {
	t.Parallel()

	allowedRoot := writeFixture(t)
	outsideRoot := t.TempDir()
	if err := os.WriteFile(filepath.Join(outsideRoot, "secret.go"), []byte("package main\nfunc Secret() {}\n"), 0o644); err != nil {
		t.Fatalf("write outside fixture: %v", err)
	}
	server, _ := startTestHTTP(t, "secret-token", allowedRoot)
	session, ctx := connectHTTPClient(t, server.URL, "secret-token")

	tests := []struct {
		tool string
		args map[string]any
	}{
		{tool: "generate_repo_map", args: map[string]any{"root": outsideRoot}},
		{tool: "neighborhood", args: map[string]any{"root": outsideRoot, "target": "Secret", "hops": 1, "token_budget": 1000}},
		{tool: "search_symbols", args: map[string]any{"root": outsideRoot, "query": "Secret", "token_budget": 1000}},
		{tool: "file_outline", args: map[string]any{"root": outsideRoot, "file": "secret.go", "token_budget": 1000}},
		{tool: "symbol_body", args: map[string]any{"root": outsideRoot, "file": "secret.go", "symbol": "Secret"}},
	}
	for _, tc := range tests {
		tc := tc
		t.Run(tc.tool, func(t *testing.T) {
			res := callTool(t, ctx, session, tc.tool, tc.args)
			if !res.IsError {
				t.Fatalf("%s accepted root outside allowed roots: %s", tc.tool, textContent(t, res))
			}
			if !strings.Contains(strings.ToLower(textContent(t, res)), "allowed root") {
				t.Fatalf("%s error missing allowed-root explanation: %s", tc.tool, textContent(t, res))
			}
		})
	}
}

func TestHTTPMCPRejectsQueryOverrideDir(t *testing.T) {
	t.Parallel()

	root := writeFixture(t)
	server, _ := startTestHTTP(t, "secret-token", root)
	session, ctx := connectHTTPClient(t, server.URL, "secret-token")

	res := callTool(t, ctx, session, "generate_repo_map", map[string]any{
		"root":               root,
		"token_limit":        8192,
		"query_override_dir": t.TempDir(),
	})
	if !res.IsError {
		t.Fatalf("HTTP server accepted query_override_dir: %s", textContent(t, res))
	}
	if !strings.Contains(strings.ToLower(textContent(t, res)), "query_override_dir") {
		t.Fatalf("error text missing query_override_dir: %s", textContent(t, res))
	}
}

func TestHTTPMCPSessionTimeout(t *testing.T) {
	t.Parallel()

	root := writeFixture(t)
	server, _ := startTestHTTPWithOptions(t, "secret-token", 4, 100*time.Millisecond, root)

	postMCP := func(sessionID, body string) (*http.Response, error) {
		req, err := http.NewRequest(http.MethodPost, server.URL+"/mcp", strings.NewReader(body))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json, text/event-stream")
		req.Header.Set("Authorization", "Bearer secret-token")
		if sessionID != "" {
			req.Header.Set("Mcp-Session-Id", sessionID)
		}
		return http.DefaultClient.Do(req)
	}

	initBody := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26","capabilities":{},"clientInfo":{"name":"timeout-test","version":"1.0.0"}}}`
	resp, err := postMCP("", initBody)
	if err != nil {
		t.Fatalf("initialize request: %v", err)
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("initialize status = %d, want 200", resp.StatusCode)
	}
	sessionID := resp.Header.Get("Mcp-Session-Id")
	if sessionID == "" {
		t.Fatal("initialize response missing Mcp-Session-Id")
	}

	time.Sleep(400 * time.Millisecond)

	expiredResp, err := postMCP(sessionID, `{"jsonrpc":"2.0","id":2,"method":"tools/list","params":{}}`)
	if err != nil {
		t.Fatalf("post-expiry request: %v", err)
	}
	_, _ = io.Copy(io.Discard, expiredResp.Body)
	_ = expiredResp.Body.Close()
	if expiredResp.StatusCode != http.StatusNotFound {
		t.Fatalf("post-expiry status = %d, want 404", expiredResp.StatusCode)
	}
}

func TestHTTPMCPConcurrentCallsRespectBoundedPool(t *testing.T) {
	t.Parallel()

	root := writeFixture(t)
	server, pool := startTestHTTPWithOptions(t, "secret-token", 2, time.Minute, root)
	session, ctx := connectHTTPClient(t, server.URL, "secret-token")
	configs := []int64{1 << 20, 1<<20 + 1, 1<<20 + 2, 1<<20 + 3}

	const workers, iterations = 6, 8
	errCh := make(chan error, workers)
	var wg sync.WaitGroup
	for worker := 0; worker < workers; worker++ {
		worker := worker
		wg.Add(1)
		go func() {
			defer wg.Done()
			for iteration := 0; iteration < iterations; iteration++ {
				maxFileSize := configs[(worker+iteration)%len(configs)]
				callCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
				res, err := session.CallTool(callCtx, &mcp.CallToolParams{
					Name: "neighborhood",
					Arguments: map[string]any{
						"root":           root,
						"target":         "Target",
						"hops":           1,
						"token_budget":   8192,
						"max_file_size":  maxFileSize,
						"refresh_ttl_ms": 1000,
					},
				})
				cancel()
				if err != nil {
					errCh <- fmt.Errorf("worker %d iteration %d: CallTool error: %w", worker, iteration, err)
					return
				}
				if res.IsError {
					errCh <- fmt.Errorf("worker %d iteration %d: tool error: %s", worker, iteration, callResultText(res))
					return
				}
				var got model.NeighborhoodResponse
				if err := json.Unmarshal([]byte(callResultText(res)), &got); err != nil {
					errCh <- fmt.Errorf("worker %d iteration %d: decode: %w", worker, iteration, err)
					return
				}
				if got.Target != "Target" || len(got.Items) == 0 {
					errCh <- fmt.Errorf("worker %d iteration %d: unexpected neighborhood: %#v", worker, iteration, got)
					return
				}
			}
		}()
	}
	wg.Wait()
	close(errCh)
	for err := range errCh {
		t.Error(err)
	}
	if pool.Len() > pool.MaxEntries() {
		t.Fatalf("pool entries = %d, want <= %d", pool.Len(), pool.MaxEntries())
	}

	got := decodeHTTPResult[model.NeighborhoodResponse](t, callTool(t, ctx, session, "neighborhood", map[string]any{
		"root":         root,
		"target":       "Target",
		"hops":         1,
		"token_budget": 8192,
	}))
	if len(got.Items) == 0 {
		t.Fatalf("post-eviction query returned no items: %#v", got)
	}
}

func callResultText(res *mcp.CallToolResult) string {
	if res == nil {
		return ""
	}
	if res.StructuredContent != nil {
		if raw, err := json.Marshal(res.StructuredContent); err == nil {
			return string(raw)
		}
	}
	if len(res.Content) == 0 {
		return ""
	}
	if text, ok := res.Content[0].(*mcp.TextContent); ok {
		return text.Text
	}
	return ""
}

func decodeHTTPResult[T any](t *testing.T, res *mcp.CallToolResult) T {
	t.Helper()
	var out T
	if err := json.Unmarshal([]byte(textContent(t, res)), &out); err != nil {
		t.Fatalf("decode tool result: %v", err)
	}
	return out
}

func TestParseConfigFlags(t *testing.T) {
	t.Parallel()

	rootA := writeFixture(t)
	rootB := t.TempDir()
	env := func(values map[string]string) func(string) string {
		return func(key string) string { return values[key] }
	}
	cfg, err := parseConfig([]string{
		"--listen", "0.0.0.0:9999",
		"--token", "flag-token",
		"--allow-root", rootA,
		"--allow-root", rootB,
		"--max-indexes", "7",
		"--session-timeout", "5m",
	}, env(map[string]string{
		"STRUKTURA_HTTP_TOKEN":         "env-token",
		"STRUKTURA_HTTP_ALLOWED_ROOTS": filepath.Join(rootB, "ignored"),
		"STRUKTURA_MCP_MAX_INDEXES":    "3",
	}), io.Discard)
	if err != nil {
		t.Fatalf("parseConfig flags returned error: %v", err)
	}
	want := config{
		listen:         "0.0.0.0:9999",
		token:          "flag-token",
		allowedRoots:   []string{rootA, rootB},
		maxIndexes:     7,
		sessionTimeout: 5 * time.Minute,
		maxPoolBytes:   adapter.DefaultMaxPooledBytes,
		maxConcurrent:  adapter.DefaultMaxConcurrentCalls,
	}
	if !reflect.DeepEqual(cfg, want) {
		t.Fatalf("config = %#v, want %#v", cfg, want)
	}
}

func TestHTTPMCPContextAndRefreshTools(t *testing.T) {
	t.Parallel()

	root := writeFixture(t)
	if err := os.WriteFile(filepath.Join(root, "caller_test.go"), []byte("package main\n\nfunc TestCaller() {\n\tTarget()\n}\n"), 0o644); err != nil {
		t.Fatalf("write caller_test.go: %v", err)
	}
	server, _ := startTestHTTP(t, "secret-token", root)
	session, ctx := connectHTTPClient(t, server.URL, "secret-token")

	contextResp := decodeHTTPResult[model.BuildContextResponse](t, callTool(t, ctx, session, "build_context", map[string]any{
		"root":         root,
		"query":        "Target",
		"token_budget": 600,
	}))
	if len(contextResp.Items) == 0 || contextResp.TokenCount > 600 {
		t.Fatalf("unexpected build_context response: %+v", contextResp)
	}

	impactResp := decodeHTTPResult[model.ImpactAnalysisResponse](t, callTool(t, ctx, session, "impact_analysis", map[string]any{
		"root":         root,
		"target":       "Target",
		"hops":         1,
		"token_budget": 500,
	}))
	foundTest := false
	for _, file := range impactResp.RelatedTests {
		if file == "caller_test.go" {
			foundTest = true
		}
	}
	if !foundTest {
		t.Fatalf("impact_analysis missing related test: %+v", impactResp)
	}

	args := map[string]any{
		"root":           root,
		"target":         "Target",
		"hops":           1,
		"token_budget":   8192,
		"refresh_ttl_ms": 60000,
	}
	beforeResp := decodeHTTPResult[model.NeighborhoodResponse](t, callTool(t, ctx, session, "neighborhood", args))
	before := 0.0
	for _, item := range beforeResp.Items {
		if item.Direction == model.NeighborCaller && item.File == "caller.go" && item.Symbol == "Target" {
			before = item.Weight
		}
	}
	if err := os.WriteFile(filepath.Join(root, "caller.go"), []byte("package main\n\nfunc Caller() {\n\tTarget()\n\tTarget()\n\tTarget()\n}\n"), 0o644); err != nil {
		t.Fatalf("rewrite caller.go: %v", err)
	}
	args["refresh_paths"] = []string{"caller.go"}
	afterResp := decodeHTTPResult[model.NeighborhoodResponse](t, callTool(t, ctx, session, "neighborhood", args))
	after := 0.0
	for _, item := range afterResp.Items {
		if item.Direction == model.NeighborCaller && item.File == "caller.go" && item.Symbol == "Target" {
			after = item.Weight
		}
	}
	if after <= before {
		t.Fatalf("refresh_paths did not update caller weight: before=%v after=%v", before, after)
	}
}

func TestHTTPMCPMetricsEndpoint(t *testing.T) {
	t.Parallel()

	root := writeFixture(t)
	server, _ := startTestHTTP(t, "secret-token", root)

	unauth, err := http.Get(server.URL + "/metrics")
	if err != nil {
		t.Fatalf("GET /metrics without auth: %v", err)
	}
	_ = unauth.Body.Close()
	if unauth.StatusCode != http.StatusUnauthorized {
		t.Fatalf("unauth metrics status = %d, want 401", unauth.StatusCode)
	}

	req, err := http.NewRequest(http.MethodGet, server.URL+"/metrics", nil)
	if err != nil {
		t.Fatalf("new metrics request: %v", err)
	}
	req.Header.Set("Authorization", "Bearer secret-token")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("GET /metrics: %v", err)
	}
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("metrics status = %d, want 200", resp.StatusCode)
	}
	for _, want := range []string{"struktura_mcp_pool_indexes", "struktura_mcp_pool_estimated_bytes", "struktura_mcp_pool_evictions_total", "struktura_mcp_watcher_polls_total"} {
		if !strings.Contains(string(body), want) {
			t.Fatalf("metrics body missing %q: %s", want, body)
		}
	}
}

func TestHTTPMCPRequiresRootWhenOmitted(t *testing.T) {
	t.Parallel()

	allowedRoot := writeFixture(t)
	server, _ := startTestHTTP(t, "secret-token", allowedRoot)
	session, ctx := connectHTTPClient(t, server.URL, "secret-token")

	res := callTool(t, ctx, session, "search_symbols", map[string]any{"query": "Target"})
	if !res.IsError {
		t.Fatalf("remote HTTP accepted tool call without root: %s", textContent(t, res))
	}
	if !strings.Contains(strings.ToLower(textContent(t, res)), "root is required") {
		t.Fatalf("error missing root-required explanation: %s", textContent(t, res))
	}
}

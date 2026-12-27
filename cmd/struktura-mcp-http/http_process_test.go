package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/alecnm/struktura/pkg/model"
)

func TestHTTPSubprocessServesMCPAndShutsDown(t *testing.T) {
	bin := buildHTTPBinary(t)
	root := writeFixture(t)
	addr := freeTCPAddress(t)

	cmd := exec.Command(bin,
		"--listen", addr,
		"--token", "secret-token",
		"--allow-root", root,
		"--max-indexes", "2",
		"--session-timeout", "1m",
	)
	stderr := &lockedBuffer{}
	cmd.Stderr = stderr
	if err := cmd.Start(); err != nil {
		t.Fatalf("start HTTP binary: %v", err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	exited := false
	t.Cleanup(func() {
		if !exited {
			_ = cmd.Process.Kill()
			<-done
		}
	})

	baseURL := "http://" + addr
	waitForHTTPHealth(t, baseURL+"/healthz", done, stderr)

	unauthorizedReq, err := http.NewRequest(http.MethodPost, baseURL+"/mcp", strings.NewReader(`{}`))
	if err != nil {
		t.Fatalf("create unauthorized request: %v", err)
	}
	unauthorizedResp, err := http.DefaultClient.Do(unauthorizedReq)
	if err != nil {
		t.Fatalf("unauthorized POST /mcp: %v", err)
	}
	_, _ = io.Copy(io.Discard, unauthorizedResp.Body)
	_ = unauthorizedResp.Body.Close()
	if unauthorizedResp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("unauthorized status = %d, want 401", unauthorizedResp.StatusCode)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	client := mcp.NewClient(&mcp.Implementation{Name: "http-process-test", Version: "1.0.0"}, nil)
	session, err := client.Connect(ctx, &mcp.StreamableClientTransport{
		Endpoint:             baseURL + "/mcp",
		HTTPClient:           &http.Client{Transport: authTransport{token: "secret-token"}},
		DisableStandaloneSSE: true,
	}, nil)
	if err != nil {
		t.Fatalf("connect HTTP subprocess: %v\nstderr: %s", err, stderr.String())
	}

	listRes, err := session.ListTools(ctx, nil)
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}
	names := make([]string, 0, len(listRes.Tools))
	for _, tool := range listRes.Tools {
		names = append(names, tool.Name)
	}
	sort.Strings(names)
	wantNames := []string{"build_context", "file_outline", "generate_repo_map", "impact_analysis", "neighborhood", "search_symbols", "symbol_body"}
	if strings.Join(names, ",") != strings.Join(wantNames, ",") {
		t.Fatalf("tool names = %v, want %v", names, wantNames)
	}

	res := callTool(t, ctx, session, "generate_repo_map", map[string]any{
		"root":        root,
		"token_limit": 2048,
	})
	if res.IsError || !strings.Contains(textContent(t, res), "Target") {
		t.Fatalf("generate_repo_map result: isError=%v text=%s", res.IsError, textContent(t, res))
	}

	res = callTool(t, ctx, session, "symbol_body", map[string]any{
		"root":   root,
		"file":   "target.go",
		"symbol": "Target",
	})
	if res.IsError {
		t.Fatalf("symbol_body returned error: %s", textContent(t, res))
	}
	var body model.SymbolBodyResponse
	if err := json.Unmarshal([]byte(textContent(t, res)), &body); err != nil {
		t.Fatalf("decode symbol_body: %v", err)
	}
	if len(body.Lines) == 0 {
		t.Fatalf("symbol_body returned no lines: %+v", body)
	}

	if err := session.Close(); err != nil {
		t.Fatalf("close HTTP session: %v", err)
	}

	if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatalf("send SIGTERM: %v", err)
	}
	select {
	case err := <-done:
		exited = true
		if err != nil {
			t.Fatalf("HTTP subprocess exited with error: %v\nstderr: %s", err, stderr.String())
		}
	case <-time.After(10 * time.Second):
		t.Fatalf("HTTP subprocess did not shut down after SIGTERM\nstderr: %s", stderr.String())
	}
}

func buildHTTPBinary(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "struktura-mcp-http")
	cmd := exec.Command("go", "build", "-o", bin, ".")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("build HTTP binary: %v\n%s", err, out)
	}
	return bin
}

func freeTCPAddress(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("reserve free port: %v", err)
	}
	addr := ln.Addr().String()
	if err := ln.Close(); err != nil {
		t.Fatalf("release reserved port: %v", err)
	}
	return addr
}

func waitForHTTPHealth(t *testing.T, url string, done chan error, stderr *lockedBuffer) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	client := &http.Client{Timeout: 250 * time.Millisecond}
	for {
		select {
		case err := <-done:
			// Preserve the result for cleanup and the shutdown check.
			done <- err
			t.Fatalf("HTTP subprocess exited before health check: %v\nstderr: %s", err, stderr.String())
		default:
		}
		resp, err := client.Get(url)
		if err == nil {
			_, _ = io.Copy(io.Discard, resp.Body)
			_ = resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				return
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s: last error %v\nstderr: %s", url, err, stderr.String())
		}
		time.Sleep(25 * time.Millisecond)
	}
}

type lockedBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.b.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.b.String()
}

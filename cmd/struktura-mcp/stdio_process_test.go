package main

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestStdioSubprocessServesAllTools(t *testing.T) {
	bin := buildStdioBinary(t)

	versionCmd := exec.Command(bin, "--version")
	versionOut, err := versionCmd.CombinedOutput()
	if err != nil {
		t.Fatalf("run --version: %v\n%s", err, versionOut)
	}
	if !strings.HasPrefix(string(versionOut), "struktura-mcp ") {
		t.Fatalf("version output = %q, want struktura-mcp prefix", strings.TrimSpace(string(versionOut)))
	}

	root := writeStdioFixture(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	serverCmd := exec.Command(bin)
	serverCmd.Dir = root
	serverCmd.Env = append(os.Environ(), "STRUKTURA_MCP_MAX_INDEXES=2")
	client := mcp.NewClient(&mcp.Implementation{Name: "stdio-process-test", Version: "1.0.0"}, nil)
	session, err := client.Connect(ctx, &mcp.CommandTransport{Command: serverCmd}, nil)
	if err != nil {
		t.Fatalf("connect stdio subprocess: %v", err)
	}

	initResult := session.InitializeResult()
	if initResult == nil || initResult.ServerInfo == nil || initResult.ServerInfo.Name != "struktura" {
		t.Fatalf("unexpected initialize result: %+v", initResult)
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

	var repoMap struct {
		RenderedMap string `json:"rendered_map"`
		TokenLimit  int    `json:"token_limit"`
	}
	callStdioToolJSON(t, ctx, session, "generate_repo_map", map[string]any{
		"root":        ".",
		"token_limit": 2048,
	}, &repoMap)
	if repoMap.TokenLimit != 2048 || !strings.Contains(repoMap.RenderedMap, "Target") {
		t.Fatalf("unexpected generate_repo_map result: %+v", repoMap)
	}

	var search struct {
		Items []struct {
			File   string `json:"file"`
			Symbol string `json:"symbol"`
		} `json:"items"`
	}
	callStdioToolJSON(t, ctx, session, "search_symbols", map[string]any{
		"root":         ".",
		"query":        "Target",
		"token_budget": 1000,
	}, &search)
	if len(search.Items) == 0 {
		t.Fatal("search_symbols returned no items")
	}

	var outline struct {
		Items []struct {
			Symbol string `json:"symbol"`
		} `json:"items"`
	}
	callStdioToolJSON(t, ctx, session, "file_outline", map[string]any{
		"root":         ".",
		"file":         "target.go",
		"token_budget": 1000,
	}, &outline)
	if len(outline.Items) != 1 || outline.Items[0].Symbol != "Target" {
		t.Fatalf("unexpected file_outline: %+v", outline)
	}

	var neighborhood struct {
		TargetFiles []string `json:"target_files"`
		Items       []struct {
			Direction string `json:"direction"`
			File      string `json:"file"`
			Symbol    string `json:"symbol"`
		} `json:"items"`
	}
	callStdioToolJSON(t, ctx, session, "neighborhood", map[string]any{
		"root":         ".",
		"target":       "Target",
		"hops":         1,
		"token_budget": 2000,
	}, &neighborhood)
	foundCaller := false
	for _, item := range neighborhood.Items {
		if item.Direction == "caller" && item.File == "caller.go" && item.Symbol == "Target" {
			foundCaller = true
		}
	}
	if !foundCaller {
		t.Fatalf("neighborhood missing caller.go Target: %+v", neighborhood)
	}

	var body struct {
		Symbol string   `json:"symbol"`
		Lines  []string `json:"lines"`
	}
	callStdioToolJSON(t, ctx, session, "symbol_body", map[string]any{
		"root":   ".",
		"file":   "target.go",
		"symbol": "Target",
	}, &body)
	if len(body.Lines) == 0 {
		t.Fatalf("symbol_body returned no lines: %+v", body)
	}

	if err := session.Close(); err != nil {
		t.Fatalf("close stdio session: %v", err)
	}
	if serverCmd.ProcessState == nil || serverCmd.ProcessState.ExitCode() != 0 {
		t.Fatalf("stdio subprocess exit state = %v, want exit 0", serverCmd.ProcessState)
	}
}

func buildStdioBinary(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "struktura-mcp")
	cmd := exec.Command("go", "build", "-o", bin, ".")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("build stdio binary: %v\n%s", err, out)
	}
	return bin
}

func writeStdioFixture(t *testing.T) string {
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

func callStdioToolJSON(t *testing.T, ctx context.Context, session *mcp.ClientSession, name string, args map[string]any, out any) {
	t.Helper()
	res, err := session.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("CallTool(%q): %v", name, err)
	}
	if res == nil {
		t.Fatalf("CallTool(%q) returned nil result", name)
	}
	if res.IsError {
		t.Fatalf("CallTool(%q) returned tool error: %s", name, resultText(t, res))
	}
	if err := json.Unmarshal([]byte(resultText(t, res)), out); err != nil {
		t.Fatalf("decode %s result: %v", name, err)
	}
}

package adapter

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alecnm/struktura/pkg/model"
)

func TestBuildContextTool(t *testing.T) {
	t.Parallel()

	root := writeFixture(t)
	if err := os.WriteFile(filepath.Join(root, "caller_test.go"), []byte("package main\n\nfunc TestCaller() {\n\tTarget()\n}\n"), 0o644); err != nil {
		t.Fatalf("write caller_test.go: %v", err)
	}
	session := newTestSessionWithPool(t, NewPool(PoolOptions{MaxEntries: 2}))
	ctx := testContext(t)

	resp := decodeToolResult[model.BuildContextResponse](t, callTool(t, ctx, session, "build_context", map[string]any{
		"root":         root,
		"query":        "Target",
		"token_budget": 600,
		"detail_level": "outline",
	}))
	if resp.TokenCount <= 0 || resp.TokenCount > 600 {
		t.Fatalf("TokenCount = %d, want in (0, 600]", resp.TokenCount)
	}
	foundSymbol := false
	for _, item := range resp.Items {
		if item.Kind == "symbol" && item.Symbol == "Target" {
			foundSymbol = true
		}
	}
	if !foundSymbol {
		t.Fatalf("build_context items missing Target: %+v", resp.Items)
	}

	body := decodeToolResult[model.BuildContextResponse](t, callTool(t, ctx, session, "build_context", map[string]any{
		"root":         root,
		"targets":      []string{"Target"},
		"token_budget": 1200,
		"detail_level": "body",
	}))
	haveBody := false
	for _, item := range body.Items {
		if item.Kind == "symbol" && item.Symbol == "Target" && strings.Contains(item.Text, "func Target()") {
			haveBody = true
		}
	}
	if !haveBody {
		t.Fatalf("build_context body missing Target function: %+v", body.Items)
	}

	tight := decodeToolResult[model.BuildContextResponse](t, callTool(t, ctx, session, "build_context", map[string]any{
		"root":         root,
		"query":        "Target",
		"token_budget": 1,
	}))
	if tight.TokenCount > 1 {
		t.Fatalf("tight build_context TokenCount = %d, want <= 1", tight.TokenCount)
	}
}

func TestImpactAnalysisTool(t *testing.T) {
	t.Parallel()

	root := writeFixture(t)
	if err := os.WriteFile(filepath.Join(root, "caller_test.go"), []byte("package main\n\nfunc TestCaller() {\n\tTarget()\n}\n"), 0o644); err != nil {
		t.Fatalf("write caller_test.go: %v", err)
	}
	session := newTestSessionWithPool(t, NewPool(PoolOptions{MaxEntries: 2}))
	ctx := testContext(t)

	resp := decodeToolResult[model.ImpactAnalysisResponse](t, callTool(t, ctx, session, "impact_analysis", map[string]any{
		"root":         root,
		"target":       "Target",
		"hops":         1,
		"token_budget": 500,
	}))
	if resp.TokenCount <= 0 || resp.TokenCount > 500 {
		t.Fatalf("TokenCount = %d, want in (0, 500]", resp.TokenCount)
	}
	foundCaller, foundTest := false, false
	for _, item := range resp.Items {
		if item.File == "caller.go" && item.Hops == 1 {
			foundCaller = true
		}
		if item.File == "caller_test.go" && item.Test {
			foundTest = true
		}
	}
	if !foundCaller || !foundTest {
		t.Fatalf("impact items missing caller/test: %+v", resp.Items)
	}
	foundRelatedTest := false
	for _, file := range resp.RelatedTests {
		if file == "caller_test.go" {
			foundRelatedTest = true
		}
	}
	if !foundRelatedTest {
		t.Fatalf("RelatedTests = %v, want caller_test.go", resp.RelatedTests)
	}
}

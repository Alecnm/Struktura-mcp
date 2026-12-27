package adapter

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/alecnm/struktura/pkg/model"
)

func compactText(t *testing.T, res *mcp.CallToolResult) string {
	t.Helper()
	if len(res.Content) == 0 {
		t.Fatal("result has no content")
	}
	text, ok := res.Content[0].(*mcp.TextContent)
	if !ok {
		t.Fatalf("content[0] = %T, want *mcp.TextContent", res.Content[0])
	}
	return text.Text
}

func TestCompactToolContentPreservesStructuredResult(t *testing.T) {
	t.Parallel()

	session := newTestSession(t)
	ctx := testContext(t)
	root := writeFixture(t)

	searchRes := callTool(t, ctx, session, "search_symbols", map[string]any{
		"root": root, "query": "Target", "token_budget": 1000,
	})
	searchText := compactText(t, searchRes)
	if !strings.Contains(searchText, "symbol\ttarget.go:3\tTarget\tdef") {
		t.Fatalf("compact search text missing expected line:\n%s", searchText)
	}
	if strings.Contains(searchText, `"score"`) || strings.Contains(searchText, `"column"`) {
		t.Fatalf("compact search text leaked verbose JSON fields:\n%s", searchText)
	}
	var searchStructured model.SearchSymbolsResponse
	raw, err := json.Marshal(searchRes.StructuredContent)
	if err != nil {
		t.Fatalf("marshal structured search: %v", err)
	}
	if err := json.Unmarshal(raw, &searchStructured); err != nil {
		t.Fatalf("decode structured search: %v", err)
	}
	if len(searchStructured.Items) == 0 || searchStructured.Items[0].Score == 0 {
		t.Fatalf("structured search result missing full data: %+v", searchStructured)
	}
	if len(searchText) >= len(raw)/2 {
		t.Fatalf("compact search text %d bytes not substantially smaller than structured %d bytes", len(searchText), len(raw))
	}

	contextRes := callTool(t, ctx, session, "build_context", map[string]any{
		"root": root, "query": "Target", "token_budget": 1200,
	})
	contextText := compactText(t, contextRes)
	if !strings.Contains(contextText, "[symbol") || !strings.Contains(contextText, "target.go") {
		t.Fatalf("compact build_context text missing header:\n%s", contextText)
	}
	raw, err = json.Marshal(contextRes.StructuredContent)
	if err != nil {
		t.Fatalf("marshal structured context: %v", err)
	}
	if len(contextText) >= len(raw)*3/4 {
		t.Fatalf("compact context text %d bytes not smaller than structured %d bytes", len(contextText), len(raw))
	}

	bodyRes := callTool(t, ctx, session, "symbol_body", map[string]any{
		"root": root, "file": "target.go", "symbol": "Target", "max_lines": 2,
	})
	bodyText := compactText(t, bodyRes)
	if !strings.HasPrefix(bodyText, "target.go:3-4 Target") || !strings.Contains(bodyText, "func Target()") {
		t.Fatalf("unexpected compact symbol_body text:\n%s", bodyText)
	}

	outlineRes := callTool(t, ctx, session, "file_outline", map[string]any{
		"root": root, "file": "target.go",
	})
	if text := compactText(t, outlineRes); !strings.Contains(text, "def\t3-5\tTarget") {
		t.Fatalf("unexpected compact file_outline text:\n%s", text)
	}

	neighborhoodRes := callTool(t, ctx, session, "neighborhood", map[string]any{
		"root": root, "target": "Target",
	})
	if text := compactText(t, neighborhoodRes); !strings.Contains(text, "caller\tcaller.go:4\tTarget") {
		t.Fatalf("unexpected compact neighborhood text:\n%s", text)
	}

	impactRes := callTool(t, ctx, session, "impact_analysis", map[string]any{
		"root": root, "target": "Target",
	})
	if text := compactText(t, impactRes); !strings.Contains(text, "impact\tcaller.go") {
		t.Fatalf("unexpected compact impact text:\n%s", text)
	}

	mapRes := callTool(t, ctx, session, "generate_repo_map", map[string]any{
		"root": root,
	})
	if text := compactText(t, mapRes); !strings.Contains(text, "Target") || strings.HasPrefix(text, "{") {
		t.Fatalf("unexpected compact repo map text:\n%s", text)
	}
	if mapRes.StructuredContent == nil {
		t.Fatal("repo map result missing structured content")
	}
}

package adapter

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/alecnm/struktura/pkg/model"
)

func TestHTTPSemanticProviderAndMCPHybrid(t *testing.T) {
	t.Parallel()

	var sawAuth, sawQuery string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %s, want POST", r.Method)
		}
		sawAuth = r.Header.Get("Authorization")
		var req struct {
			Query string `json:"query"`
			Limit int    `json:"limit"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Errorf("decode provider request: %v", err)
		}
		sawQuery = req.Query
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"items": []model.SearchItem{{
				Kind: model.SearchMatchSymbol, File: "generated/semantic.go", Line: 5,
				Symbol: "SemanticGem", TagKind: model.KindDef, Score: 0.9,
			}},
		})
	}))
	defer server.Close()

	provider := NewHTTPSemanticProvider(server.URL, "semantic-token", server.Client())
	root := writeFixture(t)
	session := newTestSessionWithPool(t, NewPool(PoolOptions{MaxEntries: 2, SemanticProvider: provider}))
	ctx := testContext(t)

	resp := decodeToolResult[model.SearchSymbolsResponse](t, callTool(t, ctx, session, "search_symbols", map[string]any{
		"root":         root,
		"query":        "semantic-only-zzz",
		"token_budget": 1000,
		"mode":         "hybrid",
	}))
	if resp.Mode != model.SearchModeHybrid {
		t.Fatalf("mode = %q, want hybrid", resp.Mode)
	}
	found := false
	for _, item := range resp.Items {
		if item.Symbol == "SemanticGem" {
			found = true
		}
	}
	if !found {
		t.Fatalf("hybrid response missing provider item: %+v", resp.Items)
	}
	if sawAuth != "Bearer semantic-token" || sawQuery != "semantic-only-zzz" {
		t.Fatalf("provider request auth=%q query=%q", sawAuth, sawQuery)
	}
}

func TestSemanticHTTPConfigFromEnv(t *testing.T) {
	t.Parallel()

	cfg := SemanticHTTPConfigFromEnv(func(key string) string {
		switch key {
		case "STRUKTURA_MCP_SEMANTIC_URL":
			return " http://127.0.0.1:9999/search "
		case "STRUKTURA_MCP_SEMANTIC_TOKEN":
			return " tok "
		default:
			return ""
		}
	})
	if cfg.URL != "http://127.0.0.1:9999/search" || cfg.Token != "tok" {
		t.Fatalf("unexpected config: %+v", cfg)
	}
	if provider := SemanticProviderFromEnv(func(string) string { return "" }); provider != nil {
		t.Fatalf("expected nil provider without URL, got %T", provider)
	}
}

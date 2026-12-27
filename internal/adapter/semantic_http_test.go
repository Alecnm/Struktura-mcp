package adapter

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/alecnm/struktura/pkg/model"
	"github.com/alecnm/struktura/pkg/repomap"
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
	provider, err := SemanticProviderFromEnv(func(string) string { return "" })
	if err != nil || provider != nil {
		t.Fatalf("expected nil provider without config, got %T err=%v", provider, err)
	}
}

func TestFileEmbeddingProviderFromEnvAndHybrid(t *testing.T) {
	t.Parallel()

	vec, err := (repomap.HashQueryEmbedder{}).EmbedQuery(context.Background(), "ChargeCustomer")
	if err != nil {
		t.Fatalf("hash embed: %v", err)
	}
	payload := map[string]any{
		"version":    "1",
		"dimensions": len(vec),
		"entries": []map[string]any{{
			"file": "billing/charge.go", "symbol": "ChargeCustomer", "line": 3,
			"kind": "symbol", "tag_kind": "def", "vector": vec,
		}},
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal embeddings: %v", err)
	}
	path := filepath.Join(t.TempDir(), "embeddings.json")
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatalf("write embeddings: %v", err)
	}
	provider, err := SemanticProviderFromEnv(func(key string) string {
		if key == "STRUKTURA_MCP_EMBEDDINGS_FILE" {
			return path
		}
		return ""
	})
	if err != nil || provider == nil {
		t.Fatalf("SemanticProviderFromEnv = %T, err=%v", provider, err)
	}
	items, err := provider.Search(context.Background(), "ChargeCustomer", 5)
	if err != nil || len(items) == 0 || items[0].File != "billing/charge.go" {
		t.Fatalf("provider search items=%+v err=%v", items, err)
	}
}

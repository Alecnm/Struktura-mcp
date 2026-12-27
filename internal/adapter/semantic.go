package adapter

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/alecnm/struktura/pkg/model"
	"github.com/alecnm/struktura/pkg/repomap"
)

// SemanticHTTPConfig holds optional semantic search provider connection
// settings. Empty URL disables semantic provider wiring.
type SemanticHTTPConfig struct {
	URL   string
	Token string
}

// SemanticHTTPConfigFromEnv reads STRUKTURA_MCP_SEMANTIC_URL and
// STRUKTURA_HTTP_SEMANTIC_TOKEN (or STRUKTURA_MCP_SEMANTIC_TOKEN).
func SemanticHTTPConfigFromEnv(getenv func(string) string) SemanticHTTPConfig {
	if getenv == nil {
		return SemanticHTTPConfig{}
	}
	token := strings.TrimSpace(getenv("STRUKTURA_MCP_SEMANTIC_TOKEN"))
	if token == "" {
		token = strings.TrimSpace(getenv("STRUKTURA_HTTP_SEMANTIC_TOKEN"))
	}
	return SemanticHTTPConfig{
		URL:   strings.TrimSpace(getenv("STRUKTURA_MCP_SEMANTIC_URL")),
		Token: token,
	}
}

// HTTPSemanticProvider queries an external/local semantic search endpoint.
// Request JSON: {"query":"...","limit":N}; response JSON:
// {"items":[...]} (or a bare array of SearchItem objects).
type HTTPSemanticProvider struct {
	endpoint string
	token    string
	client   *http.Client
}

// NewHTTPSemanticProvider creates a semantic provider. Nil client uses a 10s
// timeout HTTP client.
func NewHTTPSemanticProvider(endpoint, token string, client *http.Client) *HTTPSemanticProvider {
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	return &HTTPSemanticProvider{endpoint: endpoint, token: token, client: client}
}

// SemanticProviderFromEnv returns a semantic provider from
// STRUKTURA_MCP_EMBEDDINGS_FILE (local file-backed embeddings) or
// STRUKTURA_MCP_SEMANTIC_URL (HTTP provider), or nil when neither is set.
func SemanticProviderFromEnv(getenv func(string) string) (repomap.SemanticSearchProvider, error) {
	if getenv != nil {
		if file := strings.TrimSpace(getenv("STRUKTURA_MCP_EMBEDDINGS_FILE")); file != "" {
			return repomap.LoadFileEmbeddingProvider(file, nil)
		}
	}
	cfg := SemanticHTTPConfigFromEnv(getenv)
	if cfg.URL == "" {
		return nil, nil
	}
	return NewHTTPSemanticProvider(cfg.URL, cfg.Token, nil), nil
}

func (p *HTTPSemanticProvider) Search(ctx context.Context, query string, limit int) ([]model.SearchItem, error) {
	if p == nil || strings.TrimSpace(p.endpoint) == "" {
		return nil, nil
	}
	payload, err := json.Marshal(struct {
		Query string `json:"query"`
		Limit int    `json:"limit"`
	}{Query: query, Limit: limit})
	if err != nil {
		return nil, fmt.Errorf("semantic provider: encode request: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.endpoint, bytes.NewReader(payload))
	if err != nil {
		return nil, fmt.Errorf("semantic provider: create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	if strings.TrimSpace(p.token) != "" {
		req.Header.Set("Authorization", "Bearer "+p.token)
	}
	resp, err := p.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("semantic provider: request: %w", err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, fmt.Errorf("semantic provider: read response: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("semantic provider: status %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return []model.SearchItem{}, nil
	}
	var items []model.SearchItem
	if trimmed[0] == '[' {
		if err := json.Unmarshal(trimmed, &items); err != nil {
			return nil, fmt.Errorf("semantic provider: decode array: %w", err)
		}
		return items, nil
	}
	var wrapper struct {
		Items []model.SearchItem `json:"items"`
	}
	if err := json.Unmarshal(trimmed, &wrapper); err != nil {
		return nil, fmt.Errorf("semantic provider: decode object: %w", err)
	}
	return wrapper.Items, nil
}

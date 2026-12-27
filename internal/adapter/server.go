// Package adapter holds the shared Struktura MCP tool schemas, handlers, and
// bounded index pool used by both the stdio and streamable HTTP binaries.
package adapter

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/alecnm/struktura-mcp/internal/version"
	"github.com/alecnm/struktura/pkg/model"
	"github.com/alecnm/struktura/pkg/repomap"
)

// NewServer registers the Struktura MCP tools around pool. Both transports use
// this single registration path.
func NewServer(pool *Pool) *mcp.Server {
	server := mcp.NewServer(
		&mcp.Implementation{Name: serverName, Version: version.Current().Version},
		&mcp.ServerOptions{
			Instructions: serverInstructions,
		},
	)

	mcp.AddTool(server, &mcp.Tool{
		Name:        "generate_repo_map",
		Description: "Generate a token-budgeted repository map (Level 0 orientation).",
	}, pool.generateRepoMap)

	mcp.AddTool(server, &mcp.Tool{
		Name:        "neighborhood",
		Description: "Return ranked callers, callees, and dependencies for a file or symbol with one or two hops (Level 1).",
	}, pool.neighborhood)

	mcp.AddTool(server, &mcp.Tool{
		Name:        "search_symbols",
		Description: "Search definition/reference symbols and repo-relative file paths with lexical (default), deterministic vector, or hybrid fusion mode within a token budget.",
	}, pool.searchSymbols)

	mcp.AddTool(server, &mcp.Tool{
		Name:        "file_outline",
		Description: "Return the definition outline (symbols and line ranges) for one repository file.",
	}, pool.fileOutline)

	mcp.AddTool(server, &mcp.Tool{
		Name:        "symbol_body",
		Description: "Return the exact definition lines for a symbol in a repository file (Level 2).",
	}, pool.symbolBody)

	mcp.AddTool(server, &mcp.Tool{
		Name:        "build_context",
		Description: "Assemble a token-budgeted cross-file context package around a query or explicit targets, with signature/outline/body detail levels and related tests.",
	}, pool.buildContext)

	mcp.AddTool(server, &mcp.Tool{
		Name:        "impact_analysis",
		Description: "Return reverse caller impact up to two hops plus related test files within a token budget.",
	}, pool.impactAnalysis)

	return server
}

// Run serves the shared MCP server over transport until ctx is canceled or the
// transport ends, then closes pool.
func Run(ctx context.Context, transport mcp.Transport, pool *Pool) error {
	if pool == nil {
		return errors.New("adapter: pool is required")
	}
	defer pool.Close()
	return NewServer(pool).Run(ctx, transport)
}

func applyIndexRefresh(ctx context.Context, idx *repomap.Index, forceRefresh bool, refreshPaths []string) error {
	if forceRefresh {
		idx.Invalidate()
		return nil
	}
	if len(refreshPaths) > 0 {
		return idx.RefreshPaths(ctx, refreshPaths)
	}
	return nil
}

func (p *Pool) generateRepoMap(ctx context.Context, _ *mcp.CallToolRequest, args generateRepoMapArgs) (*mcp.CallToolResult, generateRepoMapResult, error) {
	root, err := p.validateRoot(args.Root)
	if err != nil {
		return nil, generateRepoMapResult{}, err
	}
	if strings.TrimSpace(args.QueryOverrideDir) != "" && !p.allowQueryOverrideDir {
		return nil, generateRepoMapResult{}, errors.New("query_override_dir is not allowed")
	}
	tokenLimit := args.TokenLimit
	maxContextWindow := args.MaxContextWindow
	if tokenLimit <= 0 && maxContextWindow <= 0 {
		maxContextWindow = DefaultMaxContextWindow
	}

	_, report, err := repomap.GenerateRepoMap(ctx, repomap.Input{
		Root:             root,
		ChatFiles:        args.ChatFiles,
		MentionedFiles:   args.MentionedFiles,
		OtherFiles:       args.OtherFiles,
		MentionedIdents:  args.MentionedIdents,
		TokenLimit:       tokenLimit,
		MaxContextWindow: maxContextWindow,
		MaxFileSize:      args.MaxFileSize,
		ExcludeUnranked:  args.ExcludeUnranked,
		ForceRefresh:     args.ForceRefresh,
		CacheDir:         args.CacheDir,
		QueryOverrideDir: args.QueryOverrideDir,
		IgnoreDirs:       args.IgnoreDirs,
		ChangedFiles:     args.ChangedFiles,
		GitChanged:       args.GitChanged,
		MaxLineLength:    args.MaxLineLength,
		Workers:          args.Workers,
	})
	if err != nil {
		return nil, generateRepoMapResult{}, err
	}

	return nil, generateRepoMapResult{
		RenderedMap:  report.RenderedMap,
		TokenCount:   report.TokenCount,
		TokenLimit:   report.TokenLimit,
		Truncated:    report.Truncated,
		Warnings:     report.Warnings,
		ChangedFiles: report.ChangedFiles,
		SkippedFiles: summarizeSkippedFiles(report.Warnings),
	}, nil
}

// summarizeSkippedFiles converts warning summaries into structured counts keyed
// by extension (or "none"), with "oversize" for files skipped by the size cap.
func summarizeSkippedFiles(warnings []string) map[string]int {
	stats := make(map[string]int)
	for _, warning := range warnings {
		const prefix = "unsupported language: skipped "
		switch {
		case strings.HasPrefix(warning, prefix):
			rest := strings.TrimPrefix(warning, prefix)
			countText, _, ok := strings.Cut(rest, " ")
			if !ok {
				continue
			}
			count := 0
			for _, r := range countText {
				if r < '0' || r > '9' {
					count = -1
					break
				}
				count = count*10 + int(r-'0')
			}
			if count <= 0 {
				continue
			}
			if strings.Contains(rest, "with no extension") {
				stats["none"] += count
				continue
			}
			const marker = `with extension "`
			idx := strings.Index(rest, marker)
			if idx < 0 {
				continue
			}
			ext := rest[idx+len(marker):]
			if end := strings.IndexByte(ext, '"'); end >= 0 {
				ext = ext[:end]
			}
			if ext == "" {
				continue
			}
			stats[ext] += count
		case strings.HasPrefix(warning, "skip "):
			stats["other"]++
		case strings.Contains(warning, "exceeds limit"):
			stats["oversize"]++
		}
	}
	if len(stats) == 0 {
		return nil
	}
	return stats
}

func (p *Pool) neighborhood(ctx context.Context, _ *mcp.CallToolRequest, args neighborhoodArgs) (*mcp.CallToolResult, model.NeighborhoodResponse, error) {
	var refreshTTL time.Duration
	if args.RefreshTTLMS > 0 {
		refreshTTL = time.Duration(args.RefreshTTLMS) * time.Millisecond
	}
	idx, release, err := p.getWithTTL(args.Root, args.MaxFileSize, args.IgnoreDirs, args.CacheDir, refreshTTL)
	if err != nil {
		return nil, model.NeighborhoodResponse{}, err
	}
	defer release()
	if err := applyIndexRefresh(ctx, idx, args.ForceRefresh, args.RefreshPaths); err != nil {
		return nil, model.NeighborhoodResponse{}, err
	}
	resp, err := idx.NeighborhoodWithRequest(ctx, model.NeighborhoodRequest{
		Root:         args.Root,
		Target:       args.Target,
		Hops:         args.Hops,
		TokenBudget:  args.TokenBudget,
		ChatFiles:    args.ChatFiles,
		ChangedFiles: args.ChangedFiles,
		GitChanged:   args.GitChanged,
	})
	if err != nil {
		return nil, model.NeighborhoodResponse{}, err
	}
	return nil, resp, nil
}

func (p *Pool) searchSymbols(ctx context.Context, _ *mcp.CallToolRequest, args searchSymbolsArgs) (*mcp.CallToolResult, model.SearchSymbolsResponse, error) {
	var refreshTTL time.Duration
	if args.RefreshTTLMS > 0 {
		refreshTTL = time.Duration(args.RefreshTTLMS) * time.Millisecond
	}
	idx, release, err := p.getWithTTL(args.Root, args.MaxFileSize, args.IgnoreDirs, args.CacheDir, refreshTTL)
	if err != nil {
		return nil, model.SearchSymbolsResponse{}, err
	}
	defer release()
	if err := applyIndexRefresh(ctx, idx, args.ForceRefresh, args.RefreshPaths); err != nil {
		return nil, model.SearchSymbolsResponse{}, err
	}
	resp, err := idx.SearchSymbolsWithMode(ctx, args.Query, args.TokenBudget, args.IncludeReferences, model.SearchMode(args.Mode))
	if err != nil {
		return nil, model.SearchSymbolsResponse{}, err
	}
	return nil, resp, nil
}

func (p *Pool) fileOutline(ctx context.Context, _ *mcp.CallToolRequest, args fileOutlineArgs) (*mcp.CallToolResult, model.FileOutlineResponse, error) {
	idx, release, err := p.get(args.Root, args.MaxFileSize, nil, "")
	if err != nil {
		return nil, model.FileOutlineResponse{}, err
	}
	defer release()
	resp, err := idx.FileOutline(ctx, args.File, args.TokenBudget)
	if err != nil {
		return nil, model.FileOutlineResponse{}, err
	}
	return nil, resp, nil
}

func (p *Pool) symbolBody(ctx context.Context, _ *mcp.CallToolRequest, args symbolBodyArgs) (*mcp.CallToolResult, model.SymbolBodyResponse, error) {
	idx, release, err := p.get(args.Root, args.MaxFileSize, nil, "")
	if err != nil {
		return nil, model.SymbolBodyResponse{}, err
	}
	defer release()
	resp, err := idx.SymbolBody(ctx, args.File, args.Symbol, args.MaxLines)
	if err != nil {
		return nil, model.SymbolBodyResponse{}, err
	}
	return nil, resp, nil
}

func (p *Pool) buildContext(ctx context.Context, _ *mcp.CallToolRequest, args buildContextArgs) (*mcp.CallToolResult, model.BuildContextResponse, error) {
	var refreshTTL time.Duration
	if args.RefreshTTLMS > 0 {
		refreshTTL = time.Duration(args.RefreshTTLMS) * time.Millisecond
	}
	idx, release, err := p.getWithTTL(args.Root, args.MaxFileSize, args.IgnoreDirs, args.CacheDir, refreshTTL)
	if err != nil {
		return nil, model.BuildContextResponse{}, err
	}
	defer release()
	if err := applyIndexRefresh(ctx, idx, args.ForceRefresh, args.RefreshPaths); err != nil {
		return nil, model.BuildContextResponse{}, err
	}
	resp, err := idx.BuildContext(ctx, model.BuildContextRequest{
		Root:         args.Root,
		Query:        args.Query,
		Targets:      args.Targets,
		TokenBudget:  args.TokenBudget,
		DetailLevel:  args.DetailLevel,
		MaxFileSize:  args.MaxFileSize,
		IgnoreDirs:   args.IgnoreDirs,
		ChatFiles:    args.ChatFiles,
		ChangedFiles: args.ChangedFiles,
		GitChanged:   args.GitChanged,
	})
	if err != nil {
		return nil, model.BuildContextResponse{}, err
	}
	return nil, resp, nil
}

func (p *Pool) impactAnalysis(ctx context.Context, _ *mcp.CallToolRequest, args impactAnalysisArgs) (*mcp.CallToolResult, model.ImpactAnalysisResponse, error) {
	var refreshTTL time.Duration
	if args.RefreshTTLMS > 0 {
		refreshTTL = time.Duration(args.RefreshTTLMS) * time.Millisecond
	}
	idx, release, err := p.getWithTTL(args.Root, args.MaxFileSize, args.IgnoreDirs, args.CacheDir, refreshTTL)
	if err != nil {
		return nil, model.ImpactAnalysisResponse{}, err
	}
	defer release()
	if err := applyIndexRefresh(ctx, idx, args.ForceRefresh, args.RefreshPaths); err != nil {
		return nil, model.ImpactAnalysisResponse{}, err
	}
	resp, err := idx.ImpactAnalysis(ctx, model.ImpactAnalysisRequest{
		Root:        args.Root,
		Target:      args.Target,
		Hops:        args.Hops,
		TokenBudget: args.TokenBudget,
		MaxFileSize: args.MaxFileSize,
		IgnoreDirs:  args.IgnoreDirs,
	})
	if err != nil {
		return nil, model.ImpactAnalysisResponse{}, err
	}
	return nil, resp, nil
}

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
		Name:        "search_symbols",
		Annotations: readOnlyTool("Search Symbols"),
		Description: "Preferred first tool for locating files/symbols and answering targeted repository questions. Search definition/reference symbols and repo-relative file paths with lexical (default), deterministic vector, or hybrid mode. Natural-language questions are tokenized and meta-instruction words filtered; use a focused query and one call. token_budget defaults to 800; prefer 600-1000; avoid repeated duplicate searches.",
	}, pool.searchSymbols)

	mcp.AddTool(server, &mcp.Tool{
		Name:        "build_context",
		Annotations: readOnlyTool("Build Context"),
		Description: "Preferred for multi-file explanations and implementation questions. Assemble a token-budgeted context package around a query or explicit targets with signature/outline/body detail levels, related symbols, and related tests. Use once with multiple targets when a question spans multiple symbols/files instead of repeated symbol_body calls. Prefer outline or signature detail before body; token_budget defaults to 1400 (prefer 1200-1600).",
	}, pool.buildContext)

	mcp.AddTool(server, &mcp.Tool{
		Name:        "file_outline",
		Annotations: readOnlyTool("File Outline"),
		Description: "Return the definition outline (symbols and line ranges) for one repository file. Use after search_symbols identifies the file; token_budget defaults to 1000; prefer 800-1200.",
	}, pool.fileOutline)

	mcp.AddTool(server, &mcp.Tool{
		Name:        "symbol_body",
		Annotations: readOnlyTool("Symbol Body"),
		Description: "Return the exact definition lines for a symbol in a repository file (Level 2). Use after search_symbols or file_outline identifies the target; max_lines defaults to 120. For multi-symbol questions prefer build_context. Do not pass a nested Class.method name unless file_outline confirms that exact symbol.",
	}, pool.symbolBody)

	mcp.AddTool(server, &mcp.Tool{
		Name:        "neighborhood",
		Annotations: readOnlyTool("Neighborhood"),
		Description: "Return ranked callers, callees, and dependencies for a file or symbol with one or two hops (Level 1). Use after locating a symbol; hops defaults to 1 and token_budget to 1000.",
	}, pool.neighborhood)

	mcp.AddTool(server, &mcp.Tool{
		Name:        "impact_analysis",
		Annotations: readOnlyTool("Impact Analysis"),
		Description: "Return reverse caller impact up to two hops plus related test files within a token budget. Use before changing shared code; token_budget defaults to 1000; prefer 800-1200.",
	}, pool.impactAnalysis)

	mcp.AddTool(server, &mcp.Tool{
		Name:        "generate_repo_map",
		Annotations: readOnlyTool("Generate Repository Map"),
		Description: "Broad repository orientation map (Level 0) for an explicit overview request only. Do NOT use as the first step for targeted questions; prefer search_symbols or build_context. token_limit defaults to 1500; prefer 800-1200.",
	}, pool.generateRepoMap)

	return server
}

func readOnlyTool(title string) *mcp.ToolAnnotations {
	closedWorld := false
	return &mcp.ToolAnnotations{
		Title:          title,
		ReadOnlyHint:   true,
		IdempotentHint: true,
		OpenWorldHint:  &closedWorld,
	}
}

// notifyProgress emits a best-effort progress notification when the client
// supplied a progress token. Failures never affect the tool result.
func notifyProgress(ctx context.Context, req *mcp.CallToolRequest, progress, total float64, message string) {
	if req == nil || req.Session == nil || req.Params == nil {
		return
	}
	token := req.Params.GetProgressToken()
	if token == nil {
		return
	}
	_ = req.Session.NotifyProgress(ctx, &mcp.ProgressNotificationParams{
		ProgressToken: token,
		Progress:      progress,
		Total:         total,
		Message:       message,
	})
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

func intOrDefault(value *int, fallback int) int {
	if value == nil {
		return fallback
	}
	return *value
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

func (p *Pool) generateRepoMap(ctx context.Context, req *mcp.CallToolRequest, args generateRepoMapArgs) (*mcp.CallToolResult, generateRepoMapResult, error) {
	root, err := p.resolveRoot(args.Root)
	if err != nil {
		return nil, generateRepoMapResult{}, err
	}
	if strings.TrimSpace(args.QueryOverrideDir) != "" && !p.allowQueryOverrideDir {
		return nil, generateRepoMapResult{}, errors.New("query_override_dir is not allowed")
	}
	tokenLimit := intOrDefault(args.TokenLimit, 0)
	maxContextWindow := intOrDefault(args.MaxContextWindow, 0)
	if tokenLimit <= 0 && maxContextWindow <= 0 {
		maxContextWindow = DefaultMaxContextWindow
	}

	notifyProgress(ctx, req, 0, 2, "generating repository map")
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
	notifyProgress(ctx, req, 2, 2, "repository map ready")

	result := generateRepoMapResult{
		RenderedMap:  report.RenderedMap,
		TokenCount:   report.TokenCount,
		TokenLimit:   report.TokenLimit,
		Truncated:    report.Truncated,
		Warnings:     report.Warnings,
		ChangedFiles: report.ChangedFiles,
		SkippedFiles: summarizeSkippedFiles(report.Warnings),
	}
	return compactToolResult(formatCompactRepoMap(result), result)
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

func (p *Pool) neighborhood(ctx context.Context, req *mcp.CallToolRequest, args neighborhoodArgs) (*mcp.CallToolResult, model.NeighborhoodResponse, error) {
	notifyProgress(ctx, req, 0, 3, "opening index")
	var refreshTTL time.Duration
	if args.RefreshTTLMS > 0 {
		refreshTTL = time.Duration(args.RefreshTTLMS) * time.Millisecond
	}
	root, idx, release, err := p.openIndex(ctx, args.Root, args.MaxFileSize, args.IgnoreDirs, args.CacheDir, refreshTTL)
	if err != nil {
		return nil, model.NeighborhoodResponse{}, err
	}
	defer release()
	notifyProgress(ctx, req, 1, 3, "index ready")
	if err := applyIndexRefresh(ctx, idx, args.ForceRefresh, args.RefreshPaths); err != nil {
		return nil, model.NeighborhoodResponse{}, err
	}
	notifyProgress(ctx, req, 2, 3, "resolving neighborhood")
	resp, err := idx.NeighborhoodWithRequest(ctx, model.NeighborhoodRequest{
		Root:         root,
		Target:       args.Target,
		Hops:         intOrDefault(args.Hops, DefaultNeighborhoodHops),
		TokenBudget:  intOrDefault(args.TokenBudget, DefaultNeighborhoodTokenBudget),
		ChatFiles:    args.ChatFiles,
		ChangedFiles: args.ChangedFiles,
		GitChanged:   args.GitChanged,
	})
	if err != nil {
		return nil, model.NeighborhoodResponse{}, err
	}
	notifyProgress(ctx, req, 3, 3, "neighborhood ready")
	return compactToolResult(formatCompactNeighborhood(resp), resp)
}

func (p *Pool) searchSymbols(ctx context.Context, req *mcp.CallToolRequest, args searchSymbolsArgs) (*mcp.CallToolResult, model.SearchSymbolsResponse, error) {
	notifyProgress(ctx, req, 0, 3, "opening index")
	var refreshTTL time.Duration
	if args.RefreshTTLMS > 0 {
		refreshTTL = time.Duration(args.RefreshTTLMS) * time.Millisecond
	}
	_, idx, release, err := p.openIndex(ctx, args.Root, args.MaxFileSize, args.IgnoreDirs, args.CacheDir, refreshTTL)
	if err != nil {
		return nil, model.SearchSymbolsResponse{}, err
	}
	defer release()
	notifyProgress(ctx, req, 1, 3, "index ready")
	if err := applyIndexRefresh(ctx, idx, args.ForceRefresh, args.RefreshPaths); err != nil {
		return nil, model.SearchSymbolsResponse{}, err
	}
	notifyProgress(ctx, req, 2, 3, "searching symbols")
	resp, err := idx.SearchSymbolsWithMode(ctx, args.Query, intOrDefault(args.TokenBudget, DefaultSearchTokenBudget), args.IncludeReferences, model.SearchMode(args.Mode))
	if err != nil {
		return nil, model.SearchSymbolsResponse{}, err
	}
	notifyProgress(ctx, req, 3, 3, "search complete")
	return compactToolResult(formatCompactSearchSymbols(resp), resp)
}

func (p *Pool) fileOutline(ctx context.Context, req *mcp.CallToolRequest, args fileOutlineArgs) (*mcp.CallToolResult, model.FileOutlineResponse, error) {
	notifyProgress(ctx, req, 0, 2, "opening index")
	_, idx, release, err := p.openIndex(ctx, args.Root, args.MaxFileSize, nil, "", 0)
	if err != nil {
		return nil, model.FileOutlineResponse{}, err
	}
	defer release()
	notifyProgress(ctx, req, 1, 2, "outlining file")
	resp, err := idx.FileOutline(ctx, args.File, intOrDefault(args.TokenBudget, DefaultOutlineTokenBudget))
	if err != nil {
		return nil, model.FileOutlineResponse{}, err
	}
	notifyProgress(ctx, req, 2, 2, "outline ready")
	return compactToolResult(formatCompactOutline(resp), resp)
}

func (p *Pool) symbolBody(ctx context.Context, req *mcp.CallToolRequest, args symbolBodyArgs) (*mcp.CallToolResult, model.SymbolBodyResponse, error) {
	notifyProgress(ctx, req, 0, 2, "opening index")
	_, idx, release, err := p.openIndex(ctx, args.Root, args.MaxFileSize, nil, "", 0)
	if err != nil {
		return nil, model.SymbolBodyResponse{}, err
	}
	defer release()
	notifyProgress(ctx, req, 1, 2, "loading symbol body")
	resp, err := idx.SymbolBody(ctx, args.File, args.Symbol, intOrDefault(args.MaxLines, DefaultSymbolBodyMaxLines))
	if err != nil {
		return nil, model.SymbolBodyResponse{}, err
	}
	notifyProgress(ctx, req, 2, 2, "symbol body ready")
	return compactToolResult(formatCompactSymbolBody(resp), resp)
}

func (p *Pool) buildContext(ctx context.Context, req *mcp.CallToolRequest, args buildContextArgs) (*mcp.CallToolResult, model.BuildContextResponse, error) {
	notifyProgress(ctx, req, 0, 3, "opening index")
	var refreshTTL time.Duration
	if args.RefreshTTLMS > 0 {
		refreshTTL = time.Duration(args.RefreshTTLMS) * time.Millisecond
	}
	root, idx, release, err := p.openIndex(ctx, args.Root, args.MaxFileSize, args.IgnoreDirs, args.CacheDir, refreshTTL)
	if err != nil {
		return nil, model.BuildContextResponse{}, err
	}
	defer release()
	notifyProgress(ctx, req, 1, 3, "index ready")
	if err := applyIndexRefresh(ctx, idx, args.ForceRefresh, args.RefreshPaths); err != nil {
		return nil, model.BuildContextResponse{}, err
	}
	notifyProgress(ctx, req, 2, 3, "assembling context")
	resp, err := idx.BuildContext(ctx, model.BuildContextRequest{
		Root:         root,
		Query:        args.Query,
		Targets:      args.Targets,
		TokenBudget:  intOrDefault(args.TokenBudget, DefaultContextTokenBudget),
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
	notifyProgress(ctx, req, 3, 3, "context ready")
	return compactToolResult(formatCompactBuildContext(resp), resp)
}

func (p *Pool) impactAnalysis(ctx context.Context, req *mcp.CallToolRequest, args impactAnalysisArgs) (*mcp.CallToolResult, model.ImpactAnalysisResponse, error) {
	notifyProgress(ctx, req, 0, 3, "opening index")
	var refreshTTL time.Duration
	if args.RefreshTTLMS > 0 {
		refreshTTL = time.Duration(args.RefreshTTLMS) * time.Millisecond
	}
	root, idx, release, err := p.openIndex(ctx, args.Root, args.MaxFileSize, args.IgnoreDirs, args.CacheDir, refreshTTL)
	if err != nil {
		return nil, model.ImpactAnalysisResponse{}, err
	}
	defer release()
	notifyProgress(ctx, req, 1, 3, "index ready")
	if err := applyIndexRefresh(ctx, idx, args.ForceRefresh, args.RefreshPaths); err != nil {
		return nil, model.ImpactAnalysisResponse{}, err
	}
	notifyProgress(ctx, req, 2, 3, "analyzing impact")
	resp, err := idx.ImpactAnalysis(ctx, model.ImpactAnalysisRequest{
		Root:        root,
		Target:      args.Target,
		Hops:        args.Hops,
		TokenBudget: intOrDefault(args.TokenBudget, DefaultImpactTokenBudget),
		MaxFileSize: args.MaxFileSize,
		IgnoreDirs:  args.IgnoreDirs,
	})
	if err != nil {
		return nil, model.ImpactAnalysisResponse{}, err
	}
	notifyProgress(ctx, req, 3, 3, "impact ready")
	return compactToolResult(formatCompactImpact(resp), resp)
}

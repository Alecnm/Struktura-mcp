// Command eval measures Struktura library timings, token usage, skipped-file
// stats, and memory for one repository root. It is the baseline harness for
// MCP performance/quality work.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/alecnm/struktura/pkg/model"
	"github.com/alecnm/struktura/pkg/repomap"
)

type options struct {
	root        string
	query       string
	vectorQuery string
	ignoreDirs  []string
	tokenBudget int
	cacheDir    string
	maxFileSize int64
	workers     int
}

type mapMetrics struct {
	DurationMS float64        `json:"duration_ms"`
	TokenCount int            `json:"token_count"`
	TokenLimit int            `json:"token_limit"`
	Truncated  bool           `json:"truncated"`
	Warnings   int            `json:"warnings"`
	Skipped    map[string]int `json:"skipped_files,omitempty"`
}

type indexMetrics struct {
	DurationMS            float64        `json:"duration_ms"`
	FirstSearchMS         float64        `json:"first_search_ms"`
	WarmSearchMS          float64        `json:"warm_search_ms"`
	SearchItems           int            `json:"search_items"`
	SearchTokens          int            `json:"search_tokens"`
	SearchTruncated       bool           `json:"search_truncated"`
	SearchWarnings        int            `json:"search_warnings"`
	VectorMS              float64        `json:"vector_ms,omitempty"`
	VectorItems           int            `json:"vector_items,omitempty"`
	OutlineMS             float64        `json:"outline_ms,omitempty"`
	OutlineItems          int            `json:"outline_items,omitempty"`
	NeighborhoodMS        float64        `json:"neighborhood_ms,omitempty"`
	NeighborhoodItems     int            `json:"neighborhood_items,omitempty"`
	BodyMS                float64        `json:"body_ms,omitempty"`
	BodyLines             int            `json:"body_lines,omitempty"`
	BuildContextMS        float64        `json:"build_context_ms,omitempty"`
	BuildContextTokens    int            `json:"build_context_tokens,omitempty"`
	BuildContextItems     int            `json:"build_context_items,omitempty"`
	BuildContextTruncated bool           `json:"build_context_truncated,omitempty"`
	ImpactMS              float64        `json:"impact_ms,omitempty"`
	ImpactItems           int            `json:"impact_items,omitempty"`
	ImpactRelatedTests    int            `json:"impact_related_tests,omitempty"`
	ImpactTruncated       bool           `json:"impact_truncated,omitempty"`
	Target                string         `json:"target,omitempty"`
	TargetFile            string         `json:"target_file,omitempty"`
	Warnings              int            `json:"warnings"`
	Skipped               map[string]int `json:"skipped_files,omitempty"`
	CacheDir              string         `json:"cache_dir,omitempty"`
}

type report struct {
	Root        string       `json:"root"`
	Query       string       `json:"query"`
	VectorQuery string       `json:"vector_query,omitempty"`
	Map         mapMetrics   `json:"map"`
	Index       indexMetrics `json:"index"`
	RSSKB       int64        `json:"rss_kb"`
	HeapAllocKB int64        `json:"heap_alloc_kb"`
	GoVersion   string       `json:"go_version"`
	GOOS        string       `json:"goos"`
	GOARCH      string       `json:"goarch"`
}

func main() {
	var ignore string
	var corpusDir string
	var gate bool
	var gatesFile string
	var compareBefore string
	var compareAfter string
	var agentCmd string
	var agentLabel string
	var agentTimeout time.Duration
	var agentRuns int
	var opts options
	flag.StringVar(&opts.root, "root", "", "repository root to measure (required unless -corpus is set)")
	flag.StringVar(&corpusDir, "corpus", "", "run the task corpus benchmark from this directory (contains tasks.json)")
	flag.BoolVar(&gate, "gate", false, "evaluate corpus quality and latency gates; exits non-zero on failure (requires -corpus)")
	flag.StringVar(&gatesFile, "gates-file", "", "JSON gate threshold file (default: <corpus>/gates.json when -gate is set)")
	flag.StringVar(&compareBefore, "compare-before", "", "earlier corpus or agent JSON report for Markdown comparison")
	flag.StringVar(&compareAfter, "compare-after", "", "later corpus or agent JSON report for Markdown comparison")
	flag.StringVar(&agentCmd, "agent-cmd", "", "run a live-agent answer eval using this shell command (reads prompt on stdin, prints answer)")
	flag.StringVar(&agentLabel, "agent-label", "agent", "label for -agent-cmd report (for example baseline or mcp)")
	flag.DurationVar(&agentTimeout, "agent-timeout", 2*time.Minute, "per-task timeout for -agent-cmd")
	flag.IntVar(&agentRuns, "agent-runs", 1, "repeated runs per task for -agent-cmd")
	flag.StringVar(&opts.query, "query", "", "lexical search query (default: first source file stem or 'main')")
	flag.StringVar(&opts.vectorQuery, "vector-query", "", "optional vector search query")
	flag.StringVar(&ignore, "ignore", "", "comma-separated ignore dirs")
	flag.IntVar(&opts.tokenBudget, "token-budget", 4096, "token budget for map/search")
	flag.StringVar(&opts.cacheDir, "cache-dir", "", "optional cache dir for persistent parse/snapshot index")
	flag.Int64Var(&opts.maxFileSize, "max-file-size", 0, "optional per-file max bytes (0 default)")
	flag.IntVar(&opts.workers, "workers", 0, "map parsing workers (0 default)")
	flag.Parse()
	if (compareBefore == "") != (compareAfter == "") {
		fmt.Fprintln(os.Stderr, "eval: -compare-before and -compare-after must be set together")
		os.Exit(2)
	}
	if compareBefore != "" {
		out, err := compareReportFiles(compareBefore, compareAfter)
		if err != nil {
			fmt.Fprintf(os.Stderr, "eval: compare: %v\n", err)
			os.Exit(1)
		}
		fmt.Print(out)
		return
	}
	if gate && corpusDir == "" {
		fmt.Fprintln(os.Stderr, "eval: -gate requires -corpus")
		os.Exit(2)
	}

	if agentCmd != "" {
		if corpusDir == "" {
			fmt.Fprintln(os.Stderr, "eval: -corpus is required with -agent-cmd")
			os.Exit(2)
		}
		out, err := runAgentEval(context.Background(), corpusDir, agentCmd, agentLabel, agentTimeout, agentRuns)
		if err != nil {
			fmt.Fprintf(os.Stderr, "eval: %v\n", err)
			os.Exit(1)
		}
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(out); err != nil {
			fmt.Fprintf(os.Stderr, "eval: encode: %v\n", err)
			os.Exit(1)
		}
		return
	}
	if corpusDir != "" {
		out, err := runCorpus(context.Background(), corpusDir)
		if err != nil {
			fmt.Fprintf(os.Stderr, "eval: %v\n", err)
			os.Exit(1)
		}
		if gate {
			gatesPath := gatesFile
			if strings.TrimSpace(gatesPath) == "" {
				gatesPath = filepath.Join(corpusDir, "gates.json")
			}
			cfg, err := loadGateConfig(gatesPath)
			if err != nil {
				fmt.Fprintf(os.Stderr, "eval: load gates: %v\n", err)
				os.Exit(2)
			}
			report := evaluateGates(out, cfg)
			out.Gates = &report
			if !report.Passed {
				for _, result := range report.Results {
					if !result.Passed {
						fmt.Fprintf(os.Stderr, "eval: gate failed: %s actual=%.4f threshold=%.4f (%s)\n", result.Name, result.Actual, result.Threshold, result.Comparison)
					}
				}
			}
			enc := json.NewEncoder(os.Stdout)
			enc.SetIndent("", "  ")
			if err := enc.Encode(out); err != nil {
				fmt.Fprintf(os.Stderr, "eval: encode: %v\n", err)
				os.Exit(1)
			}
			if !report.Passed {
				os.Exit(1)
			}
			return
		}
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(out); err != nil {
			fmt.Fprintf(os.Stderr, "eval: encode: %v\n", err)
			os.Exit(1)
		}
		return
	}
	if strings.TrimSpace(opts.root) == "" {
		fmt.Fprintln(os.Stderr, "eval: -root is required unless -corpus is set")
		os.Exit(2)
	}
	for _, raw := range strings.Split(ignore, ",") {
		if value := strings.TrimSpace(raw); value != "" {
			opts.ignoreDirs = append(opts.ignoreDirs, value)
		}
	}
	if opts.query == "" {
		opts.query = defaultQuery(opts.root)
	}
	out, err := run(context.Background(), opts)
	if err != nil {
		fmt.Fprintf(os.Stderr, "eval: %v\n", err)
		os.Exit(1)
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(out); err != nil {
		fmt.Fprintf(os.Stderr, "eval: encode: %v\n", err)
		os.Exit(1)
	}
}

func defaultQuery(root string) string {
	// Prefer a simple common symbol; callers should pass -query for meaningful
	// evaluation. "Main" works for CLI fixtures, "Target" for tests.
	_ = root
	return "Target"
}

func run(ctx context.Context, opts options) (report, error) {
	root, err := filepath.Abs(opts.root)
	if err != nil {
		return report{}, fmt.Errorf("resolve root: %w", err)
	}

	out := report{
		Root:        root,
		Query:       opts.query,
		VectorQuery: opts.vectorQuery,
		GoVersion:   runtime.Version(),
		GOOS:        runtime.GOOS,
		GOARCH:      runtime.GOARCH,
	}

	mapStart := time.Now()
	_, mapReport, err := repomap.GenerateRepoMap(ctx, repomap.Input{
		Root:        root,
		TokenLimit:  opts.tokenBudget,
		IgnoreDirs:  opts.ignoreDirs,
		CacheDir:    opts.cacheDir,
		MaxFileSize: opts.maxFileSize,
		Workers:     opts.workers,
	})
	if err != nil {
		return report{}, fmt.Errorf("generate_repo_map: %w", err)
	}
	out.Map = mapMetrics{
		DurationMS: msSince(mapStart),
		TokenCount: mapReport.TokenCount,
		TokenLimit: mapReport.TokenLimit,
		Truncated:  mapReport.Truncated,
		Warnings:   len(mapReport.Warnings),
		Skipped:    summarizeSkippedFiles(mapReport.Warnings),
	}

	indexStart := time.Now()
	idx, err := repomap.NewIndex(root, repomap.IndexOptions{
		MaxFileSize: opts.maxFileSize,
		IgnoreDirs:  opts.ignoreDirs,
		CacheDir:    opts.cacheDir,
	})
	if err != nil {
		return report{}, fmt.Errorf("new index: %w", err)
	}
	defer idx.Close()

	firstStart := time.Now()
	first, err := idx.SearchSymbolsWithMode(ctx, opts.query, opts.tokenBudget, false, model.SearchModeLexical)
	if err != nil {
		return report{}, fmt.Errorf("first search: %w", err)
	}
	out.Index = indexMetrics{
		DurationMS:      msSince(indexStart),
		FirstSearchMS:   msSince(firstStart),
		SearchItems:     len(first.Items),
		SearchTokens:    first.TokenCount,
		SearchTruncated: first.Truncated,
		SearchWarnings:  len(first.Warnings),
		Warnings:        len(first.Warnings),
		Skipped:         summarizeSkippedFiles(first.Warnings),
		CacheDir:        opts.cacheDir,
	}

	warmStart := time.Now()
	if _, err := idx.SearchSymbolsWithMode(ctx, opts.query, opts.tokenBudget, false, model.SearchModeLexical); err != nil {
		return report{}, fmt.Errorf("warm search: %w", err)
	}
	out.Index.WarmSearchMS = msSince(warmStart)

	if opts.vectorQuery != "" {
		vectorStart := time.Now()
		vector, err := idx.SearchSymbolsWithMode(ctx, opts.vectorQuery, opts.tokenBudget, false, model.SearchModeVector)
		if err != nil {
			return report{}, fmt.Errorf("vector search: %w", err)
		}
		out.Index.VectorMS = msSince(vectorStart)
		out.Index.VectorItems = len(vector.Items)
	}

	targetSymbol, targetFile := pickTarget(first.Items)
	out.Index.Target = targetSymbol
	out.Index.TargetFile = targetFile
	if targetFile != "" {
		outlineStart := time.Now()
		outline, err := idx.FileOutline(ctx, targetFile, opts.tokenBudget)
		if err != nil {
			return report{}, fmt.Errorf("file outline: %w", err)
		}
		out.Index.OutlineMS = msSince(outlineStart)
		out.Index.OutlineItems = len(outline.Items)
	}
	if targetSymbol != "" {
		neighborhoodStart := time.Now()
		neighborhood, err := idx.Neighborhood(ctx, targetSymbol, 1, opts.tokenBudget)
		if err != nil {
			return report{}, fmt.Errorf("neighborhood: %w", err)
		}
		out.Index.NeighborhoodMS = msSince(neighborhoodStart)
		out.Index.NeighborhoodItems = len(neighborhood.Items)
	}
	if targetFile != "" && targetSymbol != "" {
		bodyStart := time.Now()
		body, err := idx.SymbolBody(ctx, targetFile, targetSymbol, 0)
		if err != nil && !errors.Is(err, context.Canceled) {
			// A search target can be a reference or file match; body may not exist.
			if len(body.Lines) == 0 {
				out.Index.BodyMS = msSince(bodyStart)
			}
		} else if err == nil {
			out.Index.BodyMS = msSince(bodyStart)
			out.Index.BodyLines = len(body.Lines)
		}
	}

	if opts.query != "" {
		contextStart := time.Now()
		contextBudget := opts.tokenBudget / 2
		if contextBudget < 256 {
			contextBudget = opts.tokenBudget
		}
		contextResp, err := idx.BuildContext(ctx, model.BuildContextRequest{
			Root:        root,
			Query:       opts.query,
			TokenBudget: contextBudget,
			DetailLevel: "outline",
		})
		if err != nil {
			return report{}, fmt.Errorf("build_context: %w", err)
		}
		out.Index.BuildContextMS = msSince(contextStart)
		out.Index.BuildContextTokens = contextResp.TokenCount
		out.Index.BuildContextItems = len(contextResp.Items)
		out.Index.BuildContextTruncated = contextResp.Truncated
	}
	if targetSymbol != "" || targetFile != "" {
		impactTarget := targetSymbol
		if impactTarget == "" {
			impactTarget = targetFile
		}
		impactStart := time.Now()
		impactResp, err := idx.ImpactAnalysis(ctx, model.ImpactAnalysisRequest{
			Root:        root,
			Target:      impactTarget,
			Hops:        1,
			TokenBudget: opts.tokenBudget,
		})
		if err != nil {
			return report{}, fmt.Errorf("impact_analysis: %w", err)
		}
		out.Index.ImpactMS = msSince(impactStart)
		out.Index.ImpactItems = len(impactResp.Items)
		out.Index.ImpactRelatedTests = len(impactResp.RelatedTests)
		out.Index.ImpactTruncated = impactResp.Truncated
	}

	out.RSSKB = processRSSKB()
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	out.HeapAllocKB = int64(ms.HeapAlloc / 1024)
	return out, nil
}

func pickTarget(items []model.SearchItem) (symbol, file string) {
	for _, item := range items {
		if item.Kind == model.SearchMatchSymbol && item.TagKind == model.KindDef && item.Symbol != "" && item.File != "" {
			return item.Symbol, item.File
		}
	}
	for _, item := range items {
		if item.File != "" {
			return item.Symbol, item.File
		}
	}
	return "", ""
}

func msSince(start time.Time) float64 {
	return float64(time.Since(start).Microseconds()) / 1000.0
}

func processRSSKB() int64 {
	raw, err := os.ReadFile("/proc/self/statm")
	if err == nil {
		fields := strings.Fields(string(raw))
		if len(fields) >= 2 {
			var pages int64
			if _, err := fmt.Sscanf(fields[1], "%d", &pages); err == nil {
				return pages * int64(os.Getpagesize()) / 1024
			}
		}
	}
	return 0
}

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

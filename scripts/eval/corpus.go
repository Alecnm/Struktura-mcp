package main

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/alecnm/struktura/pkg/discovery"
	"github.com/alecnm/struktura/pkg/model"
	"github.com/alecnm/struktura/pkg/repomap"
	"github.com/alecnm/struktura/pkg/token"
)

type corpusManifest struct {
	Name  string       `json:"name"`
	Root  string       `json:"root,omitempty"`
	Tasks []corpusTask `json:"tasks"`
}

type corpusTask struct {
	ID                   string   `json:"id"`
	Category             string   `json:"category,omitempty"`
	Root                 string   `json:"root,omitempty"`
	Query                string   `json:"query"`
	Targets              []string `json:"targets,omitempty"`
	TokenBudget          int      `json:"token_budget,omitempty"`
	DetailLevel          string   `json:"detail_level,omitempty"`
	ExpectedFiles        []string `json:"expected_files,omitempty"`
	ExpectedSymbols      []string `json:"expected_symbols,omitempty"`
	ImpactTarget         string   `json:"impact_target,omitempty"`
	ExpectedImpactFiles  []string `json:"expected_impact_files,omitempty"`
	ExpectedRelatedTests []string `json:"expected_related_tests,omitempty"`
	AnswerTerms          []string `json:"answer_terms,omitempty"`
}

type corpusTaskResult struct {
	ID      string `json:"id"`
	Query   string `json:"query"`
	Context struct {
		DurationMS   float64 `json:"duration_ms"`
		Tokens       int     `json:"tokens"`
		Items        int     `json:"items"`
		Truncated    bool    `json:"truncated"`
		FileRecall   float64 `json:"file_recall"`
		SymbolRecall float64 `json:"symbol_recall"`
		Passed       bool    `json:"passed"`
	} `json:"build_context"`
	Search struct {
		DurationMS       float64 `json:"duration_ms"`
		Items            int     `json:"items"`
		Tokens           int     `json:"tokens"`
		FileRecall       float64 `json:"file_recall"`
		SymbolRecall     float64 `json:"symbol_recall"`
		FileRecallAt5    float64 `json:"file_recall_at_5"`
		FileRecallAt10   float64 `json:"file_recall_at_10"`
		SymbolRecallAt5  float64 `json:"symbol_recall_at_5"`
		SymbolRecallAt10 float64 `json:"symbol_recall_at_10"`
		FileNDCGAt10     float64 `json:"file_ndcg_at_10"`
		SymbolNDCGAt10   float64 `json:"symbol_ndcg_at_10"`
		Passed           bool    `json:"passed"`
	} `json:"search_symbols"`
	Impact *struct {
		DurationMS float64 `json:"duration_ms"`
		Items      int     `json:"items"`
		FileRecall float64 `json:"impact_recall"`
		TestRecall float64 `json:"test_recall"`
		Passed     bool    `json:"passed"`
	} `json:"impact_analysis,omitempty"`
	Baseline struct {
		DurationMS   float64 `json:"duration_ms"`
		Tokens       int     `json:"tokens"`
		FilesRead    int     `json:"files_read"`
		FileRecall   float64 `json:"file_recall"`
		SymbolRecall float64 `json:"symbol_recall"`
		Passed       bool    `json:"passed"`
	} `json:"baseline_read"`
	TokenReductionPct float64 `json:"token_reduction_pct,omitempty"`
}

type corpusReport struct {
	Name    string `json:"name"`
	Root    string `json:"root"`
	Summary struct {
		Tasks                     int     `json:"tasks"`
		ContextPassed             int     `json:"context_passed"`
		BaselinePassed            int     `json:"baseline_passed"`
		ImpactTasks               int     `json:"impact_tasks"`
		ImpactPassed              int     `json:"impact_passed"`
		ComparableTasks           int     `json:"comparable_tasks"`
		AvgContextTokens          float64 `json:"avg_context_tokens"`
		AvgBaselineTokens         float64 `json:"avg_baseline_tokens"`
		AvgTokenReductionPct      float64 `json:"avg_token_reduction_pct"`
		AvgContextMS              float64 `json:"avg_context_ms"`
		AvgBaselineMS             float64 `json:"avg_baseline_ms"`
		AvgSearchFileRecallAt5    float64 `json:"avg_search_file_recall_at_5"`
		AvgSearchFileRecallAt10   float64 `json:"avg_search_file_recall_at_10"`
		AvgSearchSymbolRecallAt5  float64 `json:"avg_search_symbol_recall_at_5"`
		AvgSearchSymbolRecallAt10 float64 `json:"avg_search_symbol_recall_at_10"`
		AvgSearchFileNDCGAt10     float64 `json:"avg_search_file_ndcg_at_10"`
		AvgSearchSymbolNDCGAt10   float64 `json:"avg_search_symbol_ndcg_at_10"`
		AvgSearchMS               float64 `json:"avg_search_ms"`
		AvgSearchTokens           float64 `json:"avg_search_tokens"`
		MaxTaskContextMS          float64 `json:"max_task_context_ms"`
		MaxTaskSearchMS           float64 `json:"max_task_search_ms"`
		MaxTaskBaselineMS         float64 `json:"max_task_baseline_ms"`
	} `json:"summary"`
	Gates *gateReport        `json:"gates,omitempty"`
	Tasks []corpusTaskResult `json:"tasks"`
}

func loadCorpusManifest(corpusDir string) (corpusManifest, string, error) {
	manifestPath := filepath.Join(corpusDir, "tasks.json")
	raw, err := os.ReadFile(manifestPath)
	if err != nil {
		return corpusManifest{}, "", fmt.Errorf("read corpus manifest: %w", err)
	}
	var manifest corpusManifest
	if err := json.Unmarshal(raw, &manifest); err != nil {
		return corpusManifest{}, "", fmt.Errorf("decode corpus manifest: %w", err)
	}
	root := corpusDir
	if strings.TrimSpace(manifest.Root) != "" {
		expanded := os.ExpandEnv(manifest.Root)
		if strings.TrimSpace(expanded) == "" || expanded == manifest.Root && strings.Contains(manifest.Root, "$") {
			return corpusManifest{}, "", fmt.Errorf("corpus manifest root %q expanded to empty value", manifest.Root)
		}
		if filepath.IsAbs(expanded) {
			root = expanded
		} else {
			root = filepath.Join(corpusDir, expanded)
		}
	}
	root, err = filepath.Abs(root)
	if err != nil {
		return corpusManifest{}, "", fmt.Errorf("resolve corpus root: %w", err)
	}
	if _, statErr := os.Stat(root); statErr != nil {
		return corpusManifest{}, "", fmt.Errorf("stat corpus root %q: %w", root, statErr)
	}
	return manifest, root, nil
}

func taskRootFor(manifestRoot string, task corpusTask) (string, error) {
	taskRoot := manifestRoot
	if strings.TrimSpace(task.Root) != "" {
		expanded := os.ExpandEnv(task.Root)
		if filepath.IsAbs(expanded) {
			taskRoot = expanded
		} else {
			taskRoot = filepath.Join(manifestRoot, expanded)
		}
	}
	return filepath.Abs(taskRoot)
}

func runCorpus(ctx context.Context, corpusDir string) (corpusReport, error) {
	manifest, root, err := loadCorpusManifest(corpusDir)
	if err != nil {
		return corpusReport{}, err
	}

	indexes := make(map[string]*repomap.Index)
	defer func() {
		for _, idx := range indexes {
			idx.Close()
		}
	}()
	getIndex := func(taskRoot string) (*repomap.Index, error) {
		if idx, ok := indexes[taskRoot]; ok {
			return idx, nil
		}
		idx, newErr := repomap.NewIndex(taskRoot, repomap.IndexOptions{})
		if newErr != nil {
			return nil, newErr
		}
		indexes[taskRoot] = idx
		return idx, nil
	}

	tok := token.NewSamplingTokenizer(token.TikTokenizer{}, 4096)
	out := corpusReport{Name: manifest.Name, Root: root, Tasks: make([]corpusTaskResult, 0, len(manifest.Tasks))}

	for _, task := range manifest.Tasks {
		taskRoot, err := taskRootFor(root, task)
		if err != nil {
			return corpusReport{}, fmt.Errorf("task %s root: %w", task.ID, err)
		}
		idx, err := getIndex(taskRoot)
		if err != nil {
			return corpusReport{}, fmt.Errorf("task %s new index: %w", task.ID, err)
		}
		result, err := runCorpusTask(ctx, idx, taskRoot, task, tok)
		if err != nil {
			return corpusReport{}, fmt.Errorf("task %s: %w", task.ID, err)
		}
		out.Tasks = append(out.Tasks, result)
		if result.Context.Passed {
			out.Summary.ContextPassed++
		}
		if result.Baseline.Passed {
			out.Summary.BaselinePassed++
		}
		if result.Impact != nil {
			out.Summary.ImpactTasks++
			if result.Impact.Passed {
				out.Summary.ImpactPassed++
			}
		}
		out.Summary.AvgContextTokens += float64(result.Context.Tokens)
		out.Summary.AvgBaselineTokens += float64(result.Baseline.Tokens)
		if result.Context.Passed && result.Baseline.Passed {
			out.Summary.ComparableTasks++
			out.Summary.AvgTokenReductionPct += result.TokenReductionPct
		}
		out.Summary.AvgContextMS += result.Context.DurationMS
		out.Summary.AvgBaselineMS += result.Baseline.DurationMS
		out.Summary.AvgSearchFileRecallAt5 += result.Search.FileRecallAt5
		out.Summary.AvgSearchFileRecallAt10 += result.Search.FileRecallAt10
		out.Summary.AvgSearchSymbolRecallAt5 += result.Search.SymbolRecallAt5
		out.Summary.AvgSearchSymbolRecallAt10 += result.Search.SymbolRecallAt10
		out.Summary.AvgSearchFileNDCGAt10 += result.Search.FileNDCGAt10
		out.Summary.AvgSearchSymbolNDCGAt10 += result.Search.SymbolNDCGAt10
		out.Summary.AvgSearchMS += result.Search.DurationMS
		out.Summary.AvgSearchTokens += float64(result.Search.Tokens)
		if result.Context.DurationMS > out.Summary.MaxTaskContextMS {
			out.Summary.MaxTaskContextMS = result.Context.DurationMS
		}
		if result.Search.DurationMS > out.Summary.MaxTaskSearchMS {
			out.Summary.MaxTaskSearchMS = result.Search.DurationMS
		}
		if result.Baseline.DurationMS > out.Summary.MaxTaskBaselineMS {
			out.Summary.MaxTaskBaselineMS = result.Baseline.DurationMS
		}
	}
	out.Summary.Tasks = len(out.Tasks)
	if out.Summary.Tasks > 0 {
		n := float64(out.Summary.Tasks)
		out.Summary.AvgContextTokens /= n
		out.Summary.AvgBaselineTokens /= n
		if out.Summary.ComparableTasks > 0 {
			out.Summary.AvgTokenReductionPct /= float64(out.Summary.ComparableTasks)
		}
		out.Summary.AvgContextMS /= n
		out.Summary.AvgBaselineMS /= n
		out.Summary.AvgSearchFileRecallAt5 /= n
		out.Summary.AvgSearchFileRecallAt10 /= n
		out.Summary.AvgSearchSymbolRecallAt5 /= n
		out.Summary.AvgSearchSymbolRecallAt10 /= n
		out.Summary.AvgSearchFileNDCGAt10 /= n
		out.Summary.AvgSearchSymbolNDCGAt10 /= n
		out.Summary.AvgSearchMS /= n
		out.Summary.AvgSearchTokens /= n
	}
	return out, nil
}

func runCorpusTask(
	ctx context.Context,
	idx *repomap.Index,
	root string,
	task corpusTask,
	tok token.Tokenizer,
) (corpusTaskResult, error) {
	budget := task.TokenBudget
	if budget <= 0 {
		budget = 700
	}
	out := corpusTaskResult{ID: task.ID, Query: task.Query}

	start := time.Now()
	contextResp, err := idx.BuildContext(ctx, model.BuildContextRequest{
		Root:        root,
		Query:       task.Query,
		Targets:     task.Targets,
		TokenBudget: budget,
		DetailLevel: task.DetailLevel,
	})
	if err != nil {
		return corpusTaskResult{}, fmt.Errorf("build_context: %w", err)
	}
	out.Context.DurationMS = msSince(start)
	out.Context.Tokens = contextResp.TokenCount
	out.Context.Items = len(contextResp.Items)
	out.Context.Truncated = contextResp.Truncated
	out.Context.FileRecall, out.Context.SymbolRecall = contextEvidenceRecall(
		contextResp.Items, task.ExpectedFiles, task.ExpectedSymbols,
	)
	out.Context.Passed = out.Context.FileRecall >= 1 && out.Context.SymbolRecall >= 1

	start = time.Now()
	searchBudget := budget * 2
	if searchBudget < 4096 {
		searchBudget = 4096
	}
	searchResp, err := idx.SearchSymbolsWithMode(ctx, task.Query, searchBudget, false, model.SearchModeLexical)
	if err != nil {
		return corpusTaskResult{}, fmt.Errorf("search_symbols: %w", err)
	}
	out.Search.DurationMS = msSince(start)
	out.Search.Items = len(searchResp.Items)
	out.Search.Tokens = searchResp.TokenCount
	out.Search.FileRecall, out.Search.SymbolRecall = searchEvidenceRecall(
		searchResp.Items, task.ExpectedFiles, task.ExpectedSymbols,
	)
	out.Search.FileRecallAt5 = recallAtK(task.ExpectedFiles, uniqueSearchFiles(searchResp.Items), 5)
	out.Search.FileRecallAt10 = recallAtK(task.ExpectedFiles, uniqueSearchFiles(searchResp.Items), 10)
	out.Search.SymbolRecallAt5 = recallAtK(task.ExpectedSymbols, uniqueSearchSymbols(searchResp.Items), 5)
	out.Search.SymbolRecallAt10 = recallAtK(task.ExpectedSymbols, uniqueSearchSymbols(searchResp.Items), 10)
	out.Search.FileNDCGAt10 = ndcgAtK(task.ExpectedFiles, uniqueSearchFiles(searchResp.Items), 10)
	out.Search.SymbolNDCGAt10 = ndcgAtK(task.ExpectedSymbols, uniqueSearchSymbols(searchResp.Items), 10)
	out.Search.Passed = out.Search.FileRecall >= 1 && out.Search.SymbolRecall >= 1

	if task.ImpactTarget != "" {
		start = time.Now()
		impactResp, err := idx.ImpactAnalysis(ctx, model.ImpactAnalysisRequest{
			Root:        root,
			Target:      task.ImpactTarget,
			Hops:        1,
			TokenBudget: 1000,
		})
		if err != nil {
			return corpusTaskResult{}, fmt.Errorf("impact_analysis: %w", err)
		}
		impact := &struct {
			DurationMS float64 `json:"duration_ms"`
			Items      int     `json:"items"`
			FileRecall float64 `json:"impact_recall"`
			TestRecall float64 `json:"test_recall"`
			Passed     bool    `json:"passed"`
		}{
			DurationMS: msSince(start),
			Items:      len(impactResp.Items),
		}
		impactFileRecall := ratioContained(task.ExpectedImpactFiles, itemFiles(impactResp.Items))
		impactTestRecall := ratioContained(task.ExpectedRelatedTests, impactResp.RelatedTests)
		impact.FileRecall = impactFileRecall
		impact.TestRecall = impactTestRecall
		impact.Passed = impactFileRecall >= 1 && impactTestRecall >= 1
		out.Impact = impact
	}

	start = time.Now()
	baseline := runBaselineRead(root, task, budget, tok)
	out.Baseline.DurationMS = msSince(start)
	out.Baseline.Tokens = baseline.tokens
	out.Baseline.FilesRead = baseline.filesRead
	out.Baseline.FileRecall = baseline.fileRecall
	out.Baseline.SymbolRecall = baseline.symbolRecall
	out.Baseline.Passed = baseline.fileRecall >= 1 && baseline.symbolRecall >= 1
	if out.Context.Passed && out.Baseline.Passed && out.Baseline.Tokens > 0 {
		out.TokenReductionPct = 100 * (1 - float64(out.Context.Tokens)/float64(out.Baseline.Tokens))
	}
	return out, nil
}

func contextEvidenceRecall(items []model.ContextItem, expectedFiles, expectedSymbols []string) (float64, float64) {
	seenFiles := make(map[string]struct{})
	seenSymbols := make(map[string]struct{})
	texts := make([]string, 0, len(items))
	for _, item := range items {
		seenFiles[filepath.ToSlash(item.File)] = struct{}{}
		if item.Symbol != "" {
			seenSymbols[item.Symbol] = struct{}{}
		}
		texts = append(texts, item.Text)
		for _, field := range strings.FieldsFunc(item.Text, func(r rune) bool {
			return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '_'
		}) {
			seenSymbols[field] = struct{}{}
		}
	}
	matchedSymbols := 0
	for _, symbol := range expectedSymbols {
		if _, ok := seenSymbols[symbol]; ok {
			matchedSymbols++
			continue
		}
		// Section headings and qualified keys can contain spaces or punctuation
		// that are not single identifier tokens; accept a verbatim text match
		// when the symbol is not a plain identifier.
		if strings.ContainsAny(symbol, " .:/-") {
			for _, text := range texts {
				if strings.Contains(text, symbol) {
					matchedSymbols++
					break
				}
			}
		}
	}
	symbolRecall := 1.0
	if len(expectedSymbols) > 0 {
		symbolRecall = float64(matchedSymbols) / float64(len(expectedSymbols))
	}
	return ratioContained(expectedFiles, mapKeys(seenFiles)), symbolRecall
}

func searchEvidenceRecall(items []model.SearchItem, expectedFiles, expectedSymbols []string) (float64, float64) {
	files := make([]string, 0)
	symbols := make([]string, 0)
	for _, item := range items {
		if item.File != "" {
			files = append(files, filepath.ToSlash(item.File))
		}
		if item.Symbol != "" {
			symbols = append(symbols, item.Symbol)
		}
	}
	return ratioContained(expectedFiles, dedupe(files)), ratioContained(expectedSymbols, dedupe(symbols))
}

func uniqueSearchFiles(items []model.SearchItem) []string {
	seen := make(map[string]struct{}, len(items))
	out := make([]string, 0, len(items))
	for _, item := range items {
		if item.File == "" {
			continue
		}
		file := filepath.ToSlash(item.File)
		if _, ok := seen[file]; ok {
			continue
		}
		seen[file] = struct{}{}
		out = append(out, file)
	}
	return out
}

func uniqueSearchSymbols(items []model.SearchItem) []string {
	seen := make(map[string]struct{}, len(items))
	out := make([]string, 0, len(items))
	for _, item := range items {
		if item.Kind != model.SearchMatchSymbol || item.Symbol == "" {
			continue
		}
		if _, ok := seen[item.Symbol]; ok {
			continue
		}
		seen[item.Symbol] = struct{}{}
		out = append(out, item.Symbol)
	}
	return out
}

func recallAtK(expected, ranked []string, k int) float64 {
	if len(expected) == 0 {
		return 1
	}
	if k <= 0 {
		return 0
	}
	if len(ranked) > k {
		ranked = ranked[:k]
	}
	seen := make(map[string]struct{}, len(ranked))
	for _, value := range ranked {
		seen[filepath.ToSlash(value)] = struct{}{}
	}
	matched := 0
	for _, want := range expected {
		if _, ok := seen[filepath.ToSlash(want)]; ok {
			matched++
		}
	}
	return float64(matched) / float64(len(expected))
}

func ndcgAtK(expected, ranked []string, k int) float64 {
	if len(expected) == 0 {
		return 1
	}
	if k <= 0 || len(ranked) == 0 {
		return 0
	}
	if len(ranked) > k {
		ranked = ranked[:k]
	}
	relevant := make(map[string]struct{}, len(expected))
	for _, value := range expected {
		relevant[filepath.ToSlash(value)] = struct{}{}
	}
	dcg := 0.0
	for i, value := range ranked {
		if _, ok := relevant[filepath.ToSlash(value)]; ok {
			dcg += 1.0 / math.Log2(float64(i+2))
		}
	}
	idealCount := len(expected)
	if idealCount > k {
		idealCount = k
	}
	idcg := 0.0
	for i := 0; i < idealCount; i++ {
		idcg += 1.0 / math.Log2(float64(i+2))
	}
	if idcg == 0 {
		return 0
	}
	return dcg / idcg
}

func itemFiles(items []model.ImpactItem) []string {
	files := make([]string, 0, len(items))
	for _, item := range items {
		files = append(files, filepath.ToSlash(item.File))
	}
	return files
}

func ratioContained(expected, actual []string) float64 {
	if len(expected) == 0 {
		return 1
	}
	actualSet := make(map[string]struct{}, len(actual))
	for _, value := range actual {
		actualSet[filepath.ToSlash(value)] = struct{}{}
		actualSet[value] = struct{}{}
	}
	matched := 0
	for _, want := range expected {
		if _, ok := actualSet[filepath.ToSlash(want)]; ok {
			matched++
			continue
		}
		if _, ok := actualSet[want]; ok {
			matched++
		}
	}
	return float64(matched) / float64(len(expected))
}

func mapKeys(m map[string]struct{}) []string {
	out := make([]string, 0, len(m))
	for key := range m {
		out = append(out, key)
	}
	return out
}

func dedupe(values []string) []string {
	seen := make(map[string]struct{}, len(values))
	out := make([]string, 0, len(values))
	for _, value := range values {
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		out = append(out, value)
	}
	return out
}

type baselineResult struct {
	tokens       int
	filesRead    int
	fileRecall   float64
	symbolRecall float64
}

// runBaselineRead simulates an agent using literal search + full-file reads:
// rank files by literal query-term hits, then read whole files until the same
// token budget is exhausted.
func runBaselineRead(root string, task corpusTask, budget int, tok token.Tokenizer) baselineResult {
	result, err := discovery.DiscoverWithOptions(root, discovery.Options{})
	if err != nil {
		return baselineResult{}
	}
	terms := baselineTerms(task.Query)
	candidates := make([]string, 0, len(result.Files))
	scores := make(map[string]int)
	for _, file := range result.Files {
		raw, readErr := os.ReadFile(file.AbsolutePath)
		if readErr != nil {
			continue
		}
		lower := strings.ToLower(string(raw))
		score := 0
		for _, term := range terms {
			if strings.Contains(lower, term) {
				score++
			}
		}
		if score == 0 && len(terms) > 0 {
			continue
		}
		candidates = append(candidates, file.RelativePath)
		scores[file.RelativePath] = score
	}
	slices.SortStableFunc(candidates, func(a, b string) int {
		if scores[a] != scores[b] {
			if scores[a] > scores[b] {
				return -1
			}
			return 1
		}
		return strings.Compare(a, b)
	})

	var readFiles strings.Builder
	tokensUsed := 0
	filesRead := 0
	for _, rel := range candidates {
		raw, readErr := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if readErr != nil {
			continue
		}
		text := string(raw)
		count, countErr := tok.CountTokens(text)
		if countErr != nil || count > budget-tokensUsed {
			continue
		}
		readFiles.WriteString(text)
		readFiles.WriteByte('\n')
		tokensUsed += count
		filesRead++
		if tokensUsed >= budget {
			break
		}
	}

	seenFiles := make([]string, 0, filesRead)
	seenSymbols := make([]string, 0)
	for _, rel := range candidates {
		raw, readErr := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if readErr != nil {
			continue
		}
		if strings.Contains(readFiles.String(), string(raw)) {
			seenFiles = append(seenFiles, rel)
		}
	}
	lowerRead := strings.ToLower(readFiles.String())
	for _, symbol := range task.ExpectedSymbols {
		if strings.Contains(lowerRead, strings.ToLower(symbol)) {
			seenSymbols = append(seenSymbols, symbol)
		}
	}
	fileRecall := ratioContained(task.ExpectedFiles, seenFiles)
	symbolRecall := 1.0
	if len(task.ExpectedSymbols) > 0 {
		symbolRecall = float64(len(seenSymbols)) / float64(len(task.ExpectedSymbols))
	}
	return baselineResult{
		tokens:       tokensUsed,
		filesRead:    filesRead,
		fileRecall:   fileRecall,
		symbolRecall: symbolRecall,
	}
}

func baselineTerms(query string) []string {
	fields := strings.Fields(strings.ToLower(query))
	terms := make([]string, 0, len(fields))
	for _, field := range fields {
		field = strings.Trim(field, ".,:;()[]{}\"'`")
		if field != "" {
			terms = append(terms, field)
		}
	}
	return terms
}

package main

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"strings"
)

type compareCorpusSummary struct {
	Tasks                     int     `json:"tasks"`
	ContextPassed             int     `json:"context_passed"`
	ImpactTasks               int     `json:"impact_tasks"`
	ImpactPassed              int     `json:"impact_passed"`
	AvgContextTokens          float64 `json:"avg_context_tokens"`
	AvgBaselineTokens         float64 `json:"avg_baseline_tokens"`
	AvgSearchFileRecallAt5    float64 `json:"avg_search_file_recall_at_5"`
	AvgSearchFileRecallAt10   float64 `json:"avg_search_file_recall_at_10"`
	AvgSearchSymbolRecallAt5  float64 `json:"avg_search_symbol_recall_at_5"`
	AvgSearchSymbolRecallAt10 float64 `json:"avg_search_symbol_recall_at_10"`
	AvgSearchFileNDCGAt10     float64 `json:"avg_search_file_ndcg_at_10"`
	AvgSearchSymbolNDCGAt10   float64 `json:"avg_search_symbol_ndcg_at_10"`
	AvgContextMS              float64 `json:"avg_context_ms"`
	AvgSearchMS               float64 `json:"avg_search_ms"`
	AvgBaselineMS             float64 `json:"avg_baseline_ms"`
}

type compareAgentSummary struct {
	Tasks             int     `json:"tasks"`
	Runs              int     `json:"runs"`
	Passed            int     `json:"passed"`
	PassRate          float64 `json:"pass_rate"`
	AvgTokens         float64 `json:"avg_tokens"`
	AvgProviderTokens float64 `json:"avg_provider_tokens"`
	AvgCostUSD        float64 `json:"avg_cost_usd"`
	AvgDurationMS     float64 `json:"avg_duration_ms"`
	AvgToolCalls      float64 `json:"avg_tool_calls"`
}

type compareMetric struct {
	Name   string
	Before float64
	After  float64
	Format string // "float" or "int"
	Better string // "higher", "lower", or "neutral"
}

func loadComparisonReport(path string) (string, string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", "", fmt.Errorf("read %q: %w", path, err)
	}
	var probe struct {
		Label   string                     `json:"label"`
		Summary map[string]json.RawMessage `json:"summary"`
	}
	if err := json.Unmarshal(raw, &probe); err != nil {
		return "", "", fmt.Errorf("decode %q: %w", path, err)
	}
	if _, ok := probe.Summary["runs"]; ok {
		_, err := decodeAgentPath(raw)
		if err != nil {
			return "", "", fmt.Errorf("decode agent report %q: %w", path, err)
		}
		return "agent", string(raw), nil
	}
	if _, err := decodeCorpusPath(raw); err != nil {
		return "", "", fmt.Errorf("decode corpus report %q: %w", path, err)
	}
	return "corpus", string(raw), nil
}

func decodeCorpusPath(raw []byte) (corpusReport, error) {
	var report corpusReport
	if err := json.Unmarshal(raw, &report); err != nil {
		return corpusReport{}, err
	}
	return report, nil
}

func decodeAgentPath(raw []byte) (agentEvalReport, error) {
	var report agentEvalReport
	if err := json.Unmarshal(raw, &report); err != nil {
		return agentEvalReport{}, err
	}
	return report, nil
}

func compareReportFiles(beforePath, afterPath string) (string, error) {
	beforeKind, beforeRaw, err := loadComparisonReport(beforePath)
	if err != nil {
		return "", err
	}
	afterKind, afterRaw, err := loadComparisonReport(afterPath)
	if err != nil {
		return "", err
	}
	if beforeKind != afterKind {
		return "", fmt.Errorf("cannot compare %s report with %s report", beforeKind, afterKind)
	}
	if beforeKind == "agent" {
		before, _ := decodeAgentPath([]byte(beforeRaw))
		after, _ := decodeAgentPath([]byte(afterRaw))
		return formatAgentComparison(before, after), nil
	}
	before, _ := decodeCorpusPath([]byte(beforeRaw))
	after, _ := decodeCorpusPath([]byte(afterRaw))
	return formatCorpusComparison(before, after), nil
}

func formatCorpusComparison(before, after corpusReport) string {
	beforePassRate, afterPassRate := 0.0, 0.0
	if before.Summary.Tasks > 0 {
		beforePassRate = float64(before.Summary.ContextPassed) / float64(before.Summary.Tasks)
	}
	if after.Summary.Tasks > 0 {
		afterPassRate = float64(after.Summary.ContextPassed) / float64(after.Summary.Tasks)
	}
	metrics := []compareMetric{
		{"context_pass_rate", beforePassRate, afterPassRate, "float", "higher"},
		{"avg_search_file_recall_at_5", before.Summary.AvgSearchFileRecallAt5, after.Summary.AvgSearchFileRecallAt5, "float", "higher"},
		{"avg_search_file_recall_at_10", before.Summary.AvgSearchFileRecallAt10, after.Summary.AvgSearchFileRecallAt10, "float", "higher"},
		{"avg_search_file_ndcg_at_10", before.Summary.AvgSearchFileNDCGAt10, after.Summary.AvgSearchFileNDCGAt10, "float", "higher"},
		{"avg_search_symbol_recall_at_5", before.Summary.AvgSearchSymbolRecallAt5, after.Summary.AvgSearchSymbolRecallAt5, "float", "higher"},
		{"avg_search_symbol_recall_at_10", before.Summary.AvgSearchSymbolRecallAt10, after.Summary.AvgSearchSymbolRecallAt10, "float", "higher"},
		{"avg_search_symbol_ndcg_at_10", before.Summary.AvgSearchSymbolNDCGAt10, after.Summary.AvgSearchSymbolNDCGAt10, "float", "higher"},
		{"avg_context_tokens", before.Summary.AvgContextTokens, after.Summary.AvgContextTokens, "float", "lower"},
		{"avg_search_tokens", before.Summary.AvgSearchTokens, after.Summary.AvgSearchTokens, "float", "lower"},
		{"avg_context_ms", before.Summary.AvgContextMS, after.Summary.AvgContextMS, "float", "lower"},
		{"avg_search_ms", before.Summary.AvgSearchMS, after.Summary.AvgSearchMS, "float", "lower"},
		{"avg_baseline_ms", before.Summary.AvgBaselineMS, after.Summary.AvgBaselineMS, "float", "lower"},
	}
	var b strings.Builder
	b.WriteString("# Corpus Retrieval Comparison\n\n")
	b.WriteString("| Metric | Before | After | Delta |\n|---|---:|---:|---:|\n")
	for _, metric := range metrics {
		fmt.Fprintf(&b, "| `%s` | %.4f | %.4f | %s |\n", metric.Name, metric.Before, metric.After, formatDelta(metric.Before, metric.After))
	}
	b.WriteString("\n## Per-task ranking deltas\n\n")
	b.WriteString("| Task | Changed metrics |\n|---|---|\n")
	beforeTasks := make(map[string]corpusTaskResult, len(before.Tasks))
	for _, task := range before.Tasks {
		beforeTasks[task.ID] = task
	}
	for _, task := range after.Tasks {
		old, ok := beforeTasks[task.ID]
		if !ok {
			fmt.Fprintf(&b, "| `%s` | added |\n", task.ID)
			continue
		}
		var changes []string
		appendChange := func(name string, beforeVal, afterVal float64) {
			if math.Abs(beforeVal-afterVal) > 1e-9 {
				changes = append(changes, fmt.Sprintf("%s %.3f->%.3f", name, beforeVal, afterVal))
			}
		}
		appendChange("ctx_tokens", float64(old.Context.Tokens), float64(task.Context.Tokens))
		appendChange("ctx_file_recall", old.Context.FileRecall, task.Context.FileRecall)
		appendChange("ctx_symbol_recall", old.Context.SymbolRecall, task.Context.SymbolRecall)
		appendChange("file_recall@5", old.Search.FileRecallAt5, task.Search.FileRecallAt5)
		appendChange("file_recall@10", old.Search.FileRecallAt10, task.Search.FileRecallAt10)
		appendChange("symbol_recall@5", old.Search.SymbolRecallAt5, task.Search.SymbolRecallAt5)
		appendChange("symbol_recall@10", old.Search.SymbolRecallAt10, task.Search.SymbolRecallAt10)
		appendChange("file_ndcg@10", old.Search.FileNDCGAt10, task.Search.FileNDCGAt10)
		appendChange("symbol_ndcg@10", old.Search.SymbolNDCGAt10, task.Search.SymbolNDCGAt10)
		if len(changes) > 0 {
			fmt.Fprintf(&b, "| `%s` | %s |\n", task.ID, strings.Join(changes, "; "))
		}
	}
	return b.String()
}

func formatAgentComparison(before, after agentEvalReport) string {
	metrics := []compareMetric{
		{"pass_rate", before.Summary.PassRate, after.Summary.PassRate, "float", "higher"},
		{"avg_tokens", before.Summary.AvgTokens, after.Summary.AvgTokens, "float", "lower"},
		{"avg_provider_tokens", before.Summary.AvgProviderTokens, after.Summary.AvgProviderTokens, "float", "lower"},
		{"avg_cost_usd", before.Summary.AvgCostUSD, after.Summary.AvgCostUSD, "float", "lower"},
		{"avg_duration_ms", before.Summary.AvgDurationMS, after.Summary.AvgDurationMS, "float", "lower"},
		{"avg_tool_calls", before.Summary.AvgToolCalls, after.Summary.AvgToolCalls, "float", "lower"},
	}
	var b strings.Builder
	b.WriteString("# Agent Evaluation Comparison\n\n")
	fmt.Fprintf(&b, "Before label: `%s`; after label: `%s`.\n\n", before.Label, after.Label)
	b.WriteString("| Metric | Before | After | Delta |\n|---|---:|---:|---:|\n")
	for _, metric := range metrics {
		fmt.Fprintf(&b, "| `%s` | %.4f | %.4f | %s |\n", metric.Name, metric.Before, metric.After, formatDelta(metric.Before, metric.After))
	}
	b.WriteString("\n## Per-task deltas\n\n")
	b.WriteString("| Task | Passed | Provider tokens | Cost USD | Duration ms |\n|---|---:|---:|---:|---:|\n")
	beforeTasks := make(map[string]agentTaskResult, len(before.Tasks))
	for _, task := range before.Tasks {
		beforeTasks[task.ID] = task
	}
	for _, task := range after.Tasks {
		old, ok := beforeTasks[task.ID]
		if !ok {
			fmt.Fprintf(&b, "| `%s` | added | | | |\n", task.ID)
			continue
		}
		if old.PassedRuns == task.PassedRuns && math.Abs(old.AvgProviderTok-task.AvgProviderTok) < 0.5 &&
			math.Abs(old.AvgCostUSD-task.AvgCostUSD) < 1e-6 && math.Abs(old.AvgDurationMS-task.AvgDurationMS) < 1 {
			continue
		}
		fmt.Fprintf(&b, "| `%s` | %d/%d -> %d/%d | %.0f -> %.0f | %.4f -> %.4f | %.0f -> %.0f |\n",
			task.ID, old.PassedRuns, old.Runs, task.PassedRuns, task.Runs,
			old.AvgProviderTok, task.AvgProviderTok, old.AvgCostUSD, task.AvgCostUSD, old.AvgDurationMS, task.AvgDurationMS)
	}
	return b.String()
}

func formatDelta(before, after float64) string {
	delta := after - before
	if math.Abs(delta) < 1e-9 {
		return "0"
	}
	if math.Abs(before) < 1e-9 {
		return fmt.Sprintf("%+.4f", delta)
	}
	return fmt.Sprintf("%+.4f (%+.1f%%)", delta, 100*delta/before)
}

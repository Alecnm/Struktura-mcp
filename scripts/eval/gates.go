package main

import (
	"encoding/json"
	"fmt"
	"os"
)

// gateConfig controls corpus quality and performance budgets. Zero values
// disable an individual gate; non-zero values are enforced.
type gateConfig struct {
	MinContextPassRate           float64 `json:"min_context_pass_rate"`
	MinImpactPassRate            float64 `json:"min_impact_pass_rate"`
	MinAvgSearchFileRecallAt5    float64 `json:"min_avg_search_file_recall_at_5"`
	MinAvgSearchFileRecallAt10   float64 `json:"min_avg_search_file_recall_at_10"`
	MinAvgSearchSymbolRecallAt5  float64 `json:"min_avg_search_symbol_recall_at_5"`
	MinAvgSearchSymbolRecallAt10 float64 `json:"min_avg_search_symbol_recall_at_10"`
	MinAvgSearchFileNDCGAt10     float64 `json:"min_avg_search_file_ndcg_at_10"`
	MinAvgSearchSymbolNDCGAt10   float64 `json:"min_avg_search_symbol_ndcg_at_10"`
	MaxAvgContextTokens          float64 `json:"max_avg_context_tokens"`
	MaxAvgSearchTokens           float64 `json:"max_avg_search_tokens"`
	MaxAvgContextToBaselineRatio float64 `json:"max_avg_context_to_baseline_ratio"`
	MaxAvgContextMS              float64 `json:"max_avg_context_ms"`
	MaxAvgSearchMS               float64 `json:"max_avg_search_ms"`
	MaxAvgBaselineMS             float64 `json:"max_avg_baseline_ms"`
	MaxTaskContextMS             float64 `json:"max_task_context_ms"`
	MaxTaskSearchMS              float64 `json:"max_task_search_ms"`
	MaxTaskBaselineMS            float64 `json:"max_task_baseline_ms"`
}

type gateResult struct {
	Name       string  `json:"name"`
	Actual     float64 `json:"actual"`
	Threshold  float64 `json:"threshold"`
	Comparison string  `json:"comparison"`
	Passed     bool    `json:"passed"`
}

type gateReport struct {
	Passed  bool         `json:"passed"`
	Results []gateResult `json:"results"`
}

func loadGateConfig(path string) (gateConfig, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return gateConfig{}, fmt.Errorf("read gates file %q: %w", path, err)
	}
	var cfg gateConfig
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return gateConfig{}, fmt.Errorf("decode gates file %q: %w", path, err)
	}
	return cfg, nil
}

func evaluateGates(report corpusReport, cfg gateConfig) gateReport {
	out := gateReport{Passed: true, Results: make([]gateResult, 0, 17)}
	add := func(name string, actual, threshold float64, comparison string, passed bool) {
		out.Results = append(out.Results, gateResult{
			Name:       name,
			Actual:     actual,
			Threshold:  threshold,
			Comparison: comparison,
			Passed:     passed,
		})
		if !passed {
			out.Passed = false
		}
	}
	minGate := func(name string, actual, threshold float64) {
		if threshold <= 0 {
			return
		}
		add(name, actual, threshold, ">=", actual >= threshold)
	}
	maxGate := func(name string, actual, threshold float64) {
		if threshold <= 0 {
			return
		}
		add(name, actual, threshold, "<=", actual <= threshold)
	}

	tasks := float64(report.Summary.Tasks)
	contextPassRate := 0.0
	if tasks > 0 {
		contextPassRate = float64(report.Summary.ContextPassed) / tasks
	}
	impactPassRate := 0.0
	if report.Summary.ImpactTasks > 0 {
		impactPassRate = float64(report.Summary.ImpactPassed) / float64(report.Summary.ImpactTasks)
	}
	ratio := 0.0
	if report.Summary.AvgBaselineTokens > 0 {
		ratio = report.Summary.AvgContextTokens / report.Summary.AvgBaselineTokens
	}

	minGate("context_pass_rate", contextPassRate, cfg.MinContextPassRate)
	minGate("impact_pass_rate", impactPassRate, cfg.MinImpactPassRate)
	minGate("avg_search_file_recall_at_5", report.Summary.AvgSearchFileRecallAt5, cfg.MinAvgSearchFileRecallAt5)
	minGate("avg_search_file_recall_at_10", report.Summary.AvgSearchFileRecallAt10, cfg.MinAvgSearchFileRecallAt10)
	minGate("avg_search_symbol_recall_at_5", report.Summary.AvgSearchSymbolRecallAt5, cfg.MinAvgSearchSymbolRecallAt5)
	minGate("avg_search_symbol_recall_at_10", report.Summary.AvgSearchSymbolRecallAt10, cfg.MinAvgSearchSymbolRecallAt10)
	minGate("avg_search_file_ndcg_at_10", report.Summary.AvgSearchFileNDCGAt10, cfg.MinAvgSearchFileNDCGAt10)
	minGate("avg_search_symbol_ndcg_at_10", report.Summary.AvgSearchSymbolNDCGAt10, cfg.MinAvgSearchSymbolNDCGAt10)
	maxGate("avg_context_tokens", report.Summary.AvgContextTokens, cfg.MaxAvgContextTokens)
	maxGate("avg_search_tokens", report.Summary.AvgSearchTokens, cfg.MaxAvgSearchTokens)
	maxGate("avg_context_to_baseline_ratio", ratio, cfg.MaxAvgContextToBaselineRatio)
	maxGate("avg_context_ms", report.Summary.AvgContextMS, cfg.MaxAvgContextMS)
	maxGate("avg_search_ms", report.Summary.AvgSearchMS, cfg.MaxAvgSearchMS)
	maxGate("avg_baseline_ms", report.Summary.AvgBaselineMS, cfg.MaxAvgBaselineMS)
	maxGate("max_task_context_ms", report.Summary.MaxTaskContextMS, cfg.MaxTaskContextMS)
	maxGate("max_task_search_ms", report.Summary.MaxTaskSearchMS, cfg.MaxTaskSearchMS)
	maxGate("max_task_baseline_ms", report.Summary.MaxTaskBaselineMS, cfg.MaxTaskBaselineMS)
	return out
}

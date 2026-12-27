package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCompareReportFilesCorpusAndAgent(t *testing.T) {
	t.Parallel()

	report, err := runCorpus(context.Background(), "testdata/corpus")
	if err != nil {
		t.Fatalf("runCorpus: %v", err)
	}
	after := report
	after.Tasks = append([]corpusTaskResult(nil), report.Tasks...)
	old := after.Tasks[0].Search.FileRecallAt5
	after.Tasks[0].Search.FileRecallAt5 = old
	after.Summary.AvgSearchFileRecallAt5 = report.Summary.AvgSearchFileRecallAt5

	dir := t.TempDir()
	beforePath := filepath.Join(dir, "before.json")
	afterPath := filepath.Join(dir, "after.json")
	writeReport := func(path string, value any) {
		t.Helper()
		raw, err := jsonMarshalIndent(value)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, raw, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	writeReport(beforePath, report)
	writeReport(afterPath, after)
	markdown, err := compareReportFiles(beforePath, afterPath)
	if err != nil {
		t.Fatalf("compareReportFiles: %v", err)
	}
	if !strings.Contains(markdown, "# Corpus Retrieval Comparison") || !strings.Contains(markdown, "context_pass_rate") {
		t.Fatalf("unexpected corpus comparison:\n%s", markdown)
	}

	base := agentEvalReport{
		Label: "baseline",
		Summary: agentRunSummary{
			Tasks: 1, Runs: 1, Passed: 1, PassRate: 1, AvgTokens: 100,
			AvgProviderTokens: 1000, AvgCostUSD: 0.01, AvgDurationMS: 1000, AvgToolCalls: 4,
		},
		Tasks: []agentTaskResult{{ID: "task", Runs: 1, PassedRuns: 1, AvgProviderTok: 1000, AvgCostUSD: 0.01, AvgDurationMS: 1000}},
	}
	mcp := base
	mcp.Label = "mcp"
	mcp.Summary.AvgProviderTokens = 800
	mcp.Summary.AvgCostUSD = 0.008
	mcp.Tasks = []agentTaskResult{{ID: "task", Runs: 1, PassedRuns: 1, AvgProviderTok: 800, AvgCostUSD: 0.008, AvgDurationMS: 900}}
	agentBefore := filepath.Join(dir, "agent-before.json")
	agentAfter := filepath.Join(dir, "agent-after.json")
	writeReport(agentBefore, base)
	writeReport(agentAfter, mcp)
	markdown, err = compareReportFiles(agentBefore, agentAfter)
	if err != nil {
		t.Fatalf("compare agent reports: %v", err)
	}
	if !strings.Contains(markdown, "# Agent Evaluation Comparison") || !strings.Contains(markdown, "-20.0%") {
		t.Fatalf("unexpected agent comparison:\n%s", markdown)
	}
}

func jsonMarshalIndent(v any) ([]byte, error) {
	raw, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(raw, '\n'), nil
}

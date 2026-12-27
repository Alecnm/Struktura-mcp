package main

import (
	"context"
	"math"
	"testing"
)

func TestCorpusBenchmarkPassesAndReducesTokens(t *testing.T) {
	t.Parallel()

	report, err := runCorpus(context.Background(), "testdata/corpus")
	if err != nil {
		t.Fatalf("runCorpus returned error: %v", err)
	}
	if report.Summary.Tasks == 0 {
		t.Fatal("corpus has no tasks")
	}
	if report.Summary.ContextPassed != report.Summary.Tasks {
		t.Fatalf("context passed %d/%d: %+v", report.Summary.ContextPassed, report.Summary.Tasks, report.Tasks)
	}
	if report.Summary.ImpactPassed != report.Summary.ImpactTasks {
		t.Fatalf("impact passed %d/%d", report.Summary.ImpactPassed, report.Summary.ImpactTasks)
	}
	if report.Summary.AvgContextTokens >= report.Summary.AvgBaselineTokens {
		t.Fatalf("avg context tokens %.1f >= baseline %.1f", report.Summary.AvgContextTokens, report.Summary.AvgBaselineTokens)
	}
}

func TestRecallAndNDCGHelpers(t *testing.T) {
	t.Parallel()

	expected := []string{"a.go", "b.go"}
	ranked := []string{"a.go", "c.go", "b.go", "d.go"}
	if got := recallAtK(expected, ranked, 2); got != 0.5 {
		t.Fatalf("recall@2 = %v, want 0.5", got)
	}
	if got := recallAtK(expected, ranked, 3); got != 1 {
		t.Fatalf("recall@3 = %v, want 1", got)
	}
	got := ndcgAtK(expected, ranked, 3)
	want := (1.0 + 1.0/math.Log2(4)) / (1.0 + 1.0/math.Log2(3))
	if math.Abs(got-want) > 1e-9 {
		t.Fatalf("ndcg@3 = %v, want %v", got, want)
	}
	if got := ndcgAtK(nil, nil, 10); got != 1 {
		t.Fatalf("ndcg with no expectations = %v, want 1", got)
	}
}

func TestCorpusGatesPassAndFail(t *testing.T) {
	t.Parallel()

	report, err := runCorpus(context.Background(), "testdata/corpus")
	if err != nil {
		t.Fatalf("runCorpus returned error: %v", err)
	}
	cfg, err := loadGateConfig("testdata/corpus/gates.json")
	if err != nil {
		t.Fatalf("loadGateConfig returned error: %v", err)
	}
	gates := evaluateGates(report, cfg)
	if !gates.Passed {
		t.Fatalf("default corpus gates should pass: %+v", gates)
	}
	if len(gates.Results) == 0 {
		t.Fatal("expected gate results")
	}

	failing := cfg
	failing.MinContextPassRate = 1.1
	gates = evaluateGates(report, failing)
	if gates.Passed {
		t.Fatal("impossible pass-rate gate should fail")
	}
	found := false
	for _, result := range gates.Results {
		if result.Name == "context_pass_rate" && !result.Passed {
			found = true
		}
	}
	if !found {
		t.Fatalf("missing failed context_pass_rate gate: %+v", gates.Results)
	}

	empty := evaluateGates(report, gateConfig{})
	if !empty.Passed || len(empty.Results) != 0 {
		t.Fatalf("empty gate config should pass with no checks: %+v", empty)
	}
}

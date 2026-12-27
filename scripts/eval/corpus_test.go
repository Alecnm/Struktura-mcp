package main

import (
	"context"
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

package main

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestAgentEvalPassAndFail(t *testing.T) {
	t.Parallel()

	passCmd := `echo "OrderService calculateDiscount discount_policy.php PaymentRetryService retryPayment payment_gateway.php FlashMessage.vue useFlash sandbox.go Registry CreateSandbox"`
	report, err := runAgentEval(context.Background(), "testdata/corpus", passCmd, "fake-pass", 5*time.Second)
	if err != nil {
		t.Fatalf("runAgentEval pass returned error: %v", err)
	}
	if report.Summary.Tasks != 4 || report.Summary.Passed != 4 || report.Summary.Errors != 0 {
		t.Fatalf("unexpected pass summary: %+v", report.Summary)
	}
	if !strings.Contains(report.Tasks[0].Output, "OrderService") || report.Tasks[0].Tokens == 0 {
		t.Fatalf("unexpected task result: %+v", report.Tasks[0])
	}

	failReport, err := runAgentEval(context.Background(), "testdata/corpus", "echo nothing", "fake-fail", 5*time.Second)
	if err != nil {
		t.Fatalf("runAgentEval fail returned error: %v", err)
	}
	if failReport.Summary.Passed != 0 {
		t.Fatalf("expected 0 passed with 'echo nothing': %+v", failReport.Summary)
	}
	if len(failReport.Tasks[0].Missing) == 0 {
		t.Fatalf("expected missing answer terms: %+v", failReport.Tasks[0])
	}
}

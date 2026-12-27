package main

import (
	"context"
	"math"
	"os"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestAgentEvalPassAndFail(t *testing.T) {
	t.Parallel()

	passCmd := `echo "OrderService calculateDiscount discount_policy.php PaymentRetryService retryPayment payment_gateway.php FlashMessage.vue useFlash sandbox.go Registry CreateSandbox deploy.yaml runtime.toml package.json deployment-runbook.md release_window retry_budget canary_percent notice-banner.blade.php dashboard.blade.php x-notice-banner format_dashboard_summary NoticeBadge.vue defineProps label severity toggle dismiss service.py models.py repository.py InventoryService reserve InventoryRepository InvoiceCalculator.ts types.ts InvoiceSummary.vue calculateInvoiceTotals calculateSubtotal DEFAULT_TAX_RATE"`
	report, err := runAgentEval(context.Background(), "testdata/corpus", passCmd, "fake-pass", 5*time.Second, 1)
	if err != nil {
		t.Fatalf("runAgentEval pass returned error: %v", err)
	}
	if report.Summary.Tasks != 9 || report.Summary.Runs != 9 || report.Summary.Passed != 9 || report.Summary.Errors != 0 {
		t.Fatalf("unexpected pass summary: %+v", report.Summary)
	}
	if report.Summary.PassRate != 1 {
		t.Fatalf("expected pass rate 1, got %v", report.Summary.PassRate)
	}
	if !strings.Contains(report.Tasks[0].Output, "OrderService") || report.Tasks[0].Tokens == 0 {
		t.Fatalf("unexpected task result: %+v", report.Tasks[0])
	}

	failReport, err := runAgentEval(context.Background(), "testdata/corpus", "echo nothing", "fake-fail", 5*time.Second, 1)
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

func TestAgentEvalRepeatsAndMetrics(t *testing.T) {
	t.Parallel()

	cmd := `cat >/dev/null
cat <<'JSON' >"$STRUKTURA_AGENT_METRICS_FILE"
{"input_tokens":100,"output_tokens":20,"cache_read_tokens":30,"cache_write_tokens":10,"cost_usd":0.01,"tool_calls":{"grep":2,"struktura.search_symbols":1}}
JSON
echo "OrderService calculateDiscount discount_policy.php PaymentRetryService retryPayment payment_gateway.php FlashMessage.vue useFlash sandbox.go Registry CreateSandbox deploy.yaml runtime.toml package.json deployment-runbook.md release_window retry_budget canary_percent notice-banner.blade.php dashboard.blade.php x-notice-banner format_dashboard_summary NoticeBadge.vue defineProps label severity toggle dismiss service.py models.py repository.py InventoryService reserve InventoryRepository InvoiceCalculator.ts types.ts InvoiceSummary.vue calculateInvoiceTotals calculateSubtotal DEFAULT_TAX_RATE"`
	report, err := runAgentEval(context.Background(), "testdata/corpus", cmd, "fake-metrics", 5*time.Second, 2)
	if err != nil {
		t.Fatalf("runAgentEval repeats returned error: %v", err)
	}
	if report.RunsPerTask != 2 || report.Summary.Tasks != 9 || report.Summary.Runs != 18 || report.Summary.Passed != 18 {
		t.Fatalf("unexpected repeated summary: %+v", report.Summary)
	}
	if report.Summary.ProviderMetricsRun != 18 {
		t.Fatalf("expected 18 provider metric runs, got %d", report.Summary.ProviderMetricsRun)
	}
	if got := report.Summary.AvgProviderTokens; got != 160 {
		t.Fatalf("avg provider tokens = %v, want 160", got)
	}
	if got := report.Summary.AvgCostUSD; math.Abs(got-0.01) > 1e-9 {
		t.Fatalf("avg cost = %v, want 0.01", got)
	}
	if report.Tasks[0].Runs != 2 || report.Tasks[0].PassedRuns != 2 || report.Tasks[0].PassRate != 1 {
		t.Fatalf("unexpected task aggregate: %+v", report.Tasks[0])
	}
	if report.Tasks[0].ToolCalls["grep"] != 4 || report.Tasks[0].ToolCalls["struktura.search_symbols"] != 2 {
		t.Fatalf("unexpected tool attribution: %+v", report.Tasks[0].ToolCalls)
	}
	if got := report.Tasks[0].RunsDetail[1].Run; got != 2 {
		t.Fatalf("second run number = %d, want 2", got)
	}
	_ = os.Getenv("STRUKTURA_AGENT_METRICS_FILE")
}

func TestAgentEvalTimeoutKillsProcessGroup(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell process-group test is Unix-specific")
	}
	t.Parallel()

	cmd := `cat >/dev/null
sleep 10 &
wait`
	start := time.Now()
	report, err := runAgentEval(context.Background(), "testdata/corpus", cmd, "timeout", 150*time.Millisecond, 1)
	if err != nil {
		t.Fatalf("runAgentEval timeout returned error: %v", err)
	}
	if elapsed := time.Since(start); elapsed > 3*time.Second {
		t.Fatalf("timeout took %v; process group was not killed promptly", elapsed)
	}
	if report.Summary.Errors != report.Summary.Runs || report.Summary.Passed != 0 {
		t.Fatalf("expected all runs to time out: %+v", report.Summary)
	}
}

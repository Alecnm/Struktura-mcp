package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/alecnm/struktura/pkg/token"
)

// agentUsage is the optional metrics payload an agent wrapper can write to the
// file named by STRUKTURA_AGENT_METRICS_FILE. The harness itself never calls a
// model provider; wrappers may report provider-reported token usage, cost, and
// tool-call attribution when their host exposes it.
type agentUsage struct {
	InputTokens      int            `json:"input_tokens,omitempty"`
	OutputTokens     int            `json:"output_tokens,omitempty"`
	ReasoningTokens  int            `json:"reasoning_tokens,omitempty"`
	CacheReadTokens  int            `json:"cache_read_tokens,omitempty"`
	CacheWriteTokens int            `json:"cache_write_tokens,omitempty"`
	CostUSD          float64        `json:"cost_usd,omitempty"`
	ToolCalls        map[string]int `json:"tool_calls,omitempty"`
}

func (u agentUsage) totalTokens() int {
	return u.InputTokens + u.OutputTokens + u.ReasoningTokens + u.CacheReadTokens + u.CacheWriteTokens
}

func (u agentUsage) totalToolCalls() int {
	total := 0
	for _, count := range u.ToolCalls {
		total += count
	}
	return total
}

type agentRunSummary struct {
	Tasks              int            `json:"tasks"`
	Runs               int            `json:"runs"`
	Passed             int            `json:"passed"`
	Failed             int            `json:"failed"`
	Errors             int            `json:"errors"`
	PassRate           float64        `json:"pass_rate"`
	AvgTokens          float64        `json:"avg_tokens"`
	AvgProviderTokens  float64        `json:"avg_provider_tokens,omitempty"`
	AvgCostUSD         float64        `json:"avg_cost_usd,omitempty"`
	AvgDurationMS      float64        `json:"avg_duration_ms"`
	AvgToolCalls       float64        `json:"avg_tool_calls,omitempty"`
	ProviderMetricsRun int            `json:"provider_metrics_runs,omitempty"`
	ToolCalls          map[string]int `json:"tool_calls,omitempty"`
}

type agentRunResult struct {
	Run              int            `json:"run"`
	DurationMS       float64        `json:"duration_ms"`
	Tokens           int            `json:"tokens"`
	ProviderTokens   int            `json:"provider_tokens,omitempty"`
	InputTokens      int            `json:"input_tokens,omitempty"`
	OutputTokens     int            `json:"output_tokens,omitempty"`
	ReasoningTokens  int            `json:"reasoning_tokens,omitempty"`
	CacheReadTokens  int            `json:"cache_read_tokens,omitempty"`
	CacheWriteTokens int            `json:"cache_write_tokens,omitempty"`
	CostUSD          float64        `json:"cost_usd,omitempty"`
	ToolCalls        map[string]int `json:"tool_calls,omitempty"`
	Passed           bool           `json:"passed"`
	Missing          []string       `json:"missing,omitempty"`
	Error            string         `json:"error,omitempty"`
	MetricsError     string         `json:"metrics_error,omitempty"`
	Output           string         `json:"output,omitempty"`
}

type agentTaskResult struct {
	ID             string           `json:"id"`
	Category       string           `json:"category,omitempty"`
	Runs           int              `json:"runs"`
	PassedRuns     int              `json:"passed_runs"`
	PassRate       float64          `json:"pass_rate"`
	Passed         bool             `json:"passed"`
	AvgDurationMS  float64          `json:"duration_ms"`
	Tokens         int              `json:"tokens"`
	AvgProviderTok float64          `json:"provider_tokens,omitempty"`
	AvgCostUSD     float64          `json:"cost_usd,omitempty"`
	ToolCalls      map[string]int   `json:"tool_calls,omitempty"`
	Missing        []string         `json:"missing,omitempty"`
	Error          string           `json:"error,omitempty"`
	Output         string           `json:"output,omitempty"`
	RunsDetail     []agentRunResult `json:"run_results,omitempty"`
}

// Keep legacy field names used by existing callers/tests in the JSON report.
// Tasks is the per-task aggregate list; each aggregate still exposes Tokens as
// an integer average of estimated tokens.
type agentEvalReport struct {
	Name        string            `json:"name"`
	Root        string            `json:"root"`
	Label       string            `json:"label"`
	Command     string            `json:"command"`
	RunsPerTask int               `json:"runs_per_task"`
	Summary     agentRunSummary   `json:"summary"`
	Tasks       []agentTaskResult `json:"tasks"`
}

// runAgentEval executes an external agent command per corpus task. The command
// receives a prompt on stdin and must print its answer to stdout. This runner
// never embeds a model or provider credentials; pass any host/agent CLI as
// -agent-cmd (for example a wrapper around OpenCode with/without MCP config).
//
// If the command writes a JSON metrics file at STRUKTURA_AGENT_METRICS_FILE,
// the runner reports provider token usage, cost, and tool-call attribution.
func runAgentEval(ctx context.Context, corpusDir, command, label string, timeout time.Duration, runs int) (agentEvalReport, error) {
	if strings.TrimSpace(command) == "" {
		return agentEvalReport{}, fmt.Errorf("agent command is required")
	}
	if timeout <= 0 {
		timeout = 2 * time.Minute
	}
	if runs <= 0 {
		runs = 1
	}
	manifest, root, err := loadCorpusManifest(corpusDir)
	if err != nil {
		return agentEvalReport{}, err
	}
	tok := token.NewSamplingTokenizer(token.TikTokenizer{}, 4096)
	out := agentEvalReport{
		Name: manifest.Name, Root: root, Label: label, Command: command,
		RunsPerTask: runs,
		Tasks:       make([]agentTaskResult, 0, len(manifest.Tasks)),
	}

	for _, task := range manifest.Tasks {
		taskRoot, err := taskRootFor(root, task)
		if err != nil {
			return agentEvalReport{}, fmt.Errorf("task %s root: %w", task.ID, err)
		}
		aggregate := newAgentTaskResult(task, runs)
		for run := 1; run <= runs; run++ {
			runResult := runOneAgentTask(ctx, task, taskRoot, command, timeout, tok, run)
			aggregate.RunsDetail = append(aggregate.RunsDetail, runResult)
		}
		summarizeAgentTask(&aggregate)
		out.Tasks = append(out.Tasks, aggregate)
	}

	out.Summary.Tasks = len(out.Tasks)
	for _, task := range out.Tasks {
		out.Summary.Runs += task.Runs
		out.Summary.Passed += task.PassedRuns
		for _, run := range task.RunsDetail {
			out.Summary.AvgTokens += float64(run.Tokens)
			out.Summary.AvgDurationMS += run.DurationMS
			if run.Error != "" {
				out.Summary.Errors++
			}
			if run.ProviderTokens > 0 {
				out.Summary.ProviderMetricsRun++
				out.Summary.AvgProviderTokens += float64(run.ProviderTokens)
				out.Summary.AvgCostUSD += run.CostUSD
			}
			for name, count := range run.ToolCalls {
				if out.Summary.ToolCalls == nil {
					out.Summary.ToolCalls = make(map[string]int)
				}
				out.Summary.ToolCalls[name] += count
			}
		}
	}
	out.Summary.Failed = out.Summary.Runs - out.Summary.Passed
	if out.Summary.Runs > 0 {
		n := float64(out.Summary.Runs)
		out.Summary.PassRate = float64(out.Summary.Passed) / n
		out.Summary.AvgTokens /= n
		out.Summary.AvgDurationMS /= n
		if out.Summary.ProviderMetricsRun > 0 {
			m := float64(out.Summary.ProviderMetricsRun)
			out.Summary.AvgProviderTokens /= m
			out.Summary.AvgCostUSD /= m
		}
		totalToolCalls := 0
		for _, count := range out.Summary.ToolCalls {
			totalToolCalls += count
		}
		out.Summary.AvgToolCalls = float64(totalToolCalls) / n
	}
	return out, nil
}

func newAgentTaskResult(task corpusTask, runs int) agentTaskResult {
	return agentTaskResult{
		ID:         task.ID,
		Category:   task.Category,
		Runs:       runs,
		RunsDetail: make([]agentRunResult, 0, runs),
	}
}

func runOneAgentTask(
	ctx context.Context,
	task corpusTask,
	taskRoot, command string,
	timeout time.Duration,
	tok token.Tokenizer,
	run int,
) agentRunResult {
	prompt := fmt.Sprintf(
		"You are exploring a repository to answer a development question.\nRepository root: %s\nQuestion: %s\nDo not modify repository files.\nAnswer concisely and mention relevant repository-relative file paths and symbol names.\n",
		taskRoot, task.Query,
	)
	taskCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	metricsPath, metricsErr := os.CreateTemp("", "struktura-agent-metrics-*.json")
	if metricsErr == nil {
		metricsPath.Close()
		metricsPathName := metricsPath.Name()
		os.Remove(metricsPathName)
		defer os.Remove(metricsPathName)
	}
	metricsFile := ""
	if metricsErr == nil {
		metricsFile = metricsPath.Name()
	}

	cmd := exec.CommandContext(taskCtx, "sh", "-c", command)
	configureAgentCommand(cmd)
	cmd.Cancel = func() error {
		return killAgentCommand(cmd)
	}
	cmd.WaitDelay = 2 * time.Second
	cmd.Stdin = strings.NewReader(prompt)
	env := append(cmd.Environ(),
		"STRUKTURA_AGENT_TASK_ID="+task.ID,
		"STRUKTURA_AGENT_TASK_QUERY="+task.Query,
		"STRUKTURA_AGENT_TASK_ROOT="+taskRoot,
		"STRUKTURA_AGENT_RUN="+fmt.Sprintf("%d", run),
	)
	if metricsFile != "" {
		env = append(env, "STRUKTURA_AGENT_METRICS_FILE="+metricsFile)
	}
	cmd.Env = env
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	start := time.Now()
	runErr := cmd.Run()
	duration := msSince(start)
	output := strings.TrimSpace(stdout.String())

	result := agentRunResult{Run: run, DurationMS: duration}
	if metricsFile != "" {
		if raw, readErr := os.ReadFile(metricsFile); readErr == nil && len(bytes.TrimSpace(raw)) > 0 {
			var usage agentUsage
			if decodeErr := json.Unmarshal(raw, &usage); decodeErr != nil {
				result.MetricsError = fmt.Sprintf("decode metrics: %v", decodeErr)
			} else {
				result.ProviderTokens = usage.totalTokens()
				result.InputTokens = usage.InputTokens
				result.OutputTokens = usage.OutputTokens
				result.ReasoningTokens = usage.ReasoningTokens
				result.CacheReadTokens = usage.CacheReadTokens
				result.CacheWriteTokens = usage.CacheWriteTokens
				result.CostUSD = usage.CostUSD
				result.ToolCalls = usage.ToolCalls
			}
		}
	}
	if runErr != nil {
		if output == "" {
			output = strings.TrimSpace(stderr.String())
		}
		result.Passed = false
		result.Error = fmt.Sprintf("%v: %s", runErr, output)
		return result
	}

	terms := task.AnswerTerms
	if len(terms) == 0 {
		terms = append(append([]string{}, task.ExpectedFiles...), task.ExpectedSymbols...)
	}
	lowerOutput := strings.ToLower(output)
	missing := make([]string, 0)
	for _, term := range terms {
		if !strings.Contains(lowerOutput, strings.ToLower(term)) {
			missing = append(missing, term)
		}
	}
	promptTokens, _ := tok.CountTokens(prompt)
	outputTokens, _ := tok.CountTokens(output)
	result.Tokens = promptTokens + outputTokens
	result.Passed = len(missing) == 0
	result.Missing = missing
	result.Output = output
	return result
}

func summarizeAgentTask(task *agentTaskResult) {
	passed := 0
	providerRuns := 0
	tokenTotal := 0
	for i := range task.RunsDetail {
		run := &task.RunsDetail[i]
		if run.Passed {
			passed++
		}
		task.AvgDurationMS += run.DurationMS
		tokenTotal += run.Tokens
		if run.ProviderTokens > 0 {
			providerRuns++
			task.AvgProviderTok += float64(run.ProviderTokens)
			task.AvgCostUSD += run.CostUSD
		}
		for name, count := range run.ToolCalls {
			if task.ToolCalls == nil {
				task.ToolCalls = make(map[string]int)
			}
			task.ToolCalls[name] += count
		}
		if i == 0 {
			task.Output = run.Output
			task.Missing = run.Missing
			task.Error = run.Error
		}
	}
	task.PassedRuns = passed
	if task.Runs > 0 {
		n := float64(task.Runs)
		task.PassRate = float64(passed) / n
		task.AvgDurationMS /= n
		task.Tokens = int(float64(tokenTotal)/n + 0.5)
		switch {
		case providerRuns > 0:
			m := float64(providerRuns)
			task.AvgProviderTok /= m
			task.AvgCostUSD /= m
		default:
			task.AvgProviderTok = 0
			task.AvgCostUSD = 0
		}
	}
	task.Passed = task.Runs > 0 && passed == task.Runs
}

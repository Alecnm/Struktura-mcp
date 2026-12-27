package main

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"strings"
	"time"

	"github.com/alecnm/struktura/pkg/token"
)

type agentRunSummary struct {
	Tasks         int     `json:"tasks"`
	Passed        int     `json:"passed"`
	Errors        int     `json:"errors"`
	AvgTokens     float64 `json:"avg_tokens"`
	AvgDurationMS float64 `json:"avg_duration_ms"`
}

type agentTaskResult struct {
	ID         string   `json:"id"`
	DurationMS float64  `json:"duration_ms"`
	Tokens     int      `json:"tokens"`
	Passed     bool     `json:"passed"`
	Missing    []string `json:"missing,omitempty"`
	Error      string   `json:"error,omitempty"`
	Output     string   `json:"output,omitempty"`
}

type agentEvalReport struct {
	Name    string            `json:"name"`
	Root    string            `json:"root"`
	Label   string            `json:"label"`
	Command string            `json:"command"`
	Summary agentRunSummary   `json:"summary"`
	Tasks   []agentTaskResult `json:"tasks"`
}

// runAgentEval executes an external agent command per corpus task. The command
// receives a prompt on stdin and must print its answer to stdout. This runner
// never embeds a model or provider credentials; pass any host/agent CLI as
// -agent-cmd (for example a wrapper around OpenCode with/without MCP config).
func runAgentEval(ctx context.Context, corpusDir, command, label string, timeout time.Duration) (agentEvalReport, error) {
	if strings.TrimSpace(command) == "" {
		return agentEvalReport{}, fmt.Errorf("agent command is required")
	}
	if timeout <= 0 {
		timeout = 2 * time.Minute
	}
	manifest, root, err := loadCorpusManifest(corpusDir)
	if err != nil {
		return agentEvalReport{}, err
	}
	tok := token.NewSamplingTokenizer(token.TikTokenizer{}, 4096)
	out := agentEvalReport{
		Name: manifest.Name, Root: root, Label: label, Command: command,
		Tasks: make([]agentTaskResult, 0, len(manifest.Tasks)),
	}
	for _, task := range manifest.Tasks {
		taskRoot, err := taskRootFor(root, task)
		if err != nil {
			return agentEvalReport{}, fmt.Errorf("task %s root: %w", task.ID, err)
		}
		prompt := fmt.Sprintf(
			"You are exploring a repository to answer a development question.\nRepository root: %s\nQuestion: %s\nAnswer concisely and mention relevant repository-relative file paths and symbol names.\n",
			taskRoot, task.Query,
		)
		taskCtx, cancel := context.WithTimeout(ctx, timeout)
		cmd := exec.CommandContext(taskCtx, "sh", "-c", command)
		cmd.Stdin = strings.NewReader(prompt)
		cmd.Env = append(cmd.Environ(),
			"STRUKTURA_AGENT_TASK_ID="+task.ID,
			"STRUKTURA_AGENT_TASK_QUERY="+task.Query,
			"STRUKTURA_AGENT_TASK_ROOT="+taskRoot,
		)
		var stdout, stderr bytes.Buffer
		cmd.Stdout = &stdout
		cmd.Stderr = &stderr
		start := time.Now()
		runErr := cmd.Run()
		cancel()
		output := strings.TrimSpace(stdout.String())
		if runErr != nil {
			if output == "" {
				output = strings.TrimSpace(stderr.String())
			}
			result := agentTaskResult{
				ID: task.ID, DurationMS: msSince(start), Passed: false,
				Error: fmt.Sprintf("%v: %s", runErr, output),
			}
			out.Tasks = append(out.Tasks, result)
			out.Summary.Errors++
			continue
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
		result := agentTaskResult{
			ID:         task.ID,
			DurationMS: msSince(start),
			Tokens:     promptTokens + outputTokens,
			Passed:     len(missing) == 0,
			Missing:    missing,
			Output:     output,
		}
		if result.Passed {
			out.Summary.Passed++
		}
		out.Summary.AvgTokens += float64(result.Tokens)
		out.Summary.AvgDurationMS += result.DurationMS
		out.Tasks = append(out.Tasks, result)
	}
	out.Summary.Tasks = len(out.Tasks)
	if out.Summary.Tasks > 0 {
		n := float64(out.Summary.Tasks)
		out.Summary.AvgTokens /= n
		out.Summary.AvgDurationMS /= n
	}
	return out, nil
}

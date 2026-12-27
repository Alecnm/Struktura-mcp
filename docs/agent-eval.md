# Live Agent Evaluation Runner

`scripts/eval` supports measuring actual agent answers (not just retrieval
evidence) for corpus tasks:

```bash
go run ./scripts/eval \
  -corpus ./scripts/eval/testdata/corpus \
  -agent-label baseline \
  -agent-runs 3 \
  -agent-cmd './my-agent-wrapper.sh'
```

The command is run once per task per run via `sh -c`, receives the prompt on
stdin, and must print its answer to stdout. Environment variables provided:

- `STRUKTURA_AGENT_TASK_ID`
- `STRUKTURA_AGENT_TASK_QUERY`
- `STRUKTURA_AGENT_TASK_ROOT`
- `STRUKTURA_AGENT_RUN` (1-based run number)
- `STRUKTURA_AGENT_METRICS_FILE` (optional path for wrapper-reported metrics)

Per-task timeout is `-agent-timeout` (default 2m). `-agent-runs` repeats each
task and reports per-task pass rate plus aggregated summary metrics. Task
success requires every term in the task's `answer_terms` (or expected
files/symbols fallback) to appear case-insensitively in the answer; missing
terms are reported.

## Provider metrics and tool attribution

By default the harness reports estimated prompt + answer tokens. If the wrapper
writes a JSON object to `STRUKTURA_AGENT_METRICS_FILE`, the report also includes
provider-reported usage, cost, and per-tool attribution:

```json
{
  "input_tokens": 14,
  "output_tokens": 312,
  "reasoning_tokens": 0,
  "cache_read_tokens": 14508,
  "cache_write_tokens": 8841,
  "cost_usd": 0.014,
  "tool_calls": {
    "grep": 1,
    "read": 1,
    "struktura_search_symbols": 1
  }
}
```

All fields are optional. The summary aggregates `runs`, `passed`, `pass_rate`,
`avg_tokens`, `avg_provider_tokens`, `avg_cost_usd`, `avg_duration_ms`,
`avg_tool_calls`, total `tool_calls`, and `provider_metrics_runs` (how many runs
reported provider metrics). Each task includes its own aggregate and the
individual `run_results` (answer, missing terms, usage, and tool calls).

Run once with a baseline agent MCP configuration and once with the Struktura
MCP server enabled in the agent config, using the same label/model/settings, to
compare pass rate, provider token usage/cost, latency, and tool-call mix. The
harness itself contains no model calls or credentials.

For OpenCode, expose the MCP server's native tools by setting
`"codemode": false` inside the server entry, then parse `opencode run --format
json` step events in the wrapper to write the metrics file. Keep the repository
root and prompt in the wrapper environment rather than hardcoding local paths.

The fake-agent tests (`scripts/eval/agent_test.go`) verify passing/failing
commands, repeated runs, and metrics-file attribution without invoking a model.

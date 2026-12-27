# Live Agent Evaluation Runner

`scripts/eval` supports measuring actual agent answers (not just retrieval
evidence) for corpus tasks:

```bash
go run ./scripts/eval \
  -corpus ./scripts/eval/testdata/corpus \
  -agent-label baseline \
  -agent-cmd './my-agent-wrapper.sh'
```

The command is run once per task via `sh -c`, receives the prompt on stdin, and
must print its final answer to stdout. Environment variables provided:
`STRUKTURA_AGENT_TASK_ID`, `STRUKTURA_AGENT_TASK_QUERY`,
`STRUKTURA_AGENT_TASK_ROOT`. Per-task timeout is `-agent-timeout` (default
2m). Task success requires every term in the task's `answer_terms` (or expected
files/symbols fallback) to appear case-insensitively in the answer; missing
terms are reported.

Run once with a baseline agent MCP configuration and once with the Struktura
MCP server enabled in the agent config, using the same label/model settings, to
compare pass rate, token estimate (prompt+answer), and latency. The harness
itself contains no model calls or credentials.

The fake-agent test (`scripts/eval/agent_test.go`) verifies both passing and
failing command paths without invoking a model.

#!/usr/bin/env sh
set -eu

ROOT="$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)"
cd "$ROOT"

run_step() {
  printf '\n== %s ==\n' "$1"
  shift
  "$@"
}

run_step "shared adapter protocol contract" \
  go test ./internal/adapter -count=1 -v \
  -run '^(TestServerInfoVersion|TestToolsList|TestToolsListAnnotations|TestProgressNotifications|TestCanceledToolCallDoesNotBreakSession|TestCanceledContextRejectedBeforeIndexOpen|TestToolErrorsAreReportedAsToolResults|TestConcurrentToolCallsShareIndex)$'

run_step "stdio host-config launch smoke and subprocess" \
  go test ./cmd/struktura-mcp -count=1 -v \
  -run '^(TestHostConfigLaunchSmoke|TestHostConfigLaunchUsesConfiguredRootPath|TestStdioSubprocessServesAllTools)$'

run_step "streamable HTTP protocol, auth, and process" \
  go test ./cmd/struktura-mcp-http -count=1 -v \
  -run '^(TestHTTPSubprocessServesMCPAndShutsDown|TestHTTPMCPToolsAndMultiRoot|TestHTTPMCPAuthAndHealth)$'

printf '\nProtocol conformance suite passed.\n'

#!/usr/bin/env sh
# Optional developer-machine smoke test using installed MCP host CLIs.
# This script is intentionally NOT run in CI. It uses temporary HOME/XDG/project
# directories and never edits a user's real host configuration.
set -eu

ROOT="$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)"
cd "$ROOT"

strict=0
for arg in "$@"; do
  case "$arg" in
    --strict) strict=1 ;;
    -h|--help)
      echo "Usage: ./scripts/host_cli_smoke.sh [--strict]"
      echo "Runs hermetic host-config launch tests, then optional real-CLI checks"
      echo "for installed Claude Code, OpenCode, and Codex CLIs."
      echo "--strict exits non-zero if no real host CLI is available."
      exit 0
      ;;
    *)
      echo "host_cli_smoke: unknown argument $arg" >&2
      exit 2
      ;;
  esac
done

TMP="$(mktemp -d "${TMPDIR:-/tmp}/struktura-host-smoke.XXXXXX")"
trap 'rm -rf "$TMP"' EXIT HUP INT TERM

bin="$TMP/struktura-mcp"
repo="$TMP/repo"
mkdir -p "$repo" "$TMP/home"
printf 'package main\n\nfunc SmokeTarget() {}\n' > "$repo/target.go"

echo "== building struktura-mcp =="
go build -o "$bin" ./cmd/struktura-mcp

echo "== hermetic config launch smoke (all hosts) =="
go test ./cmd/struktura-mcp -run '^(TestHostConfigLaunchSmoke|TestHostConfigLaunchUsesConfiguredRootPath)$' -count=1

run_limited() {
  if command -v timeout >/dev/null 2>&1; then
    timeout 30 "$@"
  else
    "$@"
  fi
}

checked=0
skipped=0

check_claude() {
  if ! command -v claude >/dev/null 2>&1; then
    echo "SKIP claude: CLI not installed"
    skipped=$((skipped + 1))
    return 0
  fi
  project="$TMP/claude-project"
  home="$TMP/claude-home"
  mkdir -p "$project" "$home"
  "$bin" init --host claude-code --command "$bin" --root "$repo" > "$project/.mcp.json"
  out="$TMP/claude.out"
  if ! (cd "$project" && HOME="$home" CLAUDE_CONFIG_DIR="$home/.claude" run_limited claude mcp get struktura > "$out" 2>&1); then
    echo "FAIL claude: claude mcp get struktura failed" >&2
    cat "$out" >&2
    exit 1
  fi
  if ! grep -q "$bin" "$out"; then
    echo "FAIL claude: output did not include generated command" >&2
    cat "$out" >&2
    exit 1
  fi
  echo "OK claude: parsed generated .mcp.json"
  checked=$((checked + 1))
}

check_opencode() {
  if ! command -v opencode >/dev/null 2>&1; then
    echo "SKIP opencode: CLI not installed"
    skipped=$((skipped + 1))
    return 0
  fi
  project="$TMP/opencode-project"
  home="$TMP/opencode-home"
  mkdir -p "$project" "$home"
  "$bin" init --host opencode --command "$bin" --root "$repo" > "$project/opencode.json"
  out="$TMP/opencode.out"
  if ! (cd "$project" && HOME="$home" run_limited opencode --standalone debug config > "$out" 2>&1); then
    echo "FAIL opencode: debug config failed" >&2
    cat "$out" >&2
    exit 1
  fi
  if ! grep -q '"struktura"' "$out" || ! grep -q "$bin" "$out"; then
    echo "FAIL opencode: parsed config did not include generated server" >&2
    cat "$out" >&2
    exit 1
  fi
  echo "OK opencode: parsed generated opencode.json"
  checked=$((checked + 1))
}

check_codex() {
  if ! command -v codex >/dev/null 2>&1; then
    echo "SKIP codex: CLI not installed"
    skipped=$((skipped + 1))
    return 0
  fi
  home="$TMP/codex-home"
  mkdir -p "$home/.codex"
  "$bin" init --host codex --command "$bin" --root "$repo" > "$home/.codex/config.toml"
  out="$TMP/codex.out"
  if ! (HOME="$home" CODEX_HOME="$home/.codex" run_limited codex mcp list > "$out" 2>&1); then
    echo "FAIL codex: codex mcp list failed" >&2
    cat "$out" >&2
    exit 1
  fi
  if ! grep -q 'struktura' "$out"; then
    echo "FAIL codex: output did not include generated server" >&2
    cat "$out" >&2
    exit 1
  fi
  echo "OK codex: parsed generated config.toml"
  checked=$((checked + 1))
}

check_claude
check_opencode
check_codex

echo "Host CLI smoke summary: checked=$checked skipped=$skipped"
if [ "$checked" -eq 0 ] && [ "$strict" -eq 1 ]; then
  echo "host_cli_smoke: no host CLI available (--strict)" >&2
  exit 1
fi

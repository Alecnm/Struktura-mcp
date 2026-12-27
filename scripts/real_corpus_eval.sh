#!/usr/bin/env sh
# Optional real-corpus evaluation recipe runner. Requires an external corpus
# directory containing tasks.json; does not embed private repository paths.
set -eu

ROOT="$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)"
cd "$ROOT"

usage() {
  cat <<'USAGE'
Usage: ./scripts/real_corpus_eval.sh --corpus <dir> --out-dir <dir> [options]

Options:
  --corpus <dir>        external corpus directory containing tasks.json (required)
  --out-dir <dir>       output directory for JSON reports (required)
  --runs <n>            agent runs per task (default: 1; used with --base-cmd/--mcp-cmd)
  --base-cmd <cmd>      baseline agent command (prompt on stdin)
  --mcp-cmd <cmd>       Struktura MCP agent command (prompt on stdin)
  --compare-from <dir>  previous output directory; writes Markdown delta reports
  --help                show this help

The script always writes <out-dir>/retrieval.json. When both agent commands are
provided it also writes agent-baseline.json and agent-mcp.json. Reports are
compared with `scripts/eval -compare-before/-compare-after`.
USAGE
}

corpus=""
out_dir=""
runs=1
base_cmd=""
mcp_cmd=""
compare_from=""

while [ $# -gt 0 ]; do
  case "$1" in
    --corpus) [ $# -ge 2 ] || { echo "missing value for --corpus" >&2; exit 2; }; corpus="$2"; shift 2 ;;
    --out-dir) [ $# -ge 2 ] || { echo "missing value for --out-dir" >&2; exit 2; }; out_dir="$2"; shift 2 ;;
    --runs) [ $# -ge 2 ] || { echo "missing value for --runs" >&2; exit 2; }; runs="$2"; shift 2 ;;
    --base-cmd) [ $# -ge 2 ] || { echo "missing value for --base-cmd" >&2; exit 2; }; base_cmd="$2"; shift 2 ;;
    --mcp-cmd) [ $# -ge 2 ] || { echo "missing value for --mcp-cmd" >&2; exit 2; }; mcp_cmd="$2"; shift 2 ;;
    --compare-from) [ $# -ge 2 ] || { echo "missing value for --compare-from" >&2; exit 2; }; compare_from="$2"; shift 2 ;;
    -h|--help) usage; exit 0 ;;
    *) echo "unknown argument: $1" >&2; usage >&2; exit 2 ;;
  esac
done

if [ -z "$corpus" ] || [ -z "$out_dir" ]; then
  echo "--corpus and --out-dir are required" >&2
  usage >&2
  exit 2
fi
if [ ! -f "$corpus/tasks.json" ]; then
  echo "corpus manifest not found: $corpus/tasks.json" >&2
  exit 2
fi
if [ -n "$base_cmd" ] && [ -z "$mcp_cmd" ] || [ -z "$base_cmd" ] && [ -n "$mcp_cmd" ]; then
  echo "--base-cmd and --mcp-cmd must be provided together" >&2
  exit 2
fi

mkdir -p "$out_dir"

echo "== deterministic retrieval evaluation =="
go run ./scripts/eval -corpus "$corpus" > "$out_dir/retrieval.json"
echo "wrote $out_dir/retrieval.json"

if [ -n "$base_cmd" ] && [ -n "$mcp_cmd" ]; then
  echo "== baseline agent evaluation (runs/task=$runs) =="
  go run ./scripts/eval -corpus "$corpus" \
    -agent-cmd "$base_cmd" -agent-label baseline -agent-runs "$runs" \
    > "$out_dir/agent-baseline.json"
  echo "wrote $out_dir/agent-baseline.json"
  echo "== MCP agent evaluation (runs/task=$runs) =="
  go run ./scripts/eval -corpus "$corpus" \
    -agent-cmd "$mcp_cmd" -agent-label mcp -agent-runs "$runs" \
    > "$out_dir/agent-mcp.json"
  echo "wrote $out_dir/agent-mcp.json"
fi

if [ -n "$compare_from" ]; then
  for pair in \
    "retrieval.json:retrieval-delta.md" \
    "agent-baseline.json:agent-baseline-delta.md" \
    "agent-mcp.json:agent-mcp-delta.md"; do
    file="${pair%%:*}"
    delta="${pair##*:}"
    if [ -f "$compare_from/$file" ] && [ -f "$out_dir/$file" ]; then
      go run ./scripts/eval \
        -compare-before "$compare_from/$file" \
        -compare-after "$out_dir/$file" \
        > "$out_dir/$delta"
      echo "wrote $out_dir/$delta"
    fi
  done
fi

printf '\nReal-corpus evaluation complete. Reports: %s\n' "$out_dir"

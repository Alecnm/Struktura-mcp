#!/usr/bin/env sh
set -eu

ROOT="$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)"
UPSTREAM="${STRUKTURA_UPSTREAM:-${ROOT}/../Struktura}"

run_mcp_checks() {
  dir="$1"
  printf '\n== %s ==\n' "$dir"
  cd "$dir"
  test -z "$(gofmt -l ./cmd ./internal ./scripts)"
  go test -race ./... -count=1
  go vet ./...
  go build ./cmd/struktura-mcp ./cmd/struktura-mcp-http ./scripts/eval ./scripts/langreport
  git diff --check
}

run_upstream_checks() {
  dir="$1"
  printf '\n== %s ==\n' "$dir"
  cd "$dir"
  test -z "$(gofmt -l ./cmd ./pkg ./internal)"
  go test -race ./... -count=1
  go test -tags parity ./pkg/repomap/ -count=1
  go build ./...
  go vet ./...
  git diff --check
}

# Optional local compatibility check when a Struktura checkout is available as
# a sibling directory (or via STRUKTURA_UPSTREAM).
if [ -d "$UPSTREAM" ]; then
  run_upstream_checks "$UPSTREAM"
else
  printf 'Skipping optional Struktura compatibility check (no checkout at %s).\n' "$UPSTREAM"
fi
run_mcp_checks "$ROOT"
printf '\nRelease checks passed.\n'

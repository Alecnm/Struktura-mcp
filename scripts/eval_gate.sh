#!/usr/bin/env sh
set -eu

ROOT="$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)"
cd "$ROOT"

exec go run ./scripts/eval \
  -corpus ./scripts/eval/testdata/corpus \
  -gate \
  -gates-file ./scripts/eval/testdata/corpus/gates.json

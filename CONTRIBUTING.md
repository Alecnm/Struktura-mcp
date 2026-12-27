# Contributing

Thanks for helping improve Struktura MCP.

## Development setup

- Go 1.25 or newer.
- A C compiler is required for the tree-sitter bindings during tests and
  builds.

## Before opening a pull request

Run the same checks as CI from the repository root:

```bash
gofmt -l ./cmd ./internal ./scripts
go test -race ./... -count=1
go vet ./...
go build ./cmd/struktura-mcp ./cmd/struktura-mcp-http ./scripts/eval ./scripts/langreport
git diff --check
```

`gofmt -l` should print nothing. `scripts/release-check.sh` can also run the
optional local compatibility checks against a sibling Struktura checkout.

## Evaluation and language coverage

- Run `./scripts/eval_gate.sh` and `./scripts/protocol_conformance.sh` for
  retrieval or protocol changes; optional external real-corpus and developer
  host checks are described in `docs/real-corpus-evaluation.md` and
  `docs/host-compatibility.md`.
- Before adding parser/grammar language support, run
  `go run ./scripts/langreport -corpus <external-corpus>` and follow the
  policy in `docs/real-corpus-evaluation.md`: add a language only when corpus
  evidence is material by count and workflow-task relevance. Public corpus
  fixtures must use supported languages.

## Code style

- Keep transports thin: shared schemas, validation, handlers, and index pool
  live in `internal/adapter`.
- Keep HTTP auth and allowed-root checks fail-closed and before any library
  call.
- Do not add LLM calls or model credentials to this repository.
- Wrap errors with context using `fmt.Errorf("...: %w", err)`.
- Use table-driven tests with `t.Run` and `t.TempDir` where practical.

## Reporting issues

Include the Go version, platform, a minimal reproduction (command or Go test),
and the expected versus actual output. For security issues, use the private
process in [`SECURITY.md`](SECURITY.md).

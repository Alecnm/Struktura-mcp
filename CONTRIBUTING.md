# Contributing

Thanks for helping improve Struktura MCP.

## Development setup

- Go 1.24.3 or newer.
- A C compiler is required for the tree-sitter bindings during tests and
  builds.

## Before opening a pull request

Run the same checks as CI from the repository root:

```bash
gofmt -l ./cmd ./internal ./scripts
go test -race ./... -count=1
go vet ./...
go build ./cmd/struktura-mcp ./cmd/struktura-mcp-http ./scripts/eval
git diff --check
```

`gofmt -l` should print nothing. `scripts/release-check.sh` can also run the
optional local compatibility checks against a sibling Struktura checkout.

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

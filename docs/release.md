# Release and Versioning Policy

## Modules

- `github.com/alecnm/struktura` is the transport-agnostic library.
- `github.com/alecnm/struktura-mcp` owns the MCP binaries and pins a compatible
  Struktura release in `go.mod`. Release builds must not contain a local
  `replace` directive.

Both modules are public Go modules and are fetched normally by Go tooling. No
special module credentials or repository secrets are required.

## Versioning

- Use semantic versioning (`vMAJOR.MINOR.PATCH`) for both modules.
- MCP releases declare the required Struktura module version in `go.mod` and
  the MCP protocol/SDK version through the pinned
  `github.com/modelcontextprotocol/go-sdk` dependency.
- Breaking tool schema or response changes require a major MCP version (or a
  `v0.x` minor bump while pre-1.0). New tools or backward-compatible options
  are minor bumps; fixes are patch bumps.
- Current public release tags: Struktura `v0.8.1` and Struktura-mcp `v0.9.1`.

## Build metadata

Both binaries read version, commit, and build date from Go build info
(`runtime/debug`) and accept ldflags overrides:

```bash
VERSION=v0.9.1
COMMIT="$(git rev-parse --short HEAD)"
BUILD_DATE="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
LDFLAGS="-s -w \
  -X github.com/alecnm/struktura-mcp/internal/version.buildVersion=${VERSION} \
  -X github.com/alecnm/struktura-mcp/internal/version.buildCommit=${COMMIT} \
  -X github.com/alecnm/struktura-mcp/internal/version.buildDate=${BUILD_DATE}"

go build -trimpath -ldflags "${LDFLAGS}" -o bin/struktura-mcp ./cmd/struktura-mcp
go build -trimpath -ldflags "${LDFLAGS}" -o bin/struktura-mcp-http ./cmd/struktura-mcp-http
```

`struktura-mcp version`, `--version`, and `-version` print the metadata line.
The MCP server `Implementation.Version` uses `version.Current().Version`.

## Release checklist

1. Tag Struktura (for example `v0.8.1`) and confirm its validation commands
   pass at that tag.
2. Pin the tagged requirement in `go.mod`, for example
   `github.com/alecnm/struktura v0.8.1`, remove any local `replace`, and run
   `go mod tidy`.
3. Confirm `.github/workflows/ci.yml` runs against the pinned public dependency
   without repository secrets. The tag-triggered `.github/workflows/release.yml`
   validates, builds prebuilt binaries + checksums, publishes the GitHub
   release, and pushes the HTTP container image to GHCR.
4. Run the compatibility matrix from the repository root and in Struktura:
   - `gofmt -l ./cmd ./internal ./scripts`
   - `go test -race ./... -count=1`
   - `go vet ./...`
   - `go build ./cmd/struktura-mcp ./cmd/struktura-mcp-http ./scripts/eval ./scripts/langreport`
   - `./scripts/protocol_conformance.sh`
   - `./scripts/eval_gate.sh`
   - `git diff --check`
   - Struktura baseline checks: `go test -race ./... -count=1`,
     `go test -tags parity ./pkg/repomap/ -count=1`,
     `./scripts/precision_gate.sh`, `go build ./...`, `go vet ./...`.
5. Build binaries and the container image with version metadata; smoke-test
   stdio and HTTP (`/healthz`, bearer failure, allowed root, all registered tools).
6. When parser/ranking/context or model-facing MCP output/defaults change, run
   the optional external real-corpus check with the 2-run recipe:
   `./scripts/real_corpus_eval.sh --corpus <external> --out-dir <dir> --runs 2
   --base-cmd <baseline-wrapper> --mcp-cmd <mcp-wrapper> --compare-from <prev>`.
   Record anonymized deltas in `docs/agent-eval-results.md` /
   `docs/retrieval-eval-results.md`; do not trim `symbol_body` or other output
   further unless the 2-run comparison shows regression.
7. Confirm no binaries or secrets are tracked. Push/tag
   `Alecnm/Struktura-mcp` on GitHub and verify the release workflow assets and
   container image. If a platform build is canceled by runner queueing, rerun
   the job and upload the missing archive to the existing release with
   `gh release upload`.

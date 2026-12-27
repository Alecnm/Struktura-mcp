# Struktura MCP

MCP server repository for
[Struktura](https://github.com/Alecnm/Struktura), exposing Struktura's
deterministic repository-context tools to AI models through MCP hosts such as
Claude Desktop/Code, Cursor, VS Code, Codex, and hosted agents.

One shared adapter (`internal/adapter`) registers the seven tools and owns the
bounded index pool. Two thin binaries expose the same tool contracts:

- `struktura-mcp` — local stdio server (no token required; process boundary is
  the trust boundary).
- `struktura-mcp-http` — remote Streamable HTTP server at `/mcp` with bearer
  authentication and canonical allowed-root containment.

The server does not call AI models or hold model credentials. It translates MCP
calls into deterministic `pkg/repomap`/`pkg/model` library calls and returns
token-bounded structured context.

## Status

This repository is released as `v0.9.1` and pins tagged
`github.com/alecnm/struktura v0.8.1` in `go.mod` (no local `replace`). Both
modules are public.

## Tools

| Tool | Purpose |
|---|---|
| `generate_repo_map` | Token-bounded Level 0 repository map with chat/mentioned/changed/git hints |
| `search_symbols` | Tokenized/BM25 lexical search (default), deterministic `vector`, or `hybrid` fusion for symbols and file paths |
| `file_outline` | Definitions and line ranges for one file within a token budget |
| `neighborhood` | Level 1 callers/callees/dependencies with one or two hops |
| `symbol_body` | Level 2 exact definition lines for one symbol |
| `build_context` | Token-budgeted cross-file context package (signature/outline/body detail, neighborhood hints, related tests) |
| `impact_analysis` | Reverse caller impact up to two hops plus related test files within a token budget |

All tools return token accounting/truncation or structured items. Library and
policy errors come back as MCP tool results with `isError: true` so the model
can correct its arguments.

### Argument defaults

- `root` is optional for local stdio and defaults to the server process working
  directory (for OpenCode launched in a workspace, omit `root` or use `"."`).
  Remote HTTP still requires an explicit root within the configured allowed
  roots.
- Omitted token budgets use compact agent-friendly defaults: `search_symbols`
  800, `file_outline` 1000, `neighborhood` 1000, `build_context` 1400,
  `impact_analysis` 1000, and `generate_repo_map` `token_limit` 1500.
  Explicit positive values override these; explicit zero/negative values are
  rejected. Budgets count the compact library representation; JSON tool
  responses are more verbose, so prefer smaller budgets for agent calls.
- `neighborhood` `hops` defaults to 1. `generate_repo_map` is intended for
  broad orientation only; prefer `search_symbols` or `build_context` for
  targeted questions.

## Build and install

From this repository:

```bash
go build -o bin/struktura-mcp ./cmd/struktura-mcp
go build -o bin/struktura-mcp-http ./cmd/struktura-mcp-http
```

For normal local development, install both binaries into `GOBIN` (usually
`$(go env GOPATH)/bin`) so MCP hosts can call them by absolute path or from
`PATH`:

```bash
go install ./cmd/struktura-mcp ./cmd/struktura-mcp-http
$(go env GOPATH)/bin/struktura-mcp --version
$(go env GOPATH)/bin/struktura-mcp-http --help
```

From the tagged release:

```bash
go install github.com/alecnm/struktura-mcp/cmd/struktura-mcp@v0.9.1
go install github.com/alecnm/struktura-mcp/cmd/struktura-mcp-http@v0.9.1
```

Both binaries share `STRUKTURA_MCP_MAX_INDEXES` (default `16`) to bound the
per-process index pool.

Tagged releases also attach prebuilt `struktura-mcp` and
`struktura-mcp-http` archives for Linux/macOS/Windows (amd64/arm64 where
supported) with `checksums.txt`, and publish the HTTP container image to
`ghcr.io/<owner>/struktura-mcp-http` (tag and `latest`). See the GitHub
releases page for archives; see [`deploy/README.md`](deploy/README.md) for
container usage.

## Local stdio usage

Run `struktura-mcp` directly; the MCP host speaks JSON-RPC over stdin/stdout.
No bearer token is needed. `version`, `--version`, and `-version` print build
metadata. The stdio binary handles `SIGINT`/`SIGTERM` and closes pooled indexes
on exit. `STRUKTURA_MCP_DEFAULT_ROOT` overrides the default repository root
when a tool call omits `root`; otherwise the process working directory is used.

### Generate host config with `init`

`struktura-mcp init` writes a ready-to-use local stdio config snippet for
common hosts:

```bash
struktura-mcp init --host claude-desktop --command "$(command -v struktura-mcp)"
struktura-mcp init --host codex --command "$(command -v struktura-mcp)" --root /srv/repos
struktura-mcp init --host all --command "$(command -v struktura-mcp)"
struktura-mcp init --list
```

Supported hosts are `claude-desktop`, `claude-code`, `cursor`, `vscode`,
`codex`, and `opencode` (comma-separated values or `all` also work). With
`--root`, JSON hosts get `STRUKTURA_MCP_DEFAULT_ROOT` in `env`; Codex gets an
`[mcp_servers.<name>.env]` table; OpenCode gets `cwd` set to the root. The
single-host output is config-ready for redirecting to the host's config file.
See [`docs/host-compatibility.md`](docs/host-compatibility.md) for file paths
and the remote HTTP matrix.

### Claude Desktop

`claude_desktop_config.json`:

```json
{
  "mcpServers": {
    "struktura": {
      "command": "/path/to/struktura-mcp",
      "args": []
    }
  }
}
```

### Claude Code

```bash
claude mcp add struktura -- /path/to/struktura-mcp
```

### Cursor

`.cursor/mcp.json` (or the global MCP config):

```json
{
  "mcpServers": {
    "struktura": {
      "command": "/path/to/struktura-mcp",
      "args": []
    }
  }
}
```

### VS Code

`.vscode/mcp.json`:

```json
{
  "servers": {
    "struktura": {
      "type": "stdio",
      "command": "/path/to/struktura-mcp",
      "args": []
    }
  }
}
```

### Codex

`~/.codex/config.toml`:

```toml
[mcp_servers.struktura]
command = "/path/to/struktura-mcp"
args = []
```

### OpenCode

OpenCode V2 project or global config (`opencode.jsonc`):

```jsonc
{
  "$schema": "https://opencode.ai/config.json",
  "mcp": {
    "servers": {
      "struktura": {
        "type": "local",
        "command": ["/path/to/struktura-mcp"],
        "cwd": ".",
        "protocol": "legacy",
        "codemode": false
      }
    }
  }
}
```

- `cwd: "."` starts the stdio server in the OpenCode workspace; `root` is
  optional and defaults to that server working directory (pass a relative or
  absolute `root` when targeting another repository).
- `protocol: "legacy"` skips the `server/discover` probe for hosts that use
  it; this server uses `go-sdk v1.4.1`, supports MCP protocol versions
  `2024-11-05` through `2025-11-25`, and defaults to `2025-06-18`.
- `codemode: false` belongs inside the `struktura` server entry and exposes
  `struktura_<tool>` names on the native tool list. OpenCode's default Code
  Mode instead groups them under `tools.struktura.*` inside `execute` calls,
  which adds a tool-selection layer; native tools are easier for agents to
  discover and use.

Remote OpenCode config uses the same server name:

```jsonc
{
  "mcp": {
    "servers": {
      "struktura": {
        "type": "remote",
        "url": "https://mcp.example.com/mcp",
        "oauth": false,
        "headers": {
          "Authorization": "Bearer {env:STRUKTURA_HTTP_TOKEN}"
        },
        "protocol": "legacy",
        "codemode": false
      }
    }
  }
}
```

## Remote Streamable HTTP usage

Run the HTTP binary with a token and at least one allowed root. It fails closed
at startup if either is missing.

```bash
export STRUKTURA_HTTP_TOKEN='replace-with-a-long-random-token'

struktura-mcp-http \
  --listen 127.0.0.1:8765 \
  --allow-root /srv/repos
```

Flags and environment:

| Flag | Environment | Default |
|---|---|---|
| `--listen` | — | `127.0.0.1:8765` |
| `--token` | `STRUKTURA_HTTP_TOKEN` | required |
| `--allow-root` (repeatable) | `STRUKTURA_HTTP_ALLOWED_ROOTS` (comma-separated) | required |
| `--max-indexes` | `STRUKTURA_MCP_MAX_INDEXES` | `16` |
| `--session-timeout` | — | `30m` |
| `--watch-interval` | `STRUKTURA_MCP_WATCH_INTERVAL` | `0` (disabled) |
| `--watch-max-paths` | `STRUKTURA_MCP_WATCH_MAX_PATHS` | `200` |
| `--max-pool-bytes` | `STRUKTURA_MCP_MAX_POOL_BYTES` | `512 MiB` |
| `--max-concurrent-calls` | `STRUKTURA_MCP_MAX_CONCURRENT_CALLS` | `4` |
| `--cache-max-bytes` | `STRUKTURA_MCP_CACHE_MAX_BYTES` | library default (`512 MiB`) |
| `--semantic-url` | `STRUKTURA_MCP_SEMANTIC_URL` | disabled |
| `--semantic-token` | `STRUKTURA_MCP_SEMANTIC_TOKEN` | empty |
| `--embeddings-file` | `STRUKTURA_MCP_EMBEDDINGS_FILE` | empty (disabled) |

Local stdio also reads `STRUKTURA_MCP_MAX_INDEXES`,
`STRUKTURA_MCP_WATCH_INTERVAL`, and the optional semantic provider variables. A
positive watch interval starts one optional background polling watcher per
pooled index that calls `Index.RefreshPaths` for changed/deleted files and
updates the snapshot without full rediscovery.

Behavior:

- `POST /mcp` (and Streamable HTTP session requests) require
  `Authorization: Bearer <token>` on every request. Failures return `401` with
  `WWW-Authenticate: Bearer realm="struktura"`.
- `GET`/`HEAD /healthz` is unauthenticated and returns `200 ok\n`.
- `GET /metrics` (bearer-protected) exposes Prometheus counters/gauges for
  pooled index count/capacity, estimated/max pool bytes, evictions, max
  concurrent calls, and watcher polls, refreshes, refreshed paths, and errors.
- Missing `root` on remote HTTP returns `root is required`; it never falls
  back to the server cwd.
- Allowed roots are canonicalized with symlink resolution, deduplicated at
  startup, and requested roots are canonicalized and checked to be equal to or
  under an allowed root before any library call.
- Requested roots may be allowed roots or subdirectories under them. Symlink
  escapes and sibling-prefix paths are rejected.
- Idle MCP sessions close after `--session-timeout`; graceful shutdown closes
  pooled indexes after in-flight references release.
- Pool eviction is weighted by estimated index memory footprint as well as
  entry count, and concurrent index operations are bounded by
  `--max-concurrent-calls`. Watcher polls refresh at most
  `--watch-max-paths` changed paths per tick and defer the rest to later polls
  so repeated `RefreshPaths` calls stay bounded.
- Per-index disk parse caches are pruned oldest-first after writes when
  `--cache-max-bytes` (or the library default) is exceeded.

### Protocol behavior

- Every tool declares `readOnlyHint: true`, `idempotentHint: true`, and
  `openWorldHint: false` annotations with a display title.
- Tool calls emit monotonic progress notifications when the client sends
  `_meta.progressToken`; calls without a token produce no notifications.
- Successful tool responses preserve the full typed response in MCP
  `structuredContent` while returning a compact budget-aligned text rendering
  to the model (for example tab-separated search/outline rows and Markdown-like
  context headers) to cut JSON-key overhead in model context.
- Canceled requests or disconnected clients cancel handler contexts and
  semaphore waits; the shared session and index pool remain usable for later
  calls.
- `struktura-mcp init` generates local stdio configs for Claude Desktop/Code,
  Cursor, VS Code, Codex, and OpenCode; see
  [`docs/host-compatibility.md`](docs/host-compatibility.md).
- Reproducible protocol and host-config launch checks run via
  `./scripts/protocol_conformance.sh` and the CI `conformance` job; see
  [`docs/protocol-conformance.md`](docs/protocol-conformance.md).
- Retrieval-quality and token/latency budgets are enforced in CI by
  `./scripts/eval_gate.sh` and the `retrieval-gates` job; see
  [`docs/retrieval-gates.md`](docs/retrieval-gates.md).
- Optional developer-machine real-host CLI checks run via
  `./scripts/host_cli_smoke.sh` using temporary home/project directories; CI
  remains hermetic.

### Generic Streamable HTTP client

Endpoint: `https://mcp.example.com/mcp` (or `http://127.0.0.1:8765/mcp`
locally). Send the bearer token and both accept types:

```bash
curl -i https://mcp.example.com/mcp \
  -H "Authorization: Bearer $STRUKTURA_HTTP_TOKEN" \
  -H "Content-Type: application/json" \
  -H "Accept: application/json, text/event-stream" \
  -d '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26","capabilities":{},"clientInfo":{"name":"curl","version":"1.0.0"}}}'
```

Echo the `Mcp-Session-Id` response header on follow-up requests (`tools/list`,
`tools/call`). Remote-capable hosts (Claude Code, Cursor, VS Code) accept the
same URL plus an `Authorization: Bearer ...` header; for example in Claude
Code:

```bash
claude mcp add --transport http struktura https://mcp.example.com/mcp \
  --header "Authorization: Bearer $STRUKTURA_HTTP_TOKEN"
```

### Deployment assets

- [`deploy/Dockerfile`](deploy/Dockerfile) — multi-stage distroless image for
  `struktura-mcp-http`.
- [`deploy/nginx.conf.example`](deploy/nginx.conf.example) — TLS reverse proxy
  preserving auth and SSE streaming.
- [`deploy/kubernetes.yaml`](deploy/kubernetes.yaml) — Deployment/Service with
  health probes and read-only repository mount.
- [`deploy/README.md`](deploy/README.md) — container flags, health/readiness
  notes, and build commands.
- [`.github/workflows/release.yml`](.github/workflows/release.yml) — prebuilt
  cross-platform binaries, checksums, GitHub release, and GHCR image publish.
- [`docs/host-compatibility.md`](docs/host-compatibility.md) — host config
  matrix, protocol annotations/progress/cancellation notes.
- [`docs/protocol-conformance.md`](docs/protocol-conformance.md) — reproducible
  conformance script, host-config launch smoke coverage, and CI job notes.
- [`docs/retrieval-gates.md`](docs/retrieval-gates.md) — corpus retrieval,
  token, and latency gate thresholds enforced by CI.
- [`docs/real-corpus-evaluation.md`](docs/real-corpus-evaluation.md) — optional
  external real-corpus recipe, report comparator, `scripts/langreport`
  language-coverage gate report, and release cadence.

## Model workflow

The tools support progressive zoom while keeping token use bounded:

1. `generate_repo_map` to orient in an unknown repository.
2. `search_symbols` (tokenized/BM25 lexical, deterministic `vector`, or
   `hybrid`) or `file_outline` to locate symbols and files.
3. `neighborhood` with optional `chat_files`, `changed_files`, or
   `git_changed` to inspect callers/callees/dependencies.
4. `symbol_body` for exact definition lines, or `build_context` for a
   token-budgeted cross-file package around a query/target.
5. `impact_analysis` to find reverse callers and related tests before editing.
6. Pass `refresh_paths` to incrementally refresh changed files before a query,
   or re-run map/neighborhood with changed-file hints to see local edits.

## Security notes

- Library containment (`EvalSymlinks` under canonical root) and the default
  1 MiB per-file read cap remain defense in depth behind the HTTP root guard.
- Terminate TLS at a trusted reverse proxy or service mesh; do not expose the
  plain HTTP listener directly to untrusted networks.
- Never commit tokens, `.env` files, or built binaries.
- Remote HTTP rejects non-empty `query_override_dir` and always uses the
  embedded query set; local stdio enables them for trusted callers. If
  you must change this, set `AllowQueryOverrideDir` explicitly in the adapter
  pool options and document the trust boundary.
- Follow-up hardening consideration: `cache_dir` remains caller-controlled
  within the server process permissions; constrain it before exposing the
  server to untrusted clients.

## Precision sidecar and semantic provider

- Place an optional `.struktura/precision.json` under a repository root (or set
  `IndexOptions.PrecisionIndexPath`) with exact references from an LSP/SCIP
  bridge:

```json
{
  "version": "1",
  "references": [
    {"file": "src/caller.ts", "line": 12, "symbol": "Target", "target_file": "src/target.ts", "weight": 1}
  ]
}
```

Exact edges are merged into the graph and appear in neighborhood results with
`confidence: "exact"`; tree-sitter-derived edges remain `confidence: "inferred"`.
The sidecar is optional and invalidates persistent snapshots when its content
changes.

- A Go precision exporter is available in the Struktura repository:

```bash
go run github.com/alecnm/struktura/cmd/struktura-precision-export@v0.8.1 -root /path/to/go-module
```

It writes `.struktura/precision.json` with exact local/package function calls
plus conservative method calls (receiver/parameter/composite/constructor-return
type inference). Use repeatable `-import <file>` to merge external
LSP/SCIP-bridge JSON with the same schema (or `-skip-go` to only normalize/merge
imports).

- `IndexOptions.SemanticProvider` is an optional library hook accepting
  `Search(ctx, query, limit) ([]model.SearchItem, error)` for external/local
  semantic search. `mode: "hybrid"` fuses BM25 lexical results, deterministic
  local vector similarity, and provider candidates; provider failures degrade
  to warnings instead of failing the query. No model credentials or model
  loops live in this repository; default MCP behavior remains deterministic.

- For MCP hosts, configure either a local/offline embeddings file via
  `STRUKTURA_MCP_EMBEDDINGS_FILE` (or HTTP `--embeddings-file`) or an HTTP
  provider via `STRUKTURA_MCP_SEMANTIC_URL` (and optional token) / `--semantic-url`
  / `--semantic-token`. The HTTP provider contract is JSON POST
  `{"query":"...","limit":N}` returning `{"items":[...]}` or a bare array of
  SearchItem JSON objects. The embeddings file uses Struktura's
  `EmbeddingIndex` format (`version`, `dimensions`, `entries` with `file`,
  optional `symbol`/`line`/`kind`/`tag_kind`, and `vector`) and uses the
  built-in deterministic `HashQueryEmbedder` by default. Leave both unset to
  keep hybrid mode local/deterministic.
- The Go precision exporter supports `-import` with native precision JSON,
  SCIP JSON, LSIF JSONL, and PrecisionReference JSONL in addition to the Go
  AST exporter.

## Known limitations

- **Vue SFCs are indexed through their `<script>` blocks and template component
  references.** Template expressions/interpolations are not parsed into
  symbols yet, and component `props`/`emits` are only reflected through script
  symbols/macro calls.
- **`vector` mode is deterministic, not embedding-based.** It is fast and
  useful for concept-like queries on codebases with clear domain terms, but
  broad queries can rank generic build/config/test files highly. Prefer
  `lexical` for exact symbol names and `vector` for domain phrases.
- **Large or non-source repositories need `ignore_dirs` and token budgets.**
  Very large Python/Node/PHP monorepos can take seconds on the first index
  build; subsequent queries reuse the pooled index. Large files (>1 MiB) and
  unsupported extensions are skipped with warnings.
- **Persistent `cache_dir` helps search snapshot load, but per-file cache reads
  can slow warm repo-map generation** on thousands of files; benchmark with
  `scripts/eval` before enabling it on large repos.

## Development

```bash
gofmt -l ./cmd ./internal ./scripts
go test -race ./... -count=1
go vet ./...
go build ./cmd/struktura-mcp ./cmd/struktura-mcp-http ./scripts/eval
git diff --check
```

CI runs the same checks against the pinned public Struktura module and needs no
repository secrets.

Optional local compatibility checks against a sibling Struktura checkout (set
`STRUKTURA_UPSTREAM` to point elsewhere) are collected in
`./scripts/release-check.sh`.

## Documentation

- [`docs/mcp-architecture.md`](docs/mcp-architecture.md) — architecture,
  transport split, AI-model integration flow, security/operations.
- [`docs/release.md`](docs/release.md) — versioning policy and release
  checklist.
- [`docs/roadmap.md`](docs/roadmap.md) — search, context, token-efficiency,
  resource-usage, and maturity roadmap.
- [`docs/benchmark-corpus.md`](docs/benchmark-corpus.md) — fixed task corpus
  comparing `build_context`/search/impact against a literal-search and
  full-file-read baseline.
- [`docs/agent-eval.md`](docs/agent-eval.md) — live-agent task-answer
  evaluation runner (`-agent-cmd`) for baseline vs MCP-enabled agents.
- [`docs/agent-eval-results.md`](docs/agent-eval-results.md) — real-repository
  baseline vs MCP results, tool attribution, and findings.
- [`docs/retrieval-eval-results.md`](docs/retrieval-eval-results.md) — search
  Recall@k/NDCG@10 and `build_context` before/after retrieval results.
- [`docs/scale-eval-results.md`](docs/scale-eval-results.md) — 2k/20k-file
  scale, cache, RSS, and pool/resource measurements.
- [`docs/precision-sidecar.md`](docs/precision-sidecar.md) — precision sidecar
  schema and LSP/SCIP bridge merge workflow.
- [`CHANGELOG.md`](CHANGELOG.md) — release notes.
- [`CONTRIBUTING.md`](CONTRIBUTING.md) — development workflow and checks.
- [`SECURITY.md`](SECURITY.md) — vulnerability reporting.

## License

MIT — see [`LICENSE`](LICENSE).

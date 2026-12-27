# MCP Architecture Plan

## Status

This repository is the dedicated MCP server project. The shared adapter, root
guard, version package, and both transport binaries are implemented here and
released as `v0.8.1`. `go.mod` pins tagged `github.com/alecnm/struktura v0.8.1`
with no local `replace`; see [`docs/release.md`](release.md) for versioning and
release policy.

## Recommendation: one MCP repository, two binaries

Use `github.com/alecnm/struktura-mcp` as the single MCP server module (lowercase
module path, matching the upstream `github.com/alecnm/struktura` convention; the
GitHub repository is `Alecnm/Struktura-mcp`):

```text
struktura-mcp/
  go.mod                 // requires github.com/alecnm/struktura vX.Y.Z
  internal/adapter/      // shared tool schemas + handlers + index pool
  internal/rootguard/    // allowed-root policy
  internal/version/      // build metadata for this module
  cmd/struktura-mcp/     // local stdio binary + init config generator (Claude Desktop, IDE hosts)
  cmd/struktura-mcp-http/ // remote streamable HTTP binary (hosted/team)
  deploy/                // Dockerfile, proxy examples, Kubernetes manifest
  .github/workflows/     // test, vet, build, container/release
```

Why put both transports in the MCP repository:

1. **One tool contract implementation.** Both binaries use the same
   `internal/adapter` schemas, argument validation, pool lifecycle, and handlers.
   There is no stdio/HTTP schema drift.
2. **Structure boundary matches ownership.** `github.com/alecnm/struktura`
   stays a transport-agnostic library and CLI. The MCP repository owns MCP
   protocol, auth, deployment, sessions, and client compatibility.
3. **Independent release cadence.** MCP releases can update MCP SDK, auth, or
   transport behavior without republishing the library, and pin a compatible
   Struktura version in `go.mod`.
4. **Still easy for local users.** `go install
   github.com/alecnm/struktura-mcp/cmd/struktura-mcp@latest` remains a single
   command, and local/remote install from the same tagged release.
5. **Independent CI.** The MCP repository runs adapter contract tests against
   its pinned Struktura dependency plus HTTP/auth/root-policy tests; the
   library repository keeps `go test -race`, parity, precision gate, CLI tests,
   and release builds.

If keeping `cmd/struktura-mcp` in the library repository is preferred during a
transition period, keep the **remote** binary in the separate MCP repository
and keep the library's stdio adapter as a thin wrapper over the same shared
contract. Do not duplicate tool handler logic across repositories. The clean
end state is one MCP repository.

### Handling both delivery modes

| Concern | Local stdio (`struktura-mcp`) | Remote HTTP (`struktura-mcp-http`) |
|---|---|---|
| Transport | MCP stdio | MCP Streamable HTTP at `/mcp` |
| Host | Claude Desktop/Code, Cursor, VS Code, Codex, local agents | Hosted agents, team services, remote clients |
| Auth | OS/local process boundary; no token required | Required bearer token; TLS/SSO/mTLS via reverse proxy |
| Root scope | Caller-selected local root (library containment/size caps still apply) | Canonicalized allowed-root policy (`--allow-root` / `STRUKTURA_HTTP_ALLOWED_ROOTS`) |
| Indexes | One bounded LRU pool per process | Shared bounded LRU pool per process; multi-root keyed by root/options |
| Lifecycle | Process lifetime; no long-lived daemon required | Graceful shutdown closes pool; session timeout closes idle sessions |
| Tools | Same registered tools | Same registered tools |

Shared adapter responsibilities in `internal/adapter`:

- Tool names, descriptions, and JSON argument schemas.
- Tool handlers translating MCP arguments into `repomap.Input` /
  `model.*Request` values.
- Response mapping from `pkg/repomap` results (`MapResult`, `Report`,
  `NeighborhoodResponse`, `SearchSymbolsResponse`, `FileOutlineResponse`,
  `SymbolBodyResponse`).
- Bounded `repomap.Index` LRU pool keyed by root, max file size, normalized
  ignore dirs, cache dir, and refresh TTL, with refcounted close-on-release.
- Error mapping: library errors become MCP tool results with `isError: true`.

Transport-only responsibilities:

- `cmd/struktura-mcp`: stdio transport and process signals.
- `cmd/struktura-mcp-http`: HTTP server/mux, bearer middleware, `/healthz`,
  allowed-root guard, session timeout, deployment configuration, and metrics.
- Root guard runs before any library call in the remote binary; the library
  still enforces per-file containment and read-size caps as defense in depth.

## How the MCP repository uses Struktura with AI models

### Boundary and dependency direction

```text
AI model (Claude/GPT/etc. inside an MCP host)
        │  MCP tools/call over stdio or Streamable HTTP
        ▼
MCP host/client (Claude Code, Claude Desktop, Cursor, VS Code, Codex, …)
        │  MCP protocol
        ▼
struktura-mcp repository (thin adapter; no LLM calls)
        │  Go imports: github.com/alecnm/struktura/pkg/repomap
        │             github.com/alecnm/struktura/pkg/model
        ▼
Struktura library (discovery, tree-sitter parser, cache, graph, rank,
                   token budget, render, query APIs)
```

- The MCP server does **not** call an AI model and does not hold model API
  keys. The MCP host/model loop decides which tools to call and interprets the
  returned structured context.
- The MCP server only translates protocol messages into deterministic
  `pkg/repomap` calls. All ranking, parsing, cache, graph, and containment
  behavior stays in the library.
- The MCP repository pins a tagged Struktura version in `go.mod`; contract
  tests compile against that version. Upgrading Struktura is a deliberate MCP
  release dependency update with golden response assertions.

### Tool contracts exposed to AI models

The model sees tool names, descriptions, and JSON schemas derived from the
adapter. Arguments map directly to library contracts in `pkg/model`:

| Tool | Library call | Model use |
|---|---|---|
| `generate_repo_map` | `repomap.GenerateRepoMap` | Orientation; token-bounded map with changed/chat hints |
| `search_symbols` | `Index.SearchSymbolsWithMode` | Locate symbols/files (`lexical`, `vector`, or `hybrid` mode) |
| `file_outline` | `Index.FileOutline` | Inspect file definitions and line ranges |
| `neighborhood` | `Index.NeighborhoodWithRequest` | Callers/callees/dependencies with chat/changed hints |
| `symbol_body` | `Index.SymbolBody` | Surgical read of one definition range |
| `build_context` | `Index.BuildContext` | Token-budgeted cross-file context package with detail levels |
| `impact_analysis` | `Index.ImpactAnalysis` | Reverse caller impact and related test files |

Every response carries token accounting/truncation or structured items, and
errors return MCP `isError: true` text so the model can recover (for example,
fix an invalid hop count or forbidden root).

### Typical model workflow

1. The host advertises the tools over MCP. The model starts with
   `generate_repo_map` or `search_symbols` to orient in an unknown repository.
2. The model narrows with `search_symbols` (or `file_outline`) and can request
   `file_outline` for a single file before reading bodies.
3. The model calls `neighborhood` to understand callers/callees/impact,
   optionally passing `chat_files`/`changed_files`/`git_changed`.
4. The model calls `symbol_body` for exact definition lines only where needed.
5. The model edits code using the gathered deterministic context; a later
   `generate_repo_map` / `neighborhood` call with changed-file hints reflects
   the local edits.

This is progressive zoom: Level 0 map → search/outline → Level 1 neighborhood
→ Level 2 symbol body, keeping token use bounded at every step.

### Local vs remote request flow

**Local stdio**

1. Host launches `struktura-mcp` as a child process.
2. Host sends `initialize`, `tools/list`, then `tools/call` over stdin/stdout.
3. Adapter calls `repomap` with the requested local root; library applies
   containment, size caps, cache, and deterministic ranking.
4. Structured JSON flows back over stdio to the host/model.

**Remote HTTP**

1. Client sends MCP JSON-RPC to `POST /mcp` with
   `Authorization: Bearer <token>` and `Mcp-Session-Id` after initialize.
2. Bearer middleware authenticates every request (TLS terminated at a trusted
   reverse proxy or service mesh).
3. Adapter validates the requested `root` is equal to or under an allowed
   canonical root before any `repomap` call.
4. The shared adapter pool reuses bounded `repomap.Index` instances per root
   configuration and returns the same structured results as stdio.
5. `GET /healthz` provides an unauthenticated liveness check for load balancers.

## Security and operations checklist

- Keep `pkg/repomap` and `pkg/model` free of MCP SDK/auth/deployment concerns.
- Require non-empty remote bearer token and at least one allowed root; fail
  startup when missing.
- Canonicalize allowed roots once at startup and re-check roots per tool call.
- Reject non-empty `query_override_dir` on remote HTTP; only trusted local
  stdio may enable custom query directories.
- Keep library containment (`EvalSymlinks` under canonical root) and 1 MiB
  default read cap as defense in depth.
- Bound index pools by entry count (`STRUKTURA_MCP_MAX_INDEXES`, default 16)
  and estimated memory footprint (`STRUKTURA_MCP_MAX_POOL_BYTES`, default
  512 MiB), cap concurrent pooled index operations
  (`STRUKTURA_MCP_MAX_CONCURRENT_CALLS`, default 4), cap per-index disk caches
  (`STRUKTURA_MCP_CACHE_MAX_BYTES`, default 512 MiB), cap concurrent HTTP
  sessions, set read-header/idle timeouts, and close indexes only after
  in-flight references release.
- Bound watcher work per poll (`STRUKTURA_MCP_WATCH_MAX_PATHS`, default 200)
  and defer remaining changed paths to subsequent polls.
- Log request metadata/errors without source bodies or tokens; expose metrics
  for tool latency, cache/refresh hits, active sessions, and pool size.
- Run MCP repository CI with `go test -race`, adapter golden tests, HTTP
  auth/root tests, `go vet`, `go build`, and container smoke tests against the
  pinned Struktura version.
- Release MCP binaries and container images with semantic versions that declare
  the required `struktura` module version and MCP protocol version.

## Verification Matrix

- `go test -race ./... -count=1` exercises adapter contracts, stdio/HTTP
  transports, auth, root policy, session handling, and pool lifecycle.
- `gofmt -l ./cmd ./internal ./scripts`, `go vet ./...`, and
  `go build ./cmd/struktura-mcp ./cmd/struktura-mcp-http ./scripts/eval` run in
  CI.
- Struktura core checks remain in the library repository: race tests, parity
  suite, precision gate, build, and vet against the pinned release.

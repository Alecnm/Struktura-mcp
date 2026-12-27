# Protocol Conformance and Host Smoke Tests

`./scripts/protocol_conformance.sh` is the reproducible local and CI check for
the MCP contract and generated host configs. The `conformance` job in
[`.github/workflows/ci.yml`](../.github/workflows/ci.yml) runs the same script.

## What the suite checks

1. **Shared adapter contract**
   - Server identity/version from the shared adapter.
   - `tools/list` schema, descriptions, and all seven tool names.
   - Read-only/idempotent/closed-world annotations with display titles.
   - Progress notifications driven by `_meta.progressToken`.
   - Canceled calls return without breaking the session, and canceled contexts
     release concurrency permits before index open.
   - Tool/argument/policy errors are MCP tool results with `isError: true`.
   - Successful results keep full typed data in `structuredContent` and use
     compact text content for the model; tests verify both representations.
   - Concurrent calls share the bounded pooled index.
2. **Local stdio host-config smoke**
   - Generates a config with `struktura-mcp init` for every supported host:
     Claude Desktop, Claude Code, Cursor, VS Code, Codex, and OpenCode.
   - Parses each generated config (JSON or TOML), then launches the real
     compiled `struktura-mcp` binary with exactly the configured command, args,
     environment, or working directory.
   - Connects as an MCP client, lists all seven tools, and calls `search_symbols`
     without `root` so the config's root wiring must work (env for JSON/TOML
     hosts, `cwd` for OpenCode).
   - Also runs the stdio subprocess integration test.
3. **Remote Streamable HTTP**
   - Real `struktura-mcp-http` subprocess initialize/call/shutdown.
   - Multi-root tool calls, bearer auth failures/health endpoint, and allowed
     root enforcement.

The host smoke test validates the generated configuration shapes and launches
the real server process for each host; it does not automate the host desktop or
editor UI. Host UI behavior remains owned by each host.

## Run locally

```bash
./scripts/protocol_conformance.sh
```

The main CI `test` job additionally runs `go test -race ./... -count=1`,
formatting, vet, and build checks.

For an optional real-host CLI check on a developer machine (not CI), run
`./scripts/host_cli_smoke.sh`; it uses temporary home/project directories so it
never edits real host configs. See
[`host-compatibility.md`](host-compatibility.md#optional-developer-machine-host-cli-smoke).

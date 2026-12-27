package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestRunInitHosts(t *testing.T) {
	t.Parallel()

	command := "/usr/local/bin/struktura-mcp"
	root := "/srv/repos"
	tests := []struct {
		host string
		want []string
	}{
		{"claude-desktop", []string{`"mcpServers"`, `"command": "/usr/local/bin/struktura-mcp"`, `"STRUKTURA_MCP_DEFAULT_ROOT": "/srv/repos"`}},
		{"claude-code", []string{`"mcpServers"`, `"/usr/local/bin/struktura-mcp"`}},
		{"cursor", []string{`"mcpServers"`, `"/usr/local/bin/struktura-mcp"`}},
		{"vscode", []string{`"servers"`, `"type": "stdio"`, `"/usr/local/bin/struktura-mcp"`}},
		{"opencode", []string{`"$schema": "https://opencode.ai/config.json"`, `"servers"`, `"cwd": "/srv/repos"`, `"protocol": "legacy"`, `"codemode": false`}},
		{"codex", []string{`[mcp_servers.struktura]`, `command = "/usr/local/bin/struktura-mcp"`, `args = []`, `[mcp_servers.struktura.env]`, `STRUKTURA_MCP_DEFAULT_ROOT = "/srv/repos"`}},
	}
	for _, tc := range tests {
		tc := tc
		t.Run(tc.host, func(t *testing.T) {
			t.Parallel()
			var out, errOut bytes.Buffer
			err := runInit([]string{"--host", tc.host, "--command", command, "--root", root}, &out, &errOut)
			if err != nil {
				t.Fatalf("runInit returned error: %v (stderr=%s)", err, errOut.String())
			}
			text := out.String()
			for _, want := range tc.want {
				if !strings.Contains(text, want) {
					t.Errorf("output missing %q:\n%s", want, text)
				}
			}
			if tc.host != "codex" {
				var decoded map[string]any
				if err := json.Unmarshal(out.Bytes(), &decoded); err != nil {
					t.Fatalf("output is not valid JSON: %v\n%s", err, text)
				}
			}
		})
	}
}

func TestRunInitAllAndList(t *testing.T) {
	t.Parallel()

	var out, errOut bytes.Buffer
	if err := runInit([]string{"--host", "all", "--command", "/bin/struktura-mcp"}, &out, &errOut); err != nil {
		t.Fatalf("runInit all returned error: %v", err)
	}
	text := out.String()
	for _, want := range []string{
		"# Claude Desktop", "# Claude Code", "# Cursor", "# VS Code", "# Codex", "# OpenCode",
		"[mcp_servers.struktura]", "https://opencode.ai/config.json",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("all output missing %q", want)
		}
	}
	// No root flag: env maps and Codex env table are omitted; OpenCode uses cwd ".".
	if strings.Contains(text, "STRUKTURA_MCP_DEFAULT_ROOT") {
		t.Errorf("unexpected default root env in output:\n%s", text)
	}
	if !strings.Contains(text, `"cwd": "."`) {
		t.Errorf("opencode output missing default cwd:\n%s", text)
	}

	out.Reset()
	if err := runInit([]string{"--list"}, &out, &errOut); err != nil {
		t.Fatalf("runInit list returned error: %v", err)
	}
	for _, host := range initHostOrder {
		if !strings.Contains(out.String(), host) {
			t.Errorf("list output missing host %q:\n%s", host, out.String())
		}
	}
}

func TestRunInitRejectsInvalidInput(t *testing.T) {
	t.Parallel()

	for _, args := range [][]string{
		{"--host", "unknown"},
		{"--host", ""},
		{"--name", "bad name"},
		{"--command", " "},
		{"extra"},
	} {
		var out, errOut bytes.Buffer
		if err := runInit(args, &out, &errOut); err == nil {
			t.Errorf("runInit(%v) returned nil error", args)
		}
	}
}

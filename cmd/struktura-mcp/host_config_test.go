package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type hostLaunchSpec struct {
	command string
	args    []string
	env     map[string]string
	cwd     string
}

func TestHostConfigLaunchSmoke(t *testing.T) {
	bin := buildStdioBinary(t)
	root := writeStdioFixture(t)

	for _, host := range initHostOrder {
		host := host
		t.Run(host, func(t *testing.T) {
			var out, errOut bytes.Buffer
			if err := runInit([]string{"--host", host, "--command", bin, "--root", root}, &out, &errOut); err != nil {
				t.Fatalf("runInit(%s): %v (stderr=%s)", host, err, errOut.String())
			}
			spec := parseHostLaunchSpec(t, host, out.String())
			if spec.command != bin {
				t.Fatalf("command = %q, want %q", spec.command, bin)
			}
			if host == "opencode" {
				if spec.cwd != root {
					t.Fatalf("opencode cwd = %q, want %q", spec.cwd, root)
				}
			} else if spec.env["STRUKTURA_MCP_DEFAULT_ROOT"] != root {
				t.Fatalf("%s env root = %q, want %q (config:\n%s)", host, spec.env["STRUKTURA_MCP_DEFAULT_ROOT"], root, out.String())
			}

			cmd := exec.Command(spec.command, spec.args...)
			if host == "opencode" {
				cmd.Dir = spec.cwd
			} else {
				// Launch from an unrelated empty cwd so only the generated
				// config's env root can satisfy root-less tool calls.
				cmd.Dir = t.TempDir()
			}
			cmd.Env = append(cmd.Env, os.Environ()...)
			for key, value := range spec.env {
				cmd.Env = append(cmd.Env, key+"="+value)
			}

			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			client := mcp.NewClient(&mcp.Implementation{Name: "host-config-smoke-" + host, Version: "1.0.0"}, nil)
			session, err := client.Connect(ctx, &mcp.CommandTransport{Command: cmd}, nil)
			if err != nil {
				t.Fatalf("connect via generated %s config: %v", host, err)
			}
			defer func() { _ = session.Close() }()

			listRes, err := session.ListTools(ctx, nil)
			if err != nil {
				t.Fatalf("ListTools via %s config: %v", host, err)
			}
			if len(listRes.Tools) != 7 {
				t.Fatalf("tools via %s config = %d, want 7", host, len(listRes.Tools))
			}
			res, err := session.CallTool(ctx, &mcp.CallToolParams{
				Name:      "search_symbols",
				Arguments: map[string]any{"query": "Target"},
			})
			if err != nil {
				t.Fatalf("CallTool via %s config: %v", host, err)
			}
			if res.IsError {
				t.Fatalf("search_symbols via %s config returned error: %s", host, resultText(t, res))
			}
			if !strings.Contains(resultText(t, res), "target.go") {
				t.Fatalf("search_symbols via %s config did not use configured root:\n%s", host, resultText(t, res))
			}
		})
	}
}

func parseHostLaunchSpec(t *testing.T, host, rendered string) hostLaunchSpec {
	t.Helper()
	switch host {
	case "claude-desktop", "claude-code", "cursor":
		var doc struct {
			MCPServers map[string]struct {
				Command string            `json:"command"`
				Args    []string          `json:"args"`
				Env     map[string]string `json:"env"`
			} `json:"mcpServers"`
		}
		if err := json.Unmarshal([]byte(rendered), &doc); err != nil {
			t.Fatalf("decode %s config: %v\n%s", host, err, rendered)
		}
		entry, ok := doc.MCPServers["struktura"]
		if !ok {
			t.Fatalf("%s config missing struktura entry: %s", host, rendered)
		}
		return hostLaunchSpec{command: entry.Command, args: entry.Args, env: entry.Env}
	case "vscode":
		var doc struct {
			Servers map[string]struct {
				Type    string            `json:"type"`
				Command string            `json:"command"`
				Args    []string          `json:"args"`
				Env     map[string]string `json:"env"`
			} `json:"servers"`
		}
		if err := json.Unmarshal([]byte(rendered), &doc); err != nil {
			t.Fatalf("decode %s config: %v\n%s", host, err, rendered)
		}
		entry, ok := doc.Servers["struktura"]
		if !ok {
			t.Fatalf("%s config missing struktura entry: %s", host, rendered)
		}
		if entry.Type != "stdio" {
			t.Fatalf("%s server type = %q, want stdio", host, entry.Type)
		}
		return hostLaunchSpec{command: entry.Command, args: entry.Args, env: entry.Env}
	case "opencode":
		var doc struct {
			MCP struct {
				Servers map[string]struct {
					Type     string   `json:"type"`
					Command  []string `json:"command"`
					Cwd      string   `json:"cwd"`
					Protocol string   `json:"protocol"`
					Codemode bool     `json:"codemode"`
				} `json:"servers"`
			} `json:"mcp"`
		}
		if err := json.Unmarshal([]byte(rendered), &doc); err != nil {
			t.Fatalf("decode %s config: %v\n%s", host, err, rendered)
		}
		entry, ok := doc.MCP.Servers["struktura"]
		if !ok {
			t.Fatalf("%s config missing struktura entry: %s", host, rendered)
		}
		if entry.Type != "local" || entry.Protocol != "legacy" || entry.Codemode {
			t.Fatalf("unexpected opencode entry: %+v", entry)
		}
		if len(entry.Command) == 0 {
			t.Fatalf("opencode command is empty: %+v", entry)
		}
		return hostLaunchSpec{command: entry.Command[0], args: entry.Command[1:], cwd: entry.Cwd}
	case "codex":
		spec := hostLaunchSpec{env: map[string]string{}}
		for _, line := range strings.Split(rendered, "\n") {
			line = strings.TrimSpace(line)
			switch {
			case strings.HasPrefix(line, "command = "):
				value, err := strconv.Unquote(strings.TrimPrefix(line, "command = "))
				if err != nil {
					t.Fatalf("decode codex command: %v", err)
				}
				spec.command = value
			case line == "args = []":
				spec.args = nil
			case strings.HasPrefix(line, "STRUKTURA_MCP_DEFAULT_ROOT = "):
				value, err := strconv.Unquote(strings.TrimPrefix(line, "STRUKTURA_MCP_DEFAULT_ROOT = "))
				if err != nil {
					t.Fatalf("decode codex env: %v", err)
				}
				spec.env["STRUKTURA_MCP_DEFAULT_ROOT"] = value
			}
		}
		if spec.command == "" {
			t.Fatalf("codex config missing command:\n%s", rendered)
		}
		return spec
	default:
		t.Fatalf("unsupported host %q", host)
		return hostLaunchSpec{}
	}
}

func TestHostConfigLaunchUsesConfiguredRootPath(t *testing.T) {
	// Guard against accidental relative-root generation in host configs.
	root := t.TempDir()
	abs, err := filepath.Abs(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, host := range initHostOrder {
		var out, errOut bytes.Buffer
		if err := runInit([]string{"--host", host, "--command", "/bin/struktura-mcp", "--root", root}, &out, &errOut); err != nil {
			t.Fatalf("runInit(%s): %v", host, err)
		}
		if !strings.Contains(out.String(), abs) {
			t.Fatalf("%s config does not contain absolute root %q:\n%s", host, abs, out.String())
		}
	}
}

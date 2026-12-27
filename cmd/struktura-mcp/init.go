package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

var initHostOrder = []string{
	"claude-desktop",
	"claude-code",
	"cursor",
	"vscode",
	"codex",
	"opencode",
}

var initHostFiles = map[string]string{
	"claude-desktop": "claude_desktop_config.json",
	"claude-code":    ".mcp.json",
	"cursor":         ".cursor/mcp.json",
	"vscode":         ".vscode/mcp.json",
	"codex":          "~/.codex/config.toml",
	"opencode":       "opencode.jsonc",
}

type initConfig struct {
	hosts   []string
	name    string
	command string
	root    string
}

func runInit(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("struktura-mcp init", flag.ContinueOnError)
	fs.SetOutput(stderr)
	var (
		hosts   string
		name    string
		command string
		root    string
		list    bool
	)
	fs.StringVar(&hosts, "host", "claude-desktop", "MCP host config: "+strings.Join(initHostOrder, ", ")+", or all")
	fs.StringVar(&name, "name", "struktura", "server name in generated config")
	fs.StringVar(&command, "command", defaultInitCommand(), "path to the struktura-mcp binary")
	fs.StringVar(&root, "root", "", "optional default repository root (written to config)")
	fs.BoolVar(&list, "list", false, "list supported hosts and config file paths")
	fs.Usage = func() {
		fmt.Fprintln(stderr, "Usage: struktura-mcp init [--host <host>] [--name <name>] [--command <path>] [--root <path>]")
		fmt.Fprintln(stderr, "Generate a local stdio MCP server config snippet for a host.")
		fmt.Fprintln(stderr)
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("unexpected arguments: %s", strings.Join(fs.Args(), " "))
	}
	if list {
		for _, host := range initHostOrder {
			fmt.Fprintf(stdout, "%-15s %s\n", host, initHostFiles[host])
		}
		return nil
	}
	selected, err := parseInitHosts(hosts)
	if err != nil {
		return err
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return errors.New("server name must not be empty")
	}
	for _, r := range name {
		if !(r >= 'a' && r <= 'z') && !(r >= 'A' && r <= 'Z') && !(r >= '0' && r <= '9') && r != '-' && r != '_' {
			return fmt.Errorf("server name %q may contain only letters, digits, '-' and '_'", name)
		}
	}
	command = strings.TrimSpace(command)
	if command == "" {
		return errors.New("command must not be empty")
	}
	root = strings.TrimSpace(root)
	if root != "" {
		if abs, absErr := filepath.Abs(root); absErr == nil {
			root = abs
		}
	}
	cfg := initConfig{hosts: selected, name: name, command: command, root: root}
	return writeInitConfigs(stdout, cfg)
}

func defaultInitCommand() string {
	if exe, err := os.Executable(); err == nil && strings.TrimSpace(exe) != "" {
		return exe
	}
	return "struktura-mcp"
}

func parseInitHosts(raw string) ([]string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, errors.New("host must not be empty")
	}
	if raw == "all" {
		return append([]string(nil), initHostOrder...), nil
	}
	known := make(map[string]bool, len(initHostOrder))
	for _, host := range initHostOrder {
		known[host] = true
	}
	selected := make(map[string]bool)
	for _, entry := range strings.Split(raw, ",") {
		host := strings.ToLower(strings.TrimSpace(entry))
		if host == "" {
			continue
		}
		if host == "all" {
			for _, h := range initHostOrder {
				selected[h] = true
			}
			continue
		}
		if !known[host] {
			return nil, fmt.Errorf("unknown host %q (supported: %s, all)", host, strings.Join(initHostOrder, ", "))
		}
		selected[host] = true
	}
	if len(selected) == 0 {
		return nil, errors.New("at least one host is required")
	}
	ordered := make([]string, 0, len(selected))
	for _, host := range initHostOrder {
		if selected[host] {
			ordered = append(ordered, host)
		}
	}
	return ordered, nil
}

func writeInitConfigs(w io.Writer, cfg initConfig) error {
	for i, host := range cfg.hosts {
		if i > 0 {
			fmt.Fprintln(w)
		}
		if len(cfg.hosts) > 1 {
			fmt.Fprintf(w, "# %s — %s\n", initHostTitle(host), initHostFiles[host])
		}
		rendered, err := renderInitHost(host, cfg)
		if err != nil {
			return err
		}
		if _, err := io.WriteString(w, rendered); err != nil {
			return err
		}
	}
	return nil
}

func initHostTitle(host string) string {
	switch host {
	case "claude-desktop":
		return "Claude Desktop"
	case "claude-code":
		return "Claude Code"
	case "cursor":
		return "Cursor"
	case "vscode":
		return "VS Code"
	case "codex":
		return "Codex"
	case "opencode":
		return "OpenCode"
	default:
		return host
	}
}

type stdioServerJSON struct {
	Command string            `json:"command"`
	Args    []string          `json:"args"`
	Env     map[string]string `json:"env,omitempty"`
}

type vscodeServerJSON struct {
	Type    string            `json:"type"`
	Command string            `json:"command"`
	Args    []string          `json:"args"`
	Env     map[string]string `json:"env,omitempty"`
}

type opencodeServerJSON struct {
	Type     string   `json:"type"`
	Command  []string `json:"command"`
	Cwd      string   `json:"cwd"`
	Protocol string   `json:"protocol"`
	Codemode bool     `json:"codemode"`
}

type opencodeConfigJSON struct {
	Schema string                `json:"$schema"`
	MCP    opencodeMCPConfigJSON `json:"mcp"`
}

type opencodeMCPConfigJSON struct {
	Servers map[string]opencodeServerJSON `json:"servers"`
}

func initEnv(root string) map[string]string {
	if root == "" {
		return nil
	}
	return map[string]string{"STRUKTURA_MCP_DEFAULT_ROOT": root}
}

func renderInitHost(host string, cfg initConfig) (string, error) {
	args := []string{}
	switch host {
	case "claude-desktop", "claude-code", "cursor":
		payload := struct {
			MCPServers map[string]stdioServerJSON `json:"mcpServers"`
		}{
			MCPServers: map[string]stdioServerJSON{
				cfg.name: {Command: cfg.command, Args: args, Env: initEnv(cfg.root)},
			},
		}
		return marshalJSONLine(payload)
	case "vscode":
		payload := struct {
			Servers map[string]vscodeServerJSON `json:"servers"`
		}{
			Servers: map[string]vscodeServerJSON{
				cfg.name: {Type: "stdio", Command: cfg.command, Args: args, Env: initEnv(cfg.root)},
			},
		}
		return marshalJSONLine(payload)
	case "opencode":
		cwd := cfg.root
		if cwd == "" {
			cwd = "."
		}
		payload := opencodeConfigJSON{
			Schema: "https://opencode.ai/config.json",
			MCP: opencodeMCPConfigJSON{
				Servers: map[string]opencodeServerJSON{
					cfg.name: {
						Type:     "local",
						Command:  []string{cfg.command},
						Cwd:      cwd,
						Protocol: "legacy",
						Codemode: false,
					},
				},
			},
		}
		return marshalJSONLine(payload)
	case "codex":
		var b strings.Builder
		fmt.Fprintf(&b, "[mcp_servers.%s]\n", cfg.name)
		fmt.Fprintf(&b, "command = %s\n", strconv.Quote(cfg.command))
		b.WriteString("args = []\n")
		if cfg.root != "" {
			fmt.Fprintf(&b, "\n[mcp_servers.%s.env]\n", cfg.name)
			fmt.Fprintf(&b, "STRUKTURA_MCP_DEFAULT_ROOT = %s\n", strconv.Quote(cfg.root))
		}
		return b.String(), nil
	default:
		return "", fmt.Errorf("unsupported host %q", host)
	}
}

func marshalJSONLine(v any) (string, error) {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return "", err
	}
	return string(data) + "\n", nil
}

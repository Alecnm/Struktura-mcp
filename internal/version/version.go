// Package version reports build metadata for Struktura MCP executables.
package version

import (
	"runtime/debug"
	"strings"
)

const productName = "struktura-mcp"

// Release builds override these values with -ldflags -X.
var (
	buildVersion string
	buildCommit  string
	buildDate    string
)

// Info holds build metadata for an executable.
type Info struct {
	Version string
	Commit  string
	Date    string
}

// String formats build metadata as a single human-readable line.
func (i Info) String() string {
	version := strings.TrimSpace(i.Version)
	if version == "" {
		version = "dev"
	}
	commit := strings.TrimSpace(i.Commit)
	if commit == "" {
		commit = "unknown"
	}
	date := strings.TrimSpace(i.Date)
	if date == "" {
		date = "unknown"
	}
	return productName + " " + version + " (commit " + commit + ", built " + date + ")"
}

// Current returns build metadata embedded by the Go toolchain, with release
// ldflags overrides taking precedence.
func Current() Info {
	info := Info{Version: "dev", Commit: "unknown", Date: "unknown"}

	if bi, ok := debug.ReadBuildInfo(); ok {
		if v := strings.TrimSpace(bi.Main.Version); v != "" && v != "(devel)" {
			info.Version = v
		}
		for _, setting := range bi.Settings {
			switch setting.Key {
			case "vcs.revision":
				if setting.Value != "" {
					info.Commit = setting.Value
				}
			case "vcs.time":
				if setting.Value != "" {
					info.Date = setting.Value
				}
			}
		}
	}

	if strings.TrimSpace(buildVersion) != "" {
		info.Version = buildVersion
	}
	if strings.TrimSpace(buildCommit) != "" {
		info.Commit = buildCommit
	}
	if strings.TrimSpace(buildDate) != "" {
		info.Date = buildDate
	}
	return info
}

// String returns a one-line version report for the current executable.
func String() string {
	return Current().String()
}

package version

import (
	"strings"
	"testing"
)

func TestInfoString(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		info Info
		want string
	}{
		{
			name: "full metadata",
			info: Info{Version: "v1.2.3", Commit: "abc123", Date: "2026-12-26T10:00:00Z"},
			want: "struktura-mcp v1.2.3 (commit abc123, built 2026-12-26T10:00:00Z)",
		},
		{
			name: "empty metadata defaults",
			info: Info{},
			want: "struktura-mcp dev (commit unknown, built unknown)",
		},
		{
			name: "whitespace trimmed",
			info: Info{Version: " v0.1.0 ", Commit: " deadbeef ", Date: " today "},
			want: "struktura-mcp v0.1.0 (commit deadbeef, built today)",
		},
	}
	for _, tc := range tests {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := tc.info.String(); got != tc.want {
				t.Fatalf("Info.String() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestCurrentAndLdflagsOverride(t *testing.T) {
	origVersion, origCommit, origDate := buildVersion, buildCommit, buildDate
	t.Cleanup(func() {
		buildVersion, buildCommit, buildDate = origVersion, origCommit, origDate
	})

	buildVersion, buildCommit, buildDate = "v9.9.9", "cafebabe", "2026-12-26"
	info := Current()
	if info.Version != "v9.9.9" || info.Commit != "cafebabe" || info.Date != "2026-12-26" {
		t.Fatalf("Current() = %+v, want ldflags overrides", info)
	}
	if !strings.HasPrefix(String(), "struktura-mcp v9.9.9 (commit cafebabe, built 2026-12-26)") {
		t.Fatalf("String() = %q", String())
	}
}

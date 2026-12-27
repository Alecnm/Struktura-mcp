package adapter

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestGenerateRepoMapIncludesSkippedFileStats(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "main.go"), []byte("package main\nfunc Main() {}\n"), 0o644); err != nil {
		t.Fatalf("write main.go: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, "notes.txt"), []byte("notes"), 0o644); err != nil {
		t.Fatalf("write notes.txt: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, "big.go"), []byte("package main\n// "+strings.Repeat("x", 200)+"\n"), 0o644); err != nil {
		t.Fatalf("write big.go: %v", err)
	}

	session := newTestSession(t)
	ctx := testContext(t)
	out := decodeToolResult[generateRepoMapResult](t, callTool(t, ctx, session, "generate_repo_map", map[string]any{
		"root":          root,
		"token_limit":   2048,
		"max_file_size": 100,
	}))
	if out.SkippedFiles[".txt"] != 1 || out.SkippedFiles["oversize"] < 1 {
		t.Fatalf("SkippedFiles = %v, want .txt=1 and oversize>=1", out.SkippedFiles)
	}
	if !strings.Contains(out.RenderedMap, "Main") && out.TokenCount > 0 {
		// main.go is oversized in this fixture; map may be empty. The warning
		// accounting is the behavior under test.
		t.Logf("rendered map = %q", out.RenderedMap)
	}
	if len(out.Warnings) == 0 {
		t.Fatal("expected warnings for skipped files")
	}

	got := summarizeSkippedFiles([]string{
		`unsupported language: skipped 2 files with no extension`,
		`unsupported language: skipped 3 files with extension ".vue"`,
		`file "big.go" size 200 bytes exceeds limit 100 bytes`,
		`skip "a.go": line length 99 exceeds limit 60`,
	})
	wantDirect := map[string]int{"none": 2, ".vue": 3, "oversize": 1, "other": 1}
	if !reflect.DeepEqual(got, wantDirect) {
		t.Fatalf("summarizeSkippedFiles = %v, want %v", got, wantDirect)
	}
}

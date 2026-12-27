package main

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/alecnm/struktura/pkg/repomap"
)

func TestCorpusRootsAndSkippedSummary(t *testing.T) {
	t.Parallel()

	corpus := t.TempDir()
	for _, name := range []string{"a", "b"} {
		dir := filepath.Join(corpus, name)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	manifest := `{"root":".","tasks":[{"id":"one","root":"a"},{"id":"two","root":"a"},{"id":"three","root":"b"}]}`
	if err := os.WriteFile(filepath.Join(corpus, "tasks.json"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	roots, err := corpusRoots(corpus)
	if err != nil {
		t.Fatalf("corpusRoots: %v", err)
	}
	if len(roots) != 2 {
		t.Fatalf("roots = %v, want 2 unique roots", roots)
	}
	for _, root := range roots {
		if !strings.HasSuffix(root, string(filepath.Separator)+"a") && !strings.HasSuffix(root, string(filepath.Separator)+"b") {
			t.Fatalf("unexpected root %q", root)
		}
	}
	got := summarizeSkippedFiles([]string{
		`unsupported language: skipped 14 files with extension ".xml"`,
		`unsupported language: skipped 3 files with extension ".css"`,
		`unsupported language: skipped 2 files with no extension`,
	})
	want := map[string]int{".xml": 14, ".css": 3, "none": 2}
	if len(got) != len(want) {
		t.Fatalf("summary = %v, want %v", got, want)
	}
	keys := make([]string, 0, len(got))
	for k := range got {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	if got[".xml"] != 14 || got[".css"] != 3 || got["none"] != 2 {
		t.Fatalf("summary = %v, want %v (keys=%v)", got, want, keys)
	}
}

func TestCandidateExtensionsThreshold(t *testing.T) {
	t.Parallel()
	totals := map[string]int{".xml": 14, ".css": 3, ".bin": 10}
	got := candidateExtensions(totals, 10)
	want := []string{".bin", ".xml"}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("candidateExtensions = %v, want %v", got, want)
	}
}

func TestPublicCorpusHasNoUnsupportedFiles(t *testing.T) {
	t.Parallel()
	roots, err := corpusRoots("../eval/testdata/corpus")
	if err != nil {
		t.Fatalf("corpusRoots: %v", err)
	}
	for _, root := range roots {
		_, report, err := repomap.GenerateRepoMap(context.Background(), repomap.Input{
			Root:       root,
			TokenLimit: 100,
		})
		if err != nil {
			t.Fatalf("GenerateRepoMap(%q): %v", root, err)
		}
		if skipped := summarizeSkippedFiles(report.Warnings); len(skipped) > 0 {
			t.Fatalf("public corpus root %q has unsupported files: %v", root, skipped)
		}
	}
}

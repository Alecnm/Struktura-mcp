package rootguard

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestNewCanonicalizesAndDedupes(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	link := filepath.Join(t.TempDir(), "root-link")
	if err := os.Symlink(root, link); err != nil {
		t.Fatalf("symlink root: %v", err)
	}
	canonical, err := filepath.EvalSymlinks(root)
	if err != nil {
		t.Fatalf("EvalSymlinks: %v", err)
	}

	allowed, err := New([]string{" ", root, link, root})
	if err != nil {
		t.Fatalf("New returned error: %v", err)
	}
	if got := allowed.Roots(); !reflect.DeepEqual(got, []string{canonical}) {
		t.Fatalf("Roots() = %v, want [%s]", got, canonical)
	}
}

func TestNewValidationErrors(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	file := filepath.Join(root, "file.txt")
	if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
		t.Fatalf("write file: %v", err)
	}

	tests := []struct {
		name    string
		raw     []string
		wantSub string
	}{
		{name: "empty list", raw: nil, wantSub: "at least one allowed root"},
		{name: "blank entries", raw: []string{"", "   "}, wantSub: "at least one allowed root"},
		{name: "missing directory", raw: []string{filepath.Join(root, "missing")}, wantSub: "canonicalize allowed root"},
		{name: "file instead of directory", raw: []string{file}, wantSub: "not a directory"},
	}
	for _, tc := range tests {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, err := New(tc.raw)
			if err == nil {
				t.Fatalf("New(%v) returned nil error", tc.raw)
			}
			if !strings.Contains(err.Error(), tc.wantSub) {
				t.Fatalf("New(%v) error = %q, want substring %q", tc.raw, err, tc.wantSub)
			}
		})
	}
}

func TestValidateContainment(t *testing.T) {
	t.Parallel()

	base := t.TempDir()
	allowedDir := filepath.Join(base, "repo")
	subDir := filepath.Join(allowedDir, "sub")
	siblingDir := filepath.Join(base, "repo-other")
	outsideDir := filepath.Join(base, "outside")
	for _, dir := range []string{allowedDir, subDir, siblingDir, outsideDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", dir, err)
		}
	}
	escapeLink := filepath.Join(allowedDir, "escape")
	if err := os.Symlink(outsideDir, escapeLink); err != nil {
		t.Fatalf("symlink escape: %v", err)
	}
	insideLink := filepath.Join(base, "inside-link")
	if err := os.Symlink(subDir, insideLink); err != nil {
		t.Fatalf("symlink inside: %v", err)
	}
	allowed, err := New([]string{allowedDir})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	canonicalAllowed, _ := filepath.EvalSymlinks(allowedDir)
	canonicalSub, _ := filepath.EvalSymlinks(subDir)

	accepted := []struct {
		name string
		root string
		want string
	}{
		{name: "allowed root itself", root: allowedDir, want: canonicalAllowed},
		{name: "relative subdirectory", root: filepath.Join(allowedDir, "."), want: canonicalAllowed},
		{name: "subdirectory", root: subDir, want: canonicalSub},
		{name: "symlink resolving inside", root: insideLink, want: canonicalSub},
	}
	for _, tc := range accepted {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := allowed.Validate(tc.root)
			if err != nil {
				t.Fatalf("Validate(%q) returned error: %v", tc.root, err)
			}
			if got != tc.want {
				t.Fatalf("Validate(%q) = %q, want %q", tc.root, got, tc.want)
			}
		})
	}

	rejected := []struct {
		name    string
		root    string
		wantSub string
	}{
		{name: "blank", root: "  ", wantSub: "root is required"},
		{name: "sibling prefix", root: siblingDir, wantSub: "allowed roots"},
		{name: "outside", root: outsideDir, wantSub: "allowed roots"},
		{name: "parent traversal", root: filepath.Join(allowedDir, ".."), wantSub: "allowed roots"},
		{name: "symlink escape", root: escapeLink, wantSub: "allowed roots"},
		{name: "nonexistent", root: filepath.Join(allowedDir, "missing"), wantSub: "invalid root"},
	}
	for _, tc := range rejected {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, err := allowed.Validate(tc.root)
			if err == nil {
				t.Fatalf("Validate(%q) returned nil error", tc.root)
			}
			if !strings.Contains(err.Error(), tc.wantSub) {
				t.Fatalf("Validate(%q) error = %q, want substring %q", tc.root, err, tc.wantSub)
			}
		})
	}
}

// Package rootguard enforces the remote allowed-root policy for Struktura MCP
// tool calls.
package rootguard

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/alecnm/struktura/pkg/containment"
)

// AllowedRoots is the canonicalized, deduplicated set of repository roots that
// remote callers may target.
type AllowedRoots struct {
	roots []string
}

// New canonicalizes and validates the configured allowed roots. Each entry
// must resolve to an existing directory. Empty entries are ignored, duplicates
// are removed, and the stored roots are sorted.
func New(raw []string) (*AllowedRoots, error) {
	seen := make(map[string]struct{}, len(raw))
	for _, entry := range raw {
		value := strings.TrimSpace(entry)
		if value == "" {
			continue
		}
		canonical, err := containment.CanonicalRoot(value)
		if err != nil {
			return nil, fmt.Errorf("canonicalize allowed root %q: %w", value, err)
		}
		info, err := os.Stat(canonical)
		if err != nil {
			return nil, fmt.Errorf("stat allowed root %q: %w", canonical, err)
		}
		if !info.IsDir() {
			return nil, fmt.Errorf("allowed root %q is not a directory", canonical)
		}
		seen[canonical] = struct{}{}
	}
	if len(seen) == 0 {
		return nil, errors.New("at least one allowed root is required")
	}
	roots := make([]string, 0, len(seen))
	for root := range seen {
		roots = append(roots, root)
	}
	slices.Sort(roots)
	return &AllowedRoots{roots: roots}, nil
}

// Validate canonicalizes root and verifies that it is equal to or under one of
// the allowed roots. It returns the canonical requested root.
func (a *AllowedRoots) Validate(root string) (string, error) {
	if strings.TrimSpace(root) == "" {
		return "", errors.New("root is required")
	}
	canonical, err := containment.CanonicalRoot(root)
	if err != nil {
		return "", fmt.Errorf("invalid root %q: %w", root, err)
	}
	for _, allowed := range a.roots {
		rel, relErr := filepath.Rel(allowed, canonical)
		if relErr != nil {
			continue
		}
		if rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)) {
			return canonical, nil
		}
	}
	return "", fmt.Errorf("root %q is not within configured allowed roots", root)
}

// Roots returns a copy of the canonical allowed roots in sorted order.
func (a *AllowedRoots) Roots() []string {
	if a == nil {
		return nil
	}
	return slices.Clone(a.roots)
}

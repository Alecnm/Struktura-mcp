// Command langreport summarizes unsupported file extensions across an external
// corpus manifest. Use it before adding language coverage so work is driven by
// corpus gaps rather than speculative grammar imports.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/alecnm/struktura/pkg/repomap"
)

type manifest struct {
	Root  string `json:"root"`
	Tasks []struct {
		ID   string `json:"id"`
		Root string `json:"root"`
	} `json:"tasks"`
}

func main() {
	var (
		corpusDir string
		outPath   string
		ignoreRaw string
		format    string
		minCount  int
		showNames bool
	)
	flag.StringVar(&corpusDir, "corpus", "", "external corpus directory containing tasks.json (required)")
	flag.StringVar(&outPath, "out", "", "optional output file (default stdout)")
	flag.StringVar(&ignoreRaw, "ignore", "node_modules,vendor,.git,dist,build,coverage,.next,storage,var,cache,__pycache__", "comma-separated ignore directories")
	flag.StringVar(&format, "format", "markdown", "output format: markdown or json")
	flag.IntVar(&minCount, "min-count", 10, "file count threshold for a candidate language extension in the report")
	flag.BoolVar(&showNames, "show-root-names", false, "include root directory names in reports (default redacts to root-N)")
	flag.Parse()
	if strings.TrimSpace(corpusDir) == "" {
		fmt.Fprintln(os.Stderr, "langreport: -corpus is required")
		os.Exit(2)
	}
	roots, err := corpusRoots(corpusDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "langreport: %v\n", err)
		os.Exit(1)
	}
	var ignoreDirs []string
	for _, entry := range strings.Split(ignoreRaw, ",") {
		if value := strings.TrimSpace(entry); value != "" {
			ignoreDirs = append(ignoreDirs, value)
		}
	}
	totals := make(map[string]int)
	perRoot := make(map[string]map[string]int, len(roots))
	for _, root := range roots {
		_, report, err := repomap.GenerateRepoMap(context.Background(), repomap.Input{
			Root:       root,
			TokenLimit: 100,
			IgnoreDirs: ignoreDirs,
			Workers:    runtime.NumCPU(),
		})
		if err != nil {
			fmt.Fprintf(os.Stderr, "langreport: root %q: %v\n", root, err)
			os.Exit(1)
		}
		counts := summarizeSkippedFiles(report.Warnings)
		perRoot[root] = counts
		for ext, count := range counts {
			totals[ext] += count
		}
	}
	var rendered string
	switch strings.ToLower(strings.TrimSpace(format)) {
	case "markdown", "md":
		rendered = renderMarkdown(roots, perRoot, totals, minCount, showNames)
	case "json":
		labels := rootLabels(roots, showNames)
		byRoot := make(map[string]map[string]int, len(perRoot))
		for root, counts := range perRoot {
			byRoot[labels[root]] = counts
		}
		encoded, err := json.MarshalIndent(struct {
			Roots      int                       `json:"roots"`
			Total      int                       `json:"total_unsupported"`
			MinCount   int                       `json:"candidate_min_count"`
			Candidates []string                  `json:"candidate_extensions"`
			Skipped    map[string]int            `json:"skipped_files"`
			ByRoot     map[string]map[string]int `json:"by_root"`
		}{len(roots), sumCounts(totals), minCount, candidateExtensions(totals, minCount), totals, byRoot}, "", "  ")
		if err != nil {
			fmt.Fprintf(os.Stderr, "langreport: encode: %v\n", err)
			os.Exit(1)
		}
		rendered = string(encoded) + "\n"
	default:
		fmt.Fprintf(os.Stderr, "langreport: unknown format %q\n", format)
		os.Exit(2)
	}
	if outPath != "" {
		if err := os.WriteFile(outPath, []byte(rendered), 0o644); err != nil {
			fmt.Fprintf(os.Stderr, "langreport: write %q: %v\n", outPath, err)
			os.Exit(1)
		}
		return
	}
	fmt.Print(rendered)
}

func corpusRoots(corpusDir string) ([]string, error) {
	raw, err := os.ReadFile(filepath.Join(corpusDir, "tasks.json"))
	if err != nil {
		return nil, fmt.Errorf("read manifest: %w", err)
	}
	var m manifest
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, fmt.Errorf("decode manifest: %w", err)
	}
	base := corpusDir
	if strings.TrimSpace(m.Root) != "" {
		expanded := os.ExpandEnv(m.Root)
		if filepath.IsAbs(expanded) {
			base = expanded
		} else {
			base = filepath.Join(corpusDir, expanded)
		}
	}
	base, err = filepath.Abs(base)
	if err != nil {
		return nil, err
	}
	seen := make(map[string]bool)
	roots := make([]string, 0, len(m.Tasks))
	for _, task := range m.Tasks {
		root := base
		if strings.TrimSpace(task.Root) != "" {
			expanded := os.ExpandEnv(task.Root)
			if filepath.IsAbs(expanded) {
				root = expanded
			} else {
				root = filepath.Join(base, expanded)
			}
		}
		root, err = filepath.Abs(root)
		if err != nil {
			return nil, fmt.Errorf("task %s root: %w", task.ID, err)
		}
		if info, statErr := os.Stat(root); statErr != nil || !info.IsDir() {
			return nil, fmt.Errorf("task %s root %q is not a directory", task.ID, root)
		}
		if seen[root] {
			continue
		}
		seen[root] = true
		roots = append(roots, root)
	}
	return roots, nil
}

func summarizeSkippedFiles(warnings []string) map[string]int {
	stats := make(map[string]int)
	for _, warning := range warnings {
		const prefix = "unsupported language: skipped "
		switch {
		case strings.HasPrefix(warning, prefix):
			rest := strings.TrimPrefix(warning, prefix)
			countText, _, ok := strings.Cut(rest, " ")
			if !ok {
				continue
			}
			count := 0
			for _, r := range countText {
				if r < '0' || r > '9' {
					count = -1
					break
				}
				count = count*10 + int(r-'0')
			}
			if count <= 0 {
				continue
			}
			if strings.Contains(rest, "with no extension") {
				stats["none"] += count
				continue
			}
			const marker = `with extension "`
			idx := strings.Index(rest, marker)
			if idx < 0 {
				continue
			}
			ext := rest[idx+len(marker):]
			if end := strings.IndexByte(ext, '"'); end >= 0 {
				ext = ext[:end]
			}
			if ext != "" {
				stats[ext] += count
			}
		case strings.HasPrefix(warning, "skip "):
			stats["other"]++
		case strings.Contains(warning, "exceeds limit"):
			stats["oversize"]++
		}
	}
	return stats
}

func sumCounts(counts map[string]int) int {
	total := 0
	for _, count := range counts {
		total += count
	}
	return total
}

func candidateExtensions(totals map[string]int, minCount int) []string {
	candidates := make([]string, 0)
	for ext, count := range totals {
		if ext == "none" || ext == "oversize" || ext == "other" {
			continue
		}
		if count >= minCount {
			candidates = append(candidates, ext)
		}
	}
	slices.Sort(candidates)
	return candidates
}

func rootLabels(roots []string, showNames bool) map[string]string {
	sorted := append([]string(nil), roots...)
	slices.Sort(sorted)
	labels := make(map[string]string, len(sorted))
	for i, root := range sorted {
		if showNames {
			labels[root] = filepath.Base(root)
		} else {
			labels[root] = fmt.Sprintf("root-%d", i+1)
		}
	}
	return labels
}

func renderMarkdown(roots []string, perRoot map[string]map[string]int, totals map[string]int, minCount int, showNames bool) string {
	type kv struct {
		ext   string
		count int
	}
	rows := make([]kv, 0, len(totals))
	for ext, count := range totals {
		rows = append(rows, kv{ext, count})
	}
	slices.SortFunc(rows, func(a, b kv) int {
		if a.count != b.count {
			if a.count > b.count {
				return -1
			}
			return 1
		}
		return strings.Compare(a.ext, b.ext)
	})
	var b strings.Builder
	fmt.Fprintf(&b, "# Unsupported File Report\n\n")
	fmt.Fprintf(&b, "Roots scanned: %d; total unsupported files: %d.\n\n", len(roots), sumCounts(totals))
	b.WriteString("| Extension/kind | Count | Candidate |\n|---|---:|:---:|\n")
	for _, row := range rows {
		candidate := "no"
		if row.ext != "none" && row.ext != "oversize" && row.ext != "other" && row.count >= minCount {
			candidate = "yes"
		}
		fmt.Fprintf(&b, "| `%s` | %d | %s |\n", row.ext, row.count, candidate)
	}
	candidates := candidateExtensions(totals, minCount)
	b.WriteString("\n## Candidate language extensions\n\n")
	if len(candidates) == 0 {
		fmt.Fprintf(&b, "No extension reached the candidate threshold (%d files).\n", minCount)
	} else {
		for _, ext := range candidates {
			fmt.Fprintf(&b, "- `%s` (%d files) — evaluate workflow-task relevance before adding grammar coverage.\n", ext, totals[ext])
		}
	}
	b.WriteString("\n## Per-root counts\n\n")
	sortedRoots := append([]string(nil), roots...)
	slices.Sort(sortedRoots)
	labels := rootLabels(roots, showNames)
	for _, root := range sortedRoots {
		counts := perRoot[root]
		if len(counts) == 0 {
			fmt.Fprintf(&b, "- `%s`: none\n", labels[root])
			continue
		}
		var parts []string
		keys := make([]string, 0, len(counts))
		for ext := range counts {
			keys = append(keys, ext)
		}
		slices.Sort(keys)
		for _, ext := range keys {
			parts = append(parts, fmt.Sprintf("`%s`=%d", ext, counts[ext]))
		}
		fmt.Fprintf(&b, "- `%s`: %s\n", labels[root], strings.Join(parts, ", "))
	}
	return b.String()
}

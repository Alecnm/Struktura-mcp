package adapter

const (
	serverName = "struktura"

	// DefaultMaxContextWindow is the token limit used when both token_limit
	// and max_context_window are unset.
	DefaultMaxContextWindow = 8192

	// DefaultMaxPooledIndexes is the pool capacity when no limit is set.
	DefaultMaxPooledIndexes = 16
)

const serverInstructions = "Deterministic repository context tools over pkg/repomap. Use generate_repo_map for orientation, search_symbols/file_outline to locate symbols and files, neighborhood for callers/callees/dependencies, symbol_body for an exact definition range, build_context for token-budgeted cross-file context, and impact_analysis for reverse caller/test impact."

type generateRepoMapArgs struct {
	Root             string   `json:"root" jsonschema:"absolute or relative path to the repository root; \".\" uses the server working directory"`
	ChatFiles        []string `json:"chat_files,omitempty" jsonschema:"file paths that receive the highest ranking boost"`
	MentionedFiles   []string `json:"mentioned_files,omitempty" jsonschema:"file paths that receive a mid-level ranking boost"`
	OtherFiles       []string `json:"other_files,omitempty" jsonschema:"other relevant file paths that receive a mid-level ranking boost"`
	MentionedIdents  []string `json:"mentioned_idents,omitempty" jsonschema:"symbol names whose defining files receive a boost"`
	TokenLimit       int      `json:"token_limit,omitempty" jsonschema:"maximum tokens in the rendered map; defaults to 8192 when both limits are unset"`
	MaxContextWindow int      `json:"max_context_window,omitempty" jsonschema:"fallback token limit when token_limit is unset"`
	MaxFileSize      int64    `json:"max_file_size,omitempty" jsonschema:"maximum bytes read per file; zero uses the default 1 MiB cap"`
	ExcludeUnranked  bool     `json:"exclude_unranked,omitempty" jsonschema:"omit files with near-zero ranking score"`
	ForceRefresh     bool     `json:"force_refresh,omitempty" jsonschema:"bypass cache reads and re-parse all files"`
	CacheDir         string   `json:"cache_dir,omitempty" jsonschema:"directory for the per-file parse cache; empty disables caching"`
	QueryOverrideDir string   `json:"query_override_dir,omitempty" jsonschema:"trusted query override directory; empty uses embedded queries"`
	IgnoreDirs       []string `json:"ignore_dirs,omitempty" jsonschema:"additional directory names or root-relative directory prefixes to ignore during discovery"`
	ChangedFiles     []string `json:"changed_files,omitempty" jsonschema:"repo-relative changed file paths receiving a ranking boost and context hint"`
	GitChanged       bool     `json:"git_changed,omitempty" jsonschema:"detect local git working-tree changes and boost them as changed files"`
	MaxLineLength    int      `json:"max_line_length,omitempty" jsonschema:"skip files with any line longer than this many bytes; zero disables the check"`
	Workers          int      `json:"workers,omitempty" jsonschema:"concurrent file parsing workers; zero uses NumCPU and one is sequential"`
}

type generateRepoMapResult struct {
	RenderedMap  string         `json:"rendered_map"`
	TokenCount   int            `json:"token_count"`
	TokenLimit   int            `json:"token_limit"`
	Truncated    bool           `json:"truncated"`
	Warnings     []string       `json:"warnings,omitempty"`
	ChangedFiles []string       `json:"changed_files,omitempty"`
	SkippedFiles map[string]int `json:"skipped_files,omitempty"`
}

type neighborhoodArgs struct {
	Root         string   `json:"root" jsonschema:"absolute or relative path to the repository root; \".\" uses the server working directory"`
	Target       string   `json:"target" jsonschema:"repo-relative file path, defined symbol name, or repo-relative-file:Symbol"`
	Hops         int      `json:"hops" jsonschema:"neighborhood hop count, 1 or 2"`
	TokenBudget  int      `json:"token_budget" jsonschema:"maximum tokens in the neighborhood output"`
	MaxFileSize  int64    `json:"max_file_size,omitempty" jsonschema:"maximum bytes read per file; zero uses the default 1 MiB cap"`
	IgnoreDirs   []string `json:"ignore_dirs,omitempty" jsonschema:"additional directory names or root-relative directory prefixes to ignore during discovery"`
	CacheDir     string   `json:"cache_dir,omitempty" jsonschema:"directory for the per-file parse cache and persistent index snapshots; empty disables caching"`
	RefreshTTLMS int      `json:"refresh_ttl_ms,omitempty" jsonschema:"reuse the index snapshot without rediscovery for this many milliseconds; zero refreshes every call"`
	ForceRefresh bool     `json:"force_refresh,omitempty" jsonschema:"force an immediate discovery refresh, bypassing refresh_ttl_ms for this call"`
	RefreshPaths []string `json:"refresh_paths,omitempty" jsonschema:"repo-relative file paths to incrementally refresh before querying"`
	ChatFiles    []string `json:"chat_files,omitempty" jsonschema:"repo-relative chat file paths receiving a strong edge-weight boost"`
	ChangedFiles []string `json:"changed_files,omitempty" jsonschema:"repo-relative changed file paths receiving a context edge-weight boost"`
	GitChanged   bool     `json:"git_changed,omitempty" jsonschema:"detect local git working-tree changes and boost them as changed files"`
}

type symbolBodyArgs struct {
	Root        string `json:"root" jsonschema:"absolute or relative path to the repository root; \".\" uses the server working directory"`
	File        string `json:"file" jsonschema:"repo-relative source file path"`
	Symbol      string `json:"symbol" jsonschema:"symbol name to extract"`
	MaxLines    int    `json:"max_lines,omitempty" jsonschema:"maximum body lines to return; zero means no line cap"`
	MaxFileSize int64  `json:"max_file_size,omitempty" jsonschema:"maximum bytes read per file; zero uses the default 1 MiB cap"`
}

type searchSymbolsArgs struct {
	Root              string   `json:"root" jsonschema:"absolute or relative path to the repository root; \".\" uses the server working directory"`
	Query             string   `json:"query" jsonschema:"lexical symbol or repo-relative file query"`
	TokenBudget       int      `json:"token_budget" jsonschema:"maximum tokens in search output"`
	IncludeReferences bool     `json:"include_references,omitempty" jsonschema:"include reference tags in addition to definitions"`
	Mode              string   `json:"mode,omitempty" jsonschema:"search mode: lexical (default), vector, or hybrid"`
	MaxFileSize       int64    `json:"max_file_size,omitempty" jsonschema:"maximum bytes read per file; zero uses the default 1 MiB cap"`
	IgnoreDirs        []string `json:"ignore_dirs,omitempty" jsonschema:"additional directory names or root-relative directory prefixes to ignore during discovery"`
	CacheDir          string   `json:"cache_dir,omitempty" jsonschema:"directory for the per-file parse cache and persistent index snapshots; empty disables caching"`
	RefreshTTLMS      int      `json:"refresh_ttl_ms,omitempty" jsonschema:"reuse the index snapshot without rediscovery for this many milliseconds; zero refreshes every call"`
	ForceRefresh      bool     `json:"force_refresh,omitempty" jsonschema:"force an immediate discovery refresh, bypassing refresh_ttl_ms for this call"`
	RefreshPaths      []string `json:"refresh_paths,omitempty" jsonschema:"repo-relative file paths to incrementally refresh before querying"`
}

type fileOutlineArgs struct {
	Root        string `json:"root" jsonschema:"absolute or relative path to the repository root; \".\" uses the server working directory"`
	File        string `json:"file" jsonschema:"repo-relative source file path"`
	TokenBudget int    `json:"token_budget" jsonschema:"maximum tokens in outline output"`
	MaxFileSize int64  `json:"max_file_size,omitempty" jsonschema:"maximum bytes read per file; zero uses the default 1 MiB cap"`
}

type buildContextArgs struct {
	Root         string   `json:"root" jsonschema:"absolute or relative path to the repository root; \".\" uses the server working directory"`
	Query        string   `json:"query,omitempty" jsonschema:"search query used to select context anchors when targets are not given"`
	Targets      []string `json:"targets,omitempty" jsonschema:"explicit file paths or symbol names to anchor context"`
	TokenBudget  int      `json:"token_budget" jsonschema:"maximum tokens in the assembled context"`
	DetailLevel  string   `json:"detail_level,omitempty" jsonschema:"context detail level: signature, outline (default), or body"`
	MaxFileSize  int64    `json:"max_file_size,omitempty" jsonschema:"maximum bytes read per file; zero uses the default 1 MiB cap"`
	IgnoreDirs   []string `json:"ignore_dirs,omitempty" jsonschema:"additional directory names or root-relative directory prefixes to ignore during discovery"`
	CacheDir     string   `json:"cache_dir,omitempty" jsonschema:"directory for the per-file parse cache and persistent index snapshots; empty disables caching"`
	RefreshTTLMS int      `json:"refresh_ttl_ms,omitempty" jsonschema:"reuse the index snapshot without rediscovery for this many milliseconds; zero refreshes every call"`
	ForceRefresh bool     `json:"force_refresh,omitempty" jsonschema:"force an immediate discovery refresh, bypassing refresh_ttl_ms for this call"`
	RefreshPaths []string `json:"refresh_paths,omitempty" jsonschema:"repo-relative file paths to incrementally refresh before querying"`
	ChatFiles    []string `json:"chat_files,omitempty" jsonschema:"repo-relative chat file paths receiving a strong context boost"`
	ChangedFiles []string `json:"changed_files,omitempty" jsonschema:"repo-relative changed file paths receiving a context boost"`
	GitChanged   bool     `json:"git_changed,omitempty" jsonschema:"detect local git working-tree changes and boost them as changed files"`
}

type impactAnalysisArgs struct {
	Root         string   `json:"root" jsonschema:"absolute or relative path to the repository root; \".\" uses the server working directory"`
	Target       string   `json:"target" jsonschema:"repo-relative file path, defined symbol name, or repo-relative-file:Symbol"`
	Hops         int      `json:"hops,omitempty" jsonschema:"reverse caller hop count, 1 or 2; defaults to 2"`
	TokenBudget  int      `json:"token_budget" jsonschema:"maximum tokens in the impact output"`
	MaxFileSize  int64    `json:"max_file_size,omitempty" jsonschema:"maximum bytes read per file; zero uses the default 1 MiB cap"`
	IgnoreDirs   []string `json:"ignore_dirs,omitempty" jsonschema:"additional directory names or root-relative directory prefixes to ignore during discovery"`
	CacheDir     string   `json:"cache_dir,omitempty" jsonschema:"directory for the per-file parse cache and persistent index snapshots; empty disables caching"`
	RefreshTTLMS int      `json:"refresh_ttl_ms,omitempty" jsonschema:"reuse the index snapshot without rediscovery for this many milliseconds; zero refreshes every call"`
	ForceRefresh bool     `json:"force_refresh,omitempty" jsonschema:"force an immediate discovery refresh, bypassing refresh_ttl_ms for this call"`
	RefreshPaths []string `json:"refresh_paths,omitempty" jsonschema:"repo-relative file paths to incrementally refresh before querying"`
}

package adapter

const (
	serverName = "struktura"

	// DefaultMaxContextWindow is the token limit used when both token_limit
	// and max_context_window are unset. Kept small for agent orientation calls
	// to avoid flooding context with large maps.
	DefaultMaxContextWindow = 1500

	// DefaultMaxPooledIndexes is the pool capacity when no limit is set.
	DefaultMaxPooledIndexes = 16

	// DefaultMaxPooledBytes bounds the estimated combined memory footprint of
	// pooled indexes (512 MiB). Zero opts in to this default; negative disables
	// the memory cap.
	DefaultMaxPooledBytes int64 = 512 << 20

	// DefaultMaxConcurrentCalls bounds concurrent pooled index operations to
	// prevent unbounded parallel parsing/memory spikes.
	DefaultMaxConcurrentCalls = 4

	// Default token budgets applied when a tool call omits the budget field.
	DefaultSearchTokenBudget       = 800
	DefaultOutlineTokenBudget      = 1000
	DefaultNeighborhoodTokenBudget = 1000
	DefaultContextTokenBudget      = 1400
	DefaultImpactTokenBudget       = 1000
	DefaultNeighborhoodHops        = 1
	DefaultSymbolBodyMaxLines      = 120
)

const serverInstructions = "Deterministic, local repository context tools over pkg/repomap. For targeted questions, do NOT start with generate_repo_map: start with search_symbols (focused query, token_budget 600-1000) or build_context (token_budget 1200-1600), then file_outline/symbol_body for exact definitions, and neighborhood/impact_analysis for callers and change impact. Use generate_repo_map only when explicitly asked for a broad repository overview, with token_limit 800-1200. On local stdio root defaults to the server working directory; remote HTTP requires an allowed root. Avoid duplicate parallel tool calls; if one result identifies the file or symbol, use it before requesting broader context. When a question names multiple symbols or files, use build_context once with targets instead of many symbol_body calls."

type generateRepoMapArgs struct {
	Root             string   `json:"root,omitempty" jsonschema:"repository root; optional local stdio (defaults to cwd), required HTTP"`
	ChatFiles        []string `json:"chat_files,omitempty" jsonschema:"file paths with highest ranking boost"`
	MentionedFiles   []string `json:"mentioned_files,omitempty" jsonschema:"file paths with mid ranking boost"`
	OtherFiles       []string `json:"other_files,omitempty" jsonschema:"other relevant file paths to boost"`
	MentionedIdents  []string `json:"mentioned_idents,omitempty" jsonschema:"symbol names whose files to boost"`
	TokenLimit       *int     `json:"token_limit,omitempty" jsonschema:"map token limit; default 1500, prefer 800-1200"`
	MaxContextWindow *int     `json:"max_context_window,omitempty" jsonschema:"fallback token limit when token_limit is unset"`
	MaxFileSize      int64    `json:"max_file_size,omitempty" jsonschema:"per-file byte cap; 0 uses 1 MiB default"`
	ExcludeUnranked  bool     `json:"exclude_unranked,omitempty" jsonschema:"omit near-zero-ranked files"`
	ForceRefresh     bool     `json:"force_refresh,omitempty" jsonschema:"bypass cache reads and re-parse all files"`
	CacheDir         string   `json:"cache_dir,omitempty" jsonschema:"parse cache directory; empty disables caching"`
	QueryOverrideDir string   `json:"query_override_dir,omitempty" jsonschema:"trusted query override dir; embedded queries if empty"`
	IgnoreDirs       []string `json:"ignore_dirs,omitempty" jsonschema:"directory names or prefixes to ignore"`
	ChangedFiles     []string `json:"changed_files,omitempty" jsonschema:"repo-relative changed paths to boost"`
	GitChanged       bool     `json:"git_changed,omitempty" jsonschema:"boost local git working-tree changes"`
	MaxLineLength    int      `json:"max_line_length,omitempty" jsonschema:"skip files with lines longer than this; 0 disabled"`
	Workers          int      `json:"workers,omitempty" jsonschema:"parse workers; 0 uses NumCPU"`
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
	Root         string   `json:"root,omitempty" jsonschema:"repository root; optional local stdio (defaults to cwd), required HTTP"`
	Target       string   `json:"target" jsonschema:"file path, symbol, or repo-relative-file:Symbol"`
	Hops         *int     `json:"hops,omitempty" jsonschema:"hop count 1 or 2; default 1"`
	TokenBudget  *int     `json:"token_budget,omitempty" jsonschema:"compact token budget; default 1000, prefer 600-1000"`
	MaxFileSize  int64    `json:"max_file_size,omitempty" jsonschema:"per-file byte cap; 0 uses 1 MiB default"`
	IgnoreDirs   []string `json:"ignore_dirs,omitempty" jsonschema:"directory names or prefixes to ignore"`
	CacheDir     string   `json:"cache_dir,omitempty" jsonschema:"parse/snapshot cache directory"`
	RefreshTTLMS int      `json:"refresh_ttl_ms,omitempty" jsonschema:"snapshot reuse milliseconds; 0 refreshes"`
	ForceRefresh bool     `json:"force_refresh,omitempty" jsonschema:"bypass refresh_ttl_ms"`
	RefreshPaths []string `json:"refresh_paths,omitempty" jsonschema:"repo-relative paths to refresh first"`
	ChatFiles    []string `json:"chat_files,omitempty" jsonschema:"repo-relative chat paths to boost"`
	ChangedFiles []string `json:"changed_files,omitempty" jsonschema:"repo-relative changed paths to boost"`
	GitChanged   bool     `json:"git_changed,omitempty" jsonschema:"boost local git working-tree changes"`
}

type symbolBodyArgs struct {
	Root        string `json:"root,omitempty" jsonschema:"repository root; optional local stdio (defaults to cwd), required HTTP"`
	File        string `json:"file" jsonschema:"repo-relative source file path"`
	Symbol      string `json:"symbol" jsonschema:"defined symbol name to extract"`
	MaxLines    *int   `json:"max_lines,omitempty" jsonschema:"max body lines; defaults to 120 when omitted; 0 means uncapped"`
	MaxFileSize int64  `json:"max_file_size,omitempty" jsonschema:"per-file byte cap; 0 uses 1 MiB default"`
}

type searchSymbolsArgs struct {
	Root              string   `json:"root,omitempty" jsonschema:"repository root; optional local stdio (defaults to cwd), required HTTP"`
	Query             string   `json:"query" jsonschema:"focused symbol name or natural-language query"`
	TokenBudget       *int     `json:"token_budget,omitempty" jsonschema:"compact token budget; default 800, prefer 600-1000"`
	IncludeReferences bool     `json:"include_references,omitempty" jsonschema:"include reference tags as well as definitions"`
	Mode              string   `json:"mode,omitempty" jsonschema:"lexical (default), vector, or hybrid"`
	MaxFileSize       int64    `json:"max_file_size,omitempty" jsonschema:"per-file byte cap; 0 uses 1 MiB default"`
	IgnoreDirs        []string `json:"ignore_dirs,omitempty" jsonschema:"directory names or prefixes to ignore"`
	CacheDir          string   `json:"cache_dir,omitempty" jsonschema:"parse/snapshot cache directory"`
	RefreshTTLMS      int      `json:"refresh_ttl_ms,omitempty" jsonschema:"snapshot reuse milliseconds; 0 refreshes"`
	ForceRefresh      bool     `json:"force_refresh,omitempty" jsonschema:"bypass refresh_ttl_ms"`
	RefreshPaths      []string `json:"refresh_paths,omitempty" jsonschema:"repo-relative paths to refresh first"`
}

type fileOutlineArgs struct {
	Root        string `json:"root,omitempty" jsonschema:"repository root; optional local stdio (defaults to cwd), required HTTP"`
	File        string `json:"file" jsonschema:"repo-relative source file path"`
	TokenBudget *int   `json:"token_budget,omitempty" jsonschema:"compact token budget; default 1000, prefer 800-1200"`
	MaxFileSize int64  `json:"max_file_size,omitempty" jsonschema:"per-file byte cap; 0 uses 1 MiB default"`
}

type buildContextArgs struct {
	Root         string   `json:"root,omitempty" jsonschema:"repository root; optional local stdio (defaults to cwd), required HTTP"`
	Query        string   `json:"query,omitempty" jsonschema:"query used to select context anchors when targets are omitted"`
	Targets      []string `json:"targets,omitempty" jsonschema:"file paths or symbol names to anchor context"`
	TokenBudget  *int     `json:"token_budget,omitempty" jsonschema:"compact token budget; default 1400, prefer 1200-1600"`
	DetailLevel  string   `json:"detail_level,omitempty" jsonschema:"signature, outline (default), or body"`
	MaxFileSize  int64    `json:"max_file_size,omitempty" jsonschema:"per-file byte cap; 0 uses 1 MiB default"`
	IgnoreDirs   []string `json:"ignore_dirs,omitempty" jsonschema:"directory names or prefixes to ignore"`
	CacheDir     string   `json:"cache_dir,omitempty" jsonschema:"parse/snapshot cache directory"`
	RefreshTTLMS int      `json:"refresh_ttl_ms,omitempty" jsonschema:"snapshot reuse milliseconds; 0 refreshes"`
	ForceRefresh bool     `json:"force_refresh,omitempty" jsonschema:"bypass refresh_ttl_ms"`
	RefreshPaths []string `json:"refresh_paths,omitempty" jsonschema:"repo-relative paths to refresh first"`
	ChatFiles    []string `json:"chat_files,omitempty" jsonschema:"repo-relative chat paths to boost"`
	ChangedFiles []string `json:"changed_files,omitempty" jsonschema:"repo-relative changed paths to boost"`
	GitChanged   bool     `json:"git_changed,omitempty" jsonschema:"boost local git working-tree changes"`
}

type impactAnalysisArgs struct {
	Root         string   `json:"root,omitempty" jsonschema:"repository root; optional local stdio (defaults to cwd), required HTTP"`
	Target       string   `json:"target" jsonschema:"file path, symbol, or repo-relative-file:Symbol"`
	Hops         int      `json:"hops,omitempty" jsonschema:"reverse caller hops 1 or 2; default 2"`
	TokenBudget  *int     `json:"token_budget,omitempty" jsonschema:"compact token budget; default 1000, prefer 600-1000"`
	MaxFileSize  int64    `json:"max_file_size,omitempty" jsonschema:"per-file byte cap; 0 uses 1 MiB default"`
	IgnoreDirs   []string `json:"ignore_dirs,omitempty" jsonschema:"directory names or prefixes to ignore"`
	CacheDir     string   `json:"cache_dir,omitempty" jsonschema:"parse/snapshot cache directory"`
	RefreshTTLMS int      `json:"refresh_ttl_ms,omitempty" jsonschema:"snapshot reuse milliseconds; 0 refreshes"`
	ForceRefresh bool     `json:"force_refresh,omitempty" jsonschema:"bypass refresh_ttl_ms"`
	RefreshPaths []string `json:"refresh_paths,omitempty" jsonschema:"repo-relative paths to refresh first"`
}

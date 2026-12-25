package tokdust

// Version is the current CLI release version.
const Version = "0.1.0"

// Severity represents a finding severity level.
type Severity string

const (
	SeverityError   Severity = "error"
	SeverityWarning Severity = "warning"
	SeverityInfo    Severity = "info"
)

// DustRule describes one of the built-in context bloat detection rules.
type DustRule struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Severity    Severity `json:"severity"`
	Description string   `json:"description"`
	Suggestion  string   `json:"suggestion"`
}

// Built-in token dust rules (DUST001-DUST008).
var Rules = map[string]DustRule{
	"DUST001": {
		ID:          "DUST001",
		Name:        "lockfile-bloat",
		Severity:    SeverityError,
		Description: "Package lockfile burns thousands of low-signal tokens in AI context.",
		Suggestion:  "Exclude lockfiles in .cursorignore / .claudeignore / .aiignore.",
	},
	"DUST002": {
		ID:          "DUST002",
		Name:        "minified-bundle",
		Severity:    SeverityError,
		Description: "Minified or bundled JS/CSS file explodes token counts with unreadable lines.",
		Suggestion:  "Ignore minified and bundled output files (*.min.js, *.min.css, *.bundle.js).",
	},
	"DUST003": {
		ID:          "DUST003",
		Name:        "generated-code",
		Severity:    SeverityWarning,
		Description: "Machine-generated source file (protobuf, OpenAPI, GraphQL, mocks) inflates context.",
		Suggestion:  "Ignore generated code patterns (*.pb.go, *.generated.*, *_gen.go).",
	},
	"DUST004": {
		ID:          "DUST004",
		Name:        "inline-svg-or-data-uri",
		Severity:    SeverityWarning,
		Description: "Large SVG path data or embedded base64 data URI wastes tokens with zero semantic value.",
		Suggestion:  "Exclude vector/media assets (*.svg) or move inline base64 blobs out of source files.",
	},
	"DUST005": {
		ID:          "DUST005",
		Name:        "oversized-fixture-or-snapshot",
		Severity:    SeverityWarning,
		Description: "Large JSON/CSV/SQL/snapshot/fixture data file crowds out real source code.",
		Suggestion:  "Exclude large fixture, seed, and snapshot directories from AI context.",
	},
	"DUST006": {
		ID:          "DUST006",
		Name:        "build-or-vendor-leak",
		Severity:    SeverityError,
		Description: "Build output, vendored dependency, or cache artifact is not ignored by AI context.",
		Suggestion:  "Add build/dist/vendor/cache directories to .gitignore and AI ignore files.",
	},
	"DUST007": {
		ID:          "DUST007",
		Name:        "giant-single-line",
		Severity:    SeverityWarning,
		Description: "File contains very long single lines (> 2,000 chars) typical of packed blobs or serialized dumps.",
		Suggestion:  "Exclude serialized blobs or source maps from AI indexing.",
	},
	"DUST008": {
		ID:          "DUST008",
		Name:        "oversized-file",
		Severity:    SeverityInfo,
		Description: "Single file exceeds the per-file token threshold and dominates prompt budget.",
		Suggestion:  "Split large monolithic files or exclude them when working on unrelated modules.",
	},
}

// ModelSpec defines a target LLM context window and input token price.
type ModelSpec struct {
	ID              string  `json:"id"`
	Name            string  `json:"name"`
	ContextWindow   int     `json:"context_window"`
	InputPerMillion float64 `json:"input_per_million_usd"`
}

// DefaultModels lists built-in model presets for context window % and cost estimates.
var DefaultModels = []ModelSpec{
	{ID: "claude-sonnet", Name: "Claude Sonnet", ContextWindow: 200_000, InputPerMillion: 3.00},
	{ID: "claude-opus", Name: "Claude Opus", ContextWindow: 200_000, InputPerMillion: 15.00},
	{ID: "gpt-5", Name: "GPT-5", ContextWindow: 200_000, InputPerMillion: 2.50},
	{ID: "gemini-pro", Name: "Gemini 2.5 Pro", ContextWindow: 1_000_000, InputPerMillion: 1.25},
	{ID: "deepseek", Name: "DeepSeek V3", ContextWindow: 128_000, InputPerMillion: 0.27},
}

// LookupModel returns the named model preset (or claude-sonnet as fallback).
func LookupModel(id string) (ModelSpec, bool) {
	for _, m := range DefaultModels {
		if m.ID == id {
			return m, true
		}
	}
	return DefaultModels[0], false
}

// FileStat stores token and bloat metadata for a single scanned text file.
type FileStat struct {
	Path          string   `json:"path"`
	Dir           string   `json:"dir"`
	Language      string   `json:"language"`
	Bytes         int64    `json:"bytes"`
	Lines         int      `json:"lines"`
	MaxLineLen    int      `json:"max_line_len"`
	Tokens        int      `json:"tokens"`
	PercentTotal  float64  `json:"percent_total"`
	DustRuleID    string   `json:"dust_rule_id,omitempty"`
	DustCategory  string   `json:"dust_category,omitempty"`
	DustSeverity  Severity `json:"dust_severity,omitempty"`
	DustReason    string   `json:"dust_reason,omitempty"`
	IgnorePattern string   `json:"ignore_pattern,omitempty"`
}

// IsDust returns true if the file triggered a context bloat rule.
func (f FileStat) IsDust() bool {
	return f.DustRuleID != ""
}

// DirStat aggregates token usage for a directory subtree.
type DirStat struct {
	Path         string  `json:"path"`
	Files        int     `json:"files"`
	DustFiles    int     `json:"dust_files"`
	Tokens       int     `json:"tokens"`
	DustTokens   int     `json:"dust_tokens"`
	PercentTotal float64 `json:"percent_total"`
}

// CategoryStat aggregates token usage by dust category or language.
type CategoryStat struct {
	Name         string  `json:"name"`
	RuleID       string  `json:"rule_id,omitempty"`
	Files        int     `json:"files"`
	Tokens       int     `json:"tokens"`
	PercentTotal float64 `json:"percent_total"`
}

// DustFinding represents an actionable finding for SARIF/CI/table reporting.
type DustFinding struct {
	RuleID        string   `json:"rule_id"`
	Category      string   `json:"category"`
	Severity      Severity `json:"severity"`
	Path          string   `json:"path"`
	Tokens        int      `json:"tokens"`
	PercentTotal  float64  `json:"percent_total"`
	Reason        string   `json:"reason"`
	IgnorePattern string   `json:"ignore_pattern,omitempty"`
}

// ModelEstimate computes window utilization and single-pass input cost for one model.
type ModelEstimate struct {
	ModelID         string  `json:"model_id"`
	ModelName       string  `json:"model_name"`
	ContextWindow   int     `json:"context_window"`
	WindowPercent   float64 `json:"window_percent"`
	CleanWindowPct  float64 `json:"clean_window_percent"`
	InputCostUSD    float64 `json:"input_cost_usd"`
	CleanCostUSD    float64 `json:"clean_cost_usd"`
	FitsWindow      bool    `json:"fits_window"`
	CleanFitsWindow bool    `json:"clean_fits_window"`
}

// IgnoreSuggestion represents a recommended ignore rule and how many tokens it reclaims.
type IgnoreSuggestion struct {
	Pattern      string `json:"pattern"`
	RuleID       string `json:"rule_id"`
	Category     string `json:"category"`
	FilesMatched int    `json:"files_matched"`
	TokensSaved  int    `json:"tokens_saved"`
	SampleFile   string `json:"sample_file"`
}

// ScanOptions configures repository scanning and threshold checks.
type ScanOptions struct {
	Root            string
	ModelID         string
	MaxFileTokens   int
	BudgetTokens    int
	TopN            int
	RespectAIIgnore bool
	IncludeHidden   bool
	Demo            bool
}

// Report is the complete output of scanning a repository.
type Report struct {
	Root              string             `json:"root"`
	Model             ModelSpec          `json:"model"`
	TotalFiles        int                `json:"total_files"`
	SkippedBinaries   int                `json:"skipped_binaries"`
	IgnoredFiles      int                `json:"ignored_files"`
	ActiveIgnoreFiles []string           `json:"active_ignore_files,omitempty"`
	TotalBytes        int64              `json:"total_bytes"`
	TotalTokens       int                `json:"total_tokens"`
	DustFiles         int                `json:"dust_files"`
	DustTokens        int                `json:"dust_tokens"`
	CleanTokens       int                `json:"clean_tokens"`
	ReclaimablePct    float64            `json:"reclaimable_percent"`
	BudgetTokens      int                `json:"budget_tokens,omitempty"`
	BudgetExceeded    bool               `json:"budget_exceeded"`
	MaxFileTokens     int                `json:"max_file_tokens"`
	TopDirs           []DirStat          `json:"top_dirs"`
	TopFiles          []FileStat         `json:"top_files"`
	AllFiles          []FileStat         `json:"-"`
	DustCategories    []CategoryStat     `json:"dust_categories"`
	Languages         []CategoryStat     `json:"languages"`
	Findings          []DustFinding      `json:"findings"`
	Suggestions       []IgnoreSuggestion `json:"suggestions"`
	ModelEstimates    []ModelEstimate    `json:"model_estimates"`
}

// DiffFileStat summarizes token delta for a single file in a git diff.
type DiffFileStat struct {
	Path          string   `json:"path"`
	AddedTokens   int      `json:"added_tokens"`
	RemovedTokens int      `json:"removed_tokens"`
	NetTokens     int      `json:"net_tokens"`
	AddedLines    int      `json:"added_lines"`
	RemovedLines  int      `json:"removed_lines"`
	DustRuleID    string   `json:"dust_rule_id,omitempty"`
	DustCategory  string   `json:"dust_category,omitempty"`
	DustSeverity  Severity `json:"dust_severity,omitempty"`
	DustReason    string   `json:"dust_reason,omitempty"`
}

// DiffReport summarizes token impact across a git diff or PR branch.
type DiffReport struct {
	Target         string         `json:"target"`
	Model          ModelSpec      `json:"model"`
	FilesChanged   int            `json:"files_changed"`
	AddedTokens    int            `json:"added_tokens"`
	RemovedTokens  int            `json:"removed_tokens"`
	NetTokens      int            `json:"net_tokens"`
	WindowDeltaPct float64        `json:"window_delta_percent"`
	DustFiles      int            `json:"dust_files"`
	DustAdded      int            `json:"dust_added_tokens"`
	MaxDelta       int            `json:"max_delta,omitempty"`
	BudgetExceeded bool           `json:"budget_exceeded"`
	Files          []DiffFileStat `json:"files"`
}

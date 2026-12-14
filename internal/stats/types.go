package stats

import "time"

// SubagentMode controls how subagent sessions are included in results.
type SubagentMode string

const (
	SubagentAll     SubagentMode = "all"
	SubagentExclude SubagentMode = "exclude"
	SubagentOnly    SubagentMode = "only"
)

// TelemetryMode controls whether sessions without full telemetry or empty sessions are shown.
type TelemetryMode string

const (
	TelemetryTokens  TelemetryMode = "tokens"
	TelemetryPartial TelemetryMode = "partial"
	TelemetryAll     TelemetryMode = "all"
)

// Config configures where local Antigravity, Antigravity CLI, and Antigravity SDK data live.
type Config struct {
	AntigravityDir string
	CLIDir         string
	SDKDir         string // optional path (or OS list-separated paths) for SDK app_data_dir
	PricingPath    string
	ProjectsPath   string // optional JSON file merging folders into named projects
}

// Session holds parsed metrics and metadata for a single conversation.
type Session struct {
	ID                   string         `json:"id"`
	App                  string         `json:"app"`
	Title                string         `json:"title"`
	ProjectID            string         `json:"project_id,omitempty"`
	Workspaces           []string       `json:"workspaces,omitempty"`
	Projects             []string       `json:"projects,omitempty"` // symlink-resolved/aliased project keys
	AgentName            string         `json:"agent_name,omitempty"`
	ParentConversationID string         `json:"parent_conversation_id,omitempty"`
	ParentTitle          string         `json:"parent_title,omitempty"`
	NestingDepth         int            `json:"nesting_depth"`
	IsSubagent           bool           `json:"is_subagent"`
	ChildIDs             []string       `json:"child_ids,omitempty"`
	ChildCount           int            `json:"child_count"`
	DescendantCount      int            `json:"descendant_count"`
	Subtree              *SubtreeTotals `json:"subtree,omitempty"`
	HasTranscript        bool           `json:"has_transcript"`
	HasTokenTelemetry    bool           `json:"has_token_telemetry"`
	Models               []string       `json:"models,omitempty"`
	PrimaryModel         string         `json:"primary_model,omitempty"`
	StartedAt            *time.Time     `json:"started_at,omitempty"`
	EndedAt              *time.Time     `json:"ended_at,omitempty"`
	LastModifiedAt       *time.Time     `json:"last_modified_at,omitempty"`
	StepCount            int            `json:"step_count"`
	UserTurns            int            `json:"user_turns"`
	ModelTurns           int            `json:"model_turns"`
	ToolCalls            int            `json:"tool_calls"`
	ToolBreakdown        map[string]int `json:"tool_breakdown,omitempty"`
	InputTokens          int64          `json:"input_tokens"`
	CacheReadTokens      int64          `json:"cache_read_tokens"`
	OutputTokens         int64          `json:"output_tokens"`
	TotalTokens          int64          `json:"total_tokens"`
	InputCostUSD         float64        `json:"input_cost_usd"`
	CacheReadCostUSD     float64        `json:"cache_read_cost_usd"`
	OutputCostUSD        float64        `json:"output_cost_usd"`
	EstimatedCostUSD     float64        `json:"estimated_cost_usd"`
	CacheSavedUSD        float64        `json:"cache_saved_usd"`
	ActiveWallSeconds    float64        `json:"active_wall_seconds"`
	TotalWallSeconds     float64        `json:"total_wall_seconds"`
	ParseErrors          int            `json:"parse_errors"`
	TranscriptPath       string         `json:"transcript_path,omitempty"`
	// Usage lists per-event token/cost records so date filters and the daily
	// timeline can attribute usage to the day it actually happened.
	Usage []UsageEvent `json:"-"`
}

// UsageEvent is the token usage and estimated cost of one model call.
type UsageEvent struct {
	At               time.Time
	InputTokens      int64
	CacheReadTokens  int64
	OutputTokens     int64
	InputCostUSD     float64
	CacheReadCostUSD float64
	OutputCostUSD    float64
	CacheSavedUSD    float64
}

// Filter defines query parameters for narrowing down sessions.
type Filter struct {
	App           string        `json:"app"`            // "", "all", "antigravity", "antigravity-cli", "antigravity-sdk"
	Model         string        `json:"model"`          // "", "all", or exact model name
	From          *time.Time    `json:"from"`           // inclusive start date
	To            *time.Time    `json:"to"`             // inclusive end date
	SubagentMode  SubagentMode  `json:"subagent_mode"`  // "all", "exclude", "only"
	TelemetryMode TelemetryMode `json:"telemetry_mode"` // "tokens", "partial", "all"
	Projects      []string      `json:"projects"`       // project keys; "none" selects sessions without a workspace
	Search        string        `json:"search"`         // substring match on title, id, workspace
	OnlyWithData  bool          `json:"only_with_data"`
}

// Summary aggregates totals and averages for a filtered set of sessions.
type Summary struct {
	TotalSessions          int            `json:"total_sessions"`
	SessionsWithTranscript int            `json:"sessions_with_transcript"`
	SessionsWithTokens     int            `json:"sessions_with_tokens"`
	MainSessions           int            `json:"main_sessions"`
	SubagentSessions       int            `json:"subagent_sessions"`
	TotalUserTurns         int            `json:"total_user_turns"`
	AvgUserTurns           float64        `json:"avg_user_turns"`
	TotalModelTurns        int            `json:"total_model_turns"`
	AvgModelTurns          float64        `json:"avg_model_turns"`
	TotalToolCalls         int            `json:"total_tool_calls"`
	AvgToolCalls           float64        `json:"avg_tool_calls"`
	TotalInputTokens       int64          `json:"total_input_tokens"`
	AvgInputTokens         float64        `json:"avg_input_tokens"`
	TotalCacheReadTokens   int64          `json:"total_cache_read_tokens"`
	AvgCacheReadTokens     float64        `json:"avg_cache_read_tokens"`
	TotalOutputTokens      int64          `json:"total_output_tokens"`
	AvgOutputTokens        float64        `json:"avg_output_tokens"`
	TotalTokens            int64          `json:"total_tokens"`
	AvgTokens              float64        `json:"avg_tokens"`
	TotalInputCostUSD      float64        `json:"total_input_cost_usd"`
	TotalCacheReadCostUSD  float64        `json:"total_cache_read_cost_usd"`
	TotalOutputCostUSD     float64        `json:"total_output_cost_usd"`
	TotalCostUSD           float64        `json:"total_cost_usd"`
	AvgCostUSD             float64        `json:"avg_cost_usd"`
	TotalCacheSavedUSD     float64        `json:"total_cache_saved_usd"`
	TotalActiveWallSeconds float64        `json:"total_active_wall_seconds"`
	AvgActiveWallSeconds   float64        `json:"avg_active_wall_seconds"`
	TotalWallSeconds       float64        `json:"total_wall_seconds"`
	AvgTotalWallSeconds    float64        `json:"avg_total_wall_seconds"`
	ByApp                  []GroupMetrics `json:"by_app"`
	ByModel                []GroupMetrics `json:"by_model"`
	TopTools               []ToolCount    `json:"top_tools"`
	Timeline               []DayBucket    `json:"timeline"`
}

// GroupMetrics represents aggregated metrics for one app or model bucket.
type GroupMetrics struct {
	Key                    string  `json:"key"`
	Sessions               int     `json:"sessions"`
	SessionsWithTokens     int     `json:"sessions_with_tokens"`
	AvgUserTurns           float64 `json:"avg_user_turns"`
	AvgModelTurns          float64 `json:"avg_model_turns"`
	AvgToolCalls           float64 `json:"avg_tool_calls"`
	AvgTokens              float64 `json:"avg_tokens"`
	InputTokens            int64   `json:"input_tokens"`
	CacheReadTokens        int64   `json:"cache_read_tokens"`
	OutputTokens           int64   `json:"output_tokens"`
	TotalTokens            int64   `json:"total_tokens"`
	TotalCostUSD           float64 `json:"total_cost_usd"`
	AvgCostUSD             float64 `json:"avg_cost_usd"`
	TotalActiveWallSeconds float64 `json:"total_active_wall_seconds"`
	AvgActiveWallSeconds   float64 `json:"avg_active_wall_seconds"`
	AvgTotalWallSeconds    float64 `json:"avg_total_wall_seconds"`
}

// ToolCount pairs a tool name with its invocation count.
type ToolCount struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

// DayBucket aggregates session counts and metrics per calendar day (YYYY-MM-DD).
type DayBucket struct {
	Date              string  `json:"date"`
	Sessions          int     `json:"sessions"`
	UserTurns         int     `json:"user_turns"`
	ModelTurns        int     `json:"model_turns"`
	ToolCalls         int     `json:"tool_calls"`
	TotalTokens       int64   `json:"total_tokens"`
	EstimatedCostUSD  float64 `json:"estimated_cost_usd"`
	ActiveWallSeconds float64 `json:"active_wall_seconds"`
}

// Facets lists available filter values across the loaded dataset.
type Facets struct {
	Apps     []string       `json:"apps"`
	Models   []string       `json:"models"`
	Projects []ProjectFacet `json:"projects"`
}

// SubtreeTotals aggregates metrics for a parent session combined with all its descendant subagents.
type SubtreeTotals struct {
	DescendantCount   int     `json:"descendant_count"`
	UserTurns         int     `json:"user_turns"`
	ModelTurns        int     `json:"model_turns"`
	ToolCalls         int     `json:"tool_calls"`
	InputTokens       int64   `json:"input_tokens"`
	CacheReadTokens   int64   `json:"cache_read_tokens"`
	OutputTokens      int64   `json:"output_tokens"`
	TotalTokens       int64   `json:"total_tokens"`
	EstimatedCostUSD  float64 `json:"estimated_cost_usd"`
	ActiveWallSeconds float64 `json:"active_wall_seconds"`
	TotalWallSeconds  float64 `json:"total_wall_seconds"`
}

// TurnDetail captures refined per-turn metrics for a single session inspection.
type TurnDetail struct {
	Index             int            `json:"index"`
	Kind              string         `json:"kind"`
	PromptPreview     string         `json:"prompt_preview,omitempty"`
	StartedAt         *time.Time     `json:"started_at,omitempty"`
	EndedAt           *time.Time     `json:"ended_at,omitempty"`
	ActiveWallSeconds float64        `json:"active_wall_seconds"`
	ModelTurns        int            `json:"model_turns"`
	Models            []string       `json:"models,omitempty"`
	ToolCalls         int            `json:"tool_calls"`
	ToolBreakdown     map[string]int `json:"tool_breakdown,omitempty"`
	InputTokens       int64          `json:"input_tokens"`
	CacheReadTokens   int64          `json:"cache_read_tokens"`
	OutputTokens      int64          `json:"output_tokens"`
	TotalTokens       int64          `json:"total_tokens"`
	EstimatedCostUSD  float64        `json:"estimated_cost_usd"`
}

// SessionDetail holds full hierarchical and turn-level details for one session.
type SessionDetail struct {
	Session  Session      `json:"session"`
	Parent   *Session     `json:"parent,omitempty"`
	Children []Session    `json:"children,omitempty"`
	Turns    []TurnDetail `json:"turns,omitempty"`
}

// Response is the payload returned by /api/stats.
type Response struct {
	GeneratedAt    time.Time `json:"generated_at"`
	TotalAvailable int       `json:"total_available"`
	EmptySessions  int       `json:"empty_sessions"`
	Filter         Filter    `json:"filter"`
	Summary        Summary   `json:"summary"`
	Facets         Facets    `json:"facets"`
	Sessions       []Session `json:"sessions"`
	Warnings       []string  `json:"warnings,omitempty"`
}

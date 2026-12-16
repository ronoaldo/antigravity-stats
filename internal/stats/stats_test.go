package stats_test

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"antigravity-stats/internal/stats"
)

func TestLoadTestdataE2E(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(wd, "..", "..", "testdata")
	cfg := stats.Config{
		AntigravityDir: filepath.Join(root, "antigravity"),
		CLIDir:         filepath.Join(root, "antigravity-cli"),
	}

	ds, err := stats.Load(cfg)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if len(ds.Sessions) != 2 {
		t.Fatalf("expected 2 sessions, got %d", len(ds.Sessions))
	}

	byID := map[string]stats.Session{}
	for _, s := range ds.Sessions {
		byID[s.ID] = s
	}

	cli := byID["sess-cli-1"]
	if cli.App != "antigravity-cli" {
		t.Errorf("expected app antigravity-cli, got %q", cli.App)
	}
	if cli.Title != "Sessão CLI de Teste" {
		t.Errorf("expected title from pbtxt, got %q", cli.Title)
	}
	if cli.ParseErrors != 1 {
		t.Errorf("expected 1 parse error, got %d", cli.ParseErrors)
	}
	if cli.UserTurns != 2 || cli.ModelTurns != 3 {
		t.Errorf("unexpected turns: user=%d model=%d", cli.UserTurns, cli.ModelTurns)
	}
	if cli.ToolCalls != 3 {
		t.Errorf("expected 3 tool calls, got %d", cli.ToolCalls)
	}
	if cli.InputTokens != 2300 || cli.CacheReadTokens != 3000 || cli.OutputTokens != 280 || cli.TotalTokens != 5580 {
		t.Errorf("unexpected tokens: in=%d cache=%d out=%d total=%d",
			cli.InputTokens, cli.CacheReadTokens, cli.OutputTokens, cli.TotalTokens)
	}
	// Turn 1: 10:00:00 -> 10:00:10 (10s); Turn 2: 10:10:00 -> 10:10:20 (20s) => 30s active
	if math.Abs(cli.ActiveWallSeconds-30) > 0.001 {
		t.Errorf("expected ActiveWallSeconds=30, got %v", cli.ActiveWallSeconds)
	}

	app := byID["sess-app-1"]
	if app.App != "antigravity" || !app.HasTranscript {
		t.Errorf("expected transcript_full.jsonl fallback for sess-app-1: %+v", app)
	}
	if app.HasTokenTelemetry {
		t.Errorf("expected HasTokenTelemetry=false for sess-app-1")
	}
	if math.Abs(app.ActiveWallSeconds-30) > 0.001 {
		t.Errorf("expected ActiveWallSeconds=30 for sess-app-1, got %v", app.ActiveWallSeconds)
	}
}

func TestSummarizeAndFilterWithSQLite(t *testing.T) {
	if _, err := exec.LookPath("sqlite3"); err != nil {
		t.Skip("sqlite3 binary not installed; skipping sqlite metadata test")
	}

	tmp := t.TempDir()
	cliDir := filepath.Join(tmp, "cli")
	appDir := filepath.Join(tmp, "app")
	if err := os.MkdirAll(filepath.Join(cliDir, "brain", "sub-1", ".system_generated", "logs"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cliDir, "brain", "sub-1", ".system_generated", "logs", "transcript.jsonl"), []byte(
		`{"step_index":0,"source":"MODEL","type":"PLANNER_RESPONSE","status":"DONE","created_at":"2026-11-12T10:00:00Z","model":"gemini-4-hydrogen-high","input_tokens":100,"cache_read_tokens":0,"output_tokens":20,"tool_calls":[{"name":"read_file"}]}`+"\n"+
			`{"step_index":1,"source":"MODEL","type":"PLANNER_RESPONSE","status":"DONE","created_at":"2026-11-12T10:00:12Z","model":"gemini-4-hydrogen-high","input_tokens":150,"cache_read_tokens":50,"output_tokens":30,"tool_calls":[]}`+"\n",
	), 0o644); err != nil {
		t.Fatal(err)
	}

	dbPath := filepath.Join(cliDir, "conversation_summaries.db")
	sql := `
CREATE TABLE conversation_summaries (
  conversation_id TEXT PRIMARY KEY,
  title TEXT NOT NULL DEFAULT "",
  step_count INTEGER NOT NULL DEFAULT 0,
  last_modified_time DATETIME NOT NULL,
  workspace_uris TEXT NOT NULL DEFAULT "[]",
  source TEXT NOT NULL DEFAULT "",
  project_id TEXT NOT NULL DEFAULT "",
  agent_name TEXT NOT NULL DEFAULT "",
  parent_conversation_id TEXT NOT NULL DEFAULT "",
  nesting_depth INTEGER NOT NULL DEFAULT 0,
  app_data_dir TEXT NOT NULL DEFAULT ""
);
INSERT INTO conversation_summaries VALUES ('sub-1', 'Subagente Pesquisa', 2, '2026-11-12T10:00:12Z', '["file:///home/user/proj"]', '', 'p1', 'research', 'main-1', 1, 'antigravity-cli');
INSERT INTO conversation_summaries VALUES ('main-1', 'Conversa Principal', 10, '2026-11-12T09:50:00Z', '["file:///home/user/proj"]', '', 'p1', '', '', 0, 'antigravity-cli');
`
	cmd := exec.Command("sqlite3", dbPath, sql)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("failed to create sqlite test db: %v (%s)", err, string(out))
	}

	ds, err := stats.Load(stats.Config{AntigravityDir: appDir, CLIDir: cliDir})
	if err != nil {
		t.Fatal(err)
	}
	if len(ds.Sessions) != 2 {
		t.Fatalf("expected 2 sessions, got %d", len(ds.Sessions))
	}

	onlySub := stats.BuildResponse(ds, stats.Filter{SubagentMode: stats.SubagentOnly})
	if len(onlySub.Sessions) != 1 || onlySub.Sessions[0].ID != "sub-1" {
		t.Fatalf("expected only sub-1, got %+v", onlySub.Sessions)
	}
	if onlySub.Sessions[0].Workspaces[0] != "/home/user/proj" {
		t.Errorf("unexpected workspace: %v", onlySub.Sessions[0].Workspaces)
	}
	if math.Abs(onlySub.Summary.AvgActiveWallSeconds-12) > 0.001 {
		t.Errorf("expected 12s active wall for subagent without USER_INPUT, got %v", onlySub.Summary.AvgActiveWallSeconds)
	}
	if len(onlySub.Summary.ByModel) != 1 || math.Abs(onlySub.Summary.ByModel[0].TotalActiveWallSeconds-12) > 0.001 {
		t.Errorf("expected ByModel[0].TotalActiveWallSeconds=12, got %+v", onlySub.Summary.ByModel)
	}

	noSub := stats.BuildResponse(ds, stats.Filter{SubagentMode: stats.SubagentExclude})
	if len(noSub.Sessions) != 1 || noSub.Sessions[0].ID != "main-1" {
		t.Fatalf("expected only main-1, got %+v", noSub.Sessions)
	}
	mainSess := noSub.Sessions[0]
	if mainSess.ChildCount != 1 || mainSess.DescendantCount != 1 || mainSess.Subtree == nil {
		t.Fatalf("expected parent main-1 to link sub-1: %+v", mainSess)
	}
	if mainSess.Subtree.TotalTokens != 350 {
		t.Errorf("expected subtree TotalTokens=350, got %d", mainSess.Subtree.TotalTokens)
	}
	if onlySub.Sessions[0].ParentTitle != "Conversa Principal" {
		t.Errorf("expected ParentTitle 'Conversa Principal', got %q", onlySub.Sessions[0].ParentTitle)
	}
}

func TestTranscriptHierarchyAndDetail(t *testing.T) {
	tmp := t.TempDir()
	cliDir := filepath.Join(tmp, "cli")
	appDir := filepath.Join(tmp, "app")
	for _, id := range []string{"parent-1", "child-1"} {
		if err := os.MkdirAll(filepath.Join(cliDir, "brain", id, ".system_generated", "logs"), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	parentTranscript := `{"step_index":0,"source":"USER_EXPLICIT","type":"USER_INPUT","status":"DONE","created_at":"2026-11-20T10:00:00Z","content":"<USER_REQUEST>\nInvestigue o código\n</USER_REQUEST>"}` + "\n" +
		`{"step_index":1,"source":"MODEL","type":"PLANNER_RESPONSE","status":"DONE","created_at":"2026-11-20T10:00:05Z","model":"gemini-4-hydrogen-high","input_tokens":500,"cache_read_tokens":0,"output_tokens":50,"tool_calls":[{"name":"invoke_subagent"}]}` + "\n" +
		`{"step_index":2,"source":"MODEL","type":"GENERIC","status":"DONE","created_at":"2026-11-20T10:00:07Z","content":"Created the following subagent:\n{\n  \"conversationId\": \"child-1\"\n}"}` + "\n" +
		`{"step_index":3,"source":"MODEL","type":"PLANNER_RESPONSE","status":"DONE","created_at":"2026-11-20T10:00:20Z","model":"gemini-4-hydrogen-high","input_tokens":200,"cache_read_tokens":400,"output_tokens":80,"tool_calls":[]}` + "\n"

	childTranscript := `{"step_index":0,"source":"MODEL","type":"PLANNER_RESPONSE","status":"DONE","created_at":"2026-11-20T10:00:08Z","model":"gemini-3-flash","input_tokens":100,"cache_read_tokens":0,"output_tokens":40,"tool_calls":[{"name":"read_file"}]}` + "\n" +
		`{"step_index":1,"source":"MODEL","type":"PLANNER_RESPONSE","status":"DONE","created_at":"2026-11-20T10:00:18Z","model":"gemini-3-flash","input_tokens":150,"cache_read_tokens":100,"output_tokens":60,"tool_calls":[]}` + "\n"

	if err := os.WriteFile(filepath.Join(cliDir, "brain", "parent-1", ".system_generated", "logs", "transcript.jsonl"), []byte(parentTranscript), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cliDir, "brain", "child-1", ".system_generated", "logs", "transcript.jsonl"), []byte(childTranscript), 0o644); err != nil {
		t.Fatal(err)
	}

	ds, err := stats.Load(stats.Config{AntigravityDir: appDir, CLIDir: cliDir})
	if err != nil {
		t.Fatal(err)
	}

	detail, found, err := stats.LoadSessionDetail(ds, "antigravity-cli", "parent-1")
	if err != nil || !found {
		t.Fatalf("LoadSessionDetail parent failed: found=%v err=%v", found, err)
	}
	if detail.Session.ChildCount != 1 || len(detail.Children) != 1 || detail.Children[0].ID != "child-1" {
		t.Fatalf("expected child-1 linked via transcript, got children=%+v", detail.Children)
	}
	if detail.Session.Subtree == nil || detail.Session.Subtree.TotalTokens != 1680 || detail.Session.Subtree.ToolCalls != 2 {
		t.Fatalf("unexpected subtree totals: %+v", detail.Session.Subtree)
	}
	if len(detail.Turns) != 1 || detail.Turns[0].PromptPreview != "Investigue o código" || detail.Turns[0].ModelTurns != 2 {
		t.Fatalf("unexpected turn details: %+v", detail.Turns)
	}

	childDetail, found, err := stats.LoadSessionDetail(ds, "antigravity-cli", "child-1")
	if err != nil || !found {
		t.Fatalf("LoadSessionDetail child failed: found=%v err=%v", found, err)
	}
	if childDetail.Parent == nil || childDetail.Parent.ID != "parent-1" {
		t.Fatalf("expected child parent link to parent-1, got %+v", childDetail.Parent)
	}
}

func TestExports(t *testing.T) {
	now := time.Date(2026, 11, 15, 12, 0, 0, 0, time.UTC)
	ds := stats.Dataset{
		Sessions: []stats.Session{
			{
				ID:                "s1",
				App:               "antigravity-cli",
				Title:             "Sessão <script>alert(1)</script>",
				PrimaryModel:      "gemini-4-hydrogen-high",
				Models:            []string{"gemini-4-hydrogen-high"},
				StartedAt:         &now,
				HasTranscript:     true,
				HasTokenTelemetry: true,
				UserTurns:         2,
				ModelTurns:        4,
				ToolCalls:         5,
				TotalTokens:       1500,
				ActiveWallSeconds: 45,
				ToolBreakdown:     map[string]int{"read_file": 5},
			},
		},
	}
	resp := stats.BuildResponse(ds, stats.Filter{})

	csvBytes, err := stats.ExportCSV(resp)
	if err != nil {
		t.Fatal(err)
	}
	// Strip UTF-8 BOM before parsing CSV.
	csvBody := bytes.TrimPrefix(csvBytes, []byte{0xEF, 0xBB, 0xBF})
	records, err := csv.NewReader(bytes.NewReader(csvBody)).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 2 || records[1][0] != "s1" {
		t.Fatalf("unexpected csv records: %+v", records)
	}

	jsonBytes, err := stats.ExportJSON(resp)
	if err != nil {
		t.Fatal(err)
	}
	var decoded stats.Response
	if err := json.Unmarshal(jsonBytes, &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded.Summary.TotalSessions != 1 || decoded.Summary.TotalTokens != 1500 {
		t.Fatalf("unexpected json summary: %+v", decoded.Summary)
	}

	htmlBytes, err := stats.ExportHTML(resp)
	if err != nil {
		t.Fatal(err)
	}
	htmlStr := string(htmlBytes)
	if strings.Contains(htmlStr, "<script>alert(1)</script>") {
		t.Fatalf("HTML export did not escape script tag")
	}
	if !strings.Contains(htmlStr, "1,500") {
		t.Fatalf("HTML export missing formatted total tokens")
	}
}

func TestCrossDBDeduplicationAndModelInference(t *testing.T) {
	if _, err := exec.LookPath("sqlite3"); err != nil {
		t.Skip("sqlite3 binary not installed")
	}

	tmp := t.TempDir()
	appDir := filepath.Join(tmp, "antigravity")
	cliDir := filepath.Join(tmp, "antigravity-cli")
	if err := os.MkdirAll(appDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(cliDir, "brain", "dup-1", ".system_generated", "logs"), 0o755); err != nil {
		t.Fatal(err)
	}

	// Simulate cross-indexed DB where antigravity DB also has a stub row with empty app_data_dir.
	schema := `
CREATE TABLE conversation_summaries (
  conversation_id TEXT PRIMARY KEY,
  title TEXT NOT NULL DEFAULT "",
  step_count INTEGER NOT NULL DEFAULT 0,
  last_modified_time DATETIME NOT NULL,
  workspace_uris TEXT NOT NULL DEFAULT "[]",
  source TEXT NOT NULL DEFAULT "",
  project_id TEXT NOT NULL DEFAULT "",
  agent_name TEXT NOT NULL DEFAULT "",
  parent_conversation_id TEXT NOT NULL DEFAULT "",
  nesting_depth INTEGER NOT NULL DEFAULT 0,
  app_data_dir TEXT NOT NULL DEFAULT ""
);`
	for dbPath, insert := range map[string]string{
		filepath.Join(appDir, "conversation_summaries.db"): schema + `INSERT INTO conversation_summaries VALUES ('dup-1', '', 87, '2026-12-01T14:31:00Z', '[]', '', '', '', '', 0, '');`,
		filepath.Join(cliDir, "conversation_summaries.db"): schema + `INSERT INTO conversation_summaries VALUES ('dup-1', 'Unknown G', 87, '2026-12-01T14:31:00Z', '[]', '', '', '', '', 0, 'antigravity-cli');`,
	} {
		cmd := exec.Command("sqlite3", dbPath, insert)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("sqlite3 failed: %v (%s)", err, string(out))
		}
	}

	tr := `{"step_index":0,"source":"USER_EXPLICIT","type":"USER_INPUT","status":"DONE","created_at":"2026-12-01T14:30:00Z","content":"<USER_REQUEST>oi</USER_REQUEST>\n<USER_SETTINGS_CHANGE>\nThe user changed setting ` + "`Model Selection`" + ` from None to Gemini 4 Hydrogen (High).\n</USER_SETTINGS_CHANGE>"}` + "\n" +
		`{"step_index":1,"source":"MODEL","type":"PLANNER_RESPONSE","status":"DONE","created_at":"2026-12-01T14:30:05Z","input_tokens":500,"cache_read_tokens":0,"output_tokens":20}` + "\n"

	if err := os.WriteFile(filepath.Join(cliDir, "brain", "dup-1", ".system_generated", "logs", "transcript.jsonl"), []byte(tr), 0o644); err != nil {
		t.Fatal(err)
	}

	ds, err := stats.Load(stats.Config{AntigravityDir: appDir, CLIDir: cliDir})
	if err != nil {
		t.Fatal(err)
	}
	if len(ds.Sessions) != 1 {
		t.Fatalf("expected 1 deduplicated session, got %d: %+v", len(ds.Sessions), ds.Sessions)
	}
	s := ds.Sessions[0]
	if s.App != "antigravity-cli" || !s.HasTranscript || s.Title != "Unknown G" {
		t.Fatalf("unexpected merged session: %+v", s)
	}
	if s.PrimaryModel != "gemini-4-hydrogen-high" {
		t.Errorf("expected inferred model 'gemini-4-hydrogen-high', got %q", s.PrimaryModel)
	}
}

func TestTelemetryFilterModes(t *testing.T) {
	ds := stats.Dataset{
		Sessions: []stats.Session{
			{ID: "full", HasTranscript: true, HasTokenTelemetry: true, StepCount: 10, TotalTokens: 100},
			{ID: "partial-log", HasTranscript: true, HasTokenTelemetry: false, StepCount: 8},
			{ID: "empty", HasTranscript: false, HasTokenTelemetry: false, StepCount: 0},
		},
	}

	tokensOnly := stats.BuildResponse(ds, stats.Filter{TelemetryMode: stats.TelemetryTokens})
	if len(tokensOnly.Sessions) != 1 || tokensOnly.Sessions[0].ID != "full" {
		t.Fatalf("TelemetryTokens unexpected: %+v", tokensOnly.Sessions)
	}
	if tokensOnly.TotalAvailable != 3 || tokensOnly.EmptySessions != 1 {
		t.Fatalf("unexpected availability counts: %+v", tokensOnly)
	}

	withPartial := stats.BuildResponse(ds, stats.Filter{TelemetryMode: stats.TelemetryPartial})
	if len(withPartial.Sessions) != 2 {
		t.Fatalf("TelemetryPartial expected 2 sessions, got %d", len(withPartial.Sessions))
	}

	all := stats.BuildResponse(ds, stats.Filter{TelemetryMode: stats.TelemetryAll})
	if len(all.Sessions) != 3 {
		t.Fatalf("TelemetryAll expected 3 sessions, got %d", len(all.Sessions))
	}
}

func TestGenMetadataModelFallback(t *testing.T) {
	if _, err := exec.LookPath("sqlite3"); err != nil {
		t.Skip("sqlite3 binary not installed")
	}

	tmp := t.TempDir()
	cliDir := filepath.Join(tmp, "antigravity-cli")
	appDir := filepath.Join(tmp, "antigravity")
	if err := os.MkdirAll(filepath.Join(cliDir, "brain", "sub-gen", ".system_generated", "logs"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(cliDir, "conversations"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(appDir, "brain", "pb-sess", ".system_generated", "logs"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(appDir, "conversations"), 0o755); err != nil {
		t.Fatal(err)
	}

	tr := `{"step_index":0,"source":"MODEL","type":"PLANNER_RESPONSE","status":"DONE","created_at":"2026-11-14T01:23:35Z","input_tokens":1000,"cache_read_tokens":0,"output_tokens":50}` + "\n"
	if err := os.WriteFile(filepath.Join(cliDir, "brain", "sub-gen", ".system_generated", "logs", "transcript.jsonl"), []byte(tr), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(appDir, "brain", "pb-sess", ".system_generated", "logs", "transcript.jsonl"), []byte(tr), 0o644); err != nil {
		t.Fatal(err)
	}

	// Build protobuf wire bytes for field 19 (tag 0x9a 0x01) + len + model string.
	dbSQL := `CREATE TABLE gen_metadata (idx INTEGER PRIMARY KEY, data BLOB);` +
		`INSERT INTO gen_metadata VALUES (0, X'08019A011767656D696E692D332E382D666C6173682D746965726564A201020801');`
	cmd := exec.Command("sqlite3", filepath.Join(cliDir, "conversations", "sub-gen.db"), dbSQL)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("sqlite3 failed: %v (%s)", err, string(out))
	}

	pbPayload := append([]byte{0x08, 0x01, 0x9a, 0x01, byte(len("gemini-4-hydrogen"))}, []byte("gemini-4-hydrogen")...)
	if err := os.WriteFile(filepath.Join(appDir, "conversations", "pb-sess.pb"), pbPayload, 0o644); err != nil {
		t.Fatal(err)
	}

	ds, err := stats.Load(stats.Config{AntigravityDir: appDir, CLIDir: cliDir})
	if err != nil {
		t.Fatal(err)
	}
	byID := map[string]stats.Session{}
	for _, s := range ds.Sessions {
		byID[s.ID] = s
	}
	if got := byID["sub-gen"].PrimaryModel; got != "gemini-3.8-flash-tiered" {
		t.Errorf("expected sub-gen PrimaryModel 'gemini-3.8-flash-tiered', got %q", got)
	}
	if got := byID["pb-sess"].PrimaryModel; got != "gemini-4-hydrogen" {
		t.Errorf("expected pb-sess PrimaryModel 'gemini-4-hydrogen', got %q", got)
	}
}

func TestPricingAndCostCalculation(t *testing.T) {
	tbl := stats.DefaultPricingTable()

	// gemini-4-hydrogen-high: $1.50 in, $0.075 cache, $7.50 out per 1M
	cb, ok := tbl.Calculate("gemini-4-hydrogen-high", 1_000_000, 2_000_000, 100_000)
	if !ok {
		t.Fatal("expected rate lookup for gemini-4-hydrogen-high")
	}
	// 1.50 + 0.15 + 0.75 = 2.40
	if math.Abs(cb.TotalUSD-2.40) > 1e-6 {
		t.Errorf("expected TotalUSD=2.40, got %v", cb.TotalUSD)
	}
	// cache saved: 2*(1.50 - 0.075) = 2.85
	if math.Abs(cb.CacheSavedUSD-2.85) > 1e-6 {
		t.Errorf("expected CacheSavedUSD=2.85, got %v", cb.CacheSavedUSD)
	}

	// Ensure prefix boundary doesn't confuse gemini-3 with gemini-3.8-flash-tiered
	if r, ok := tbl.Lookup("gemini-3.8-flash-tiered"); !ok || r.InputPer1M != 0.75 {
		t.Errorf("expected flash rate 0.75 for gemini-3.8-flash-tiered, got %+v ok=%v", r, ok)
	}
	if r, ok := tbl.Lookup("gemini-3"); !ok || r.InputPer1M != 2.00 {
		t.Errorf("expected pro rate 2.00 for gemini-3, got %+v ok=%v", r, ok)
	}

	// Custom pricing override file + mixed-model transcript cost calculation
	tmp := t.TempDir()
	pricingFile := filepath.Join(tmp, "pricing.json")
	if err := os.WriteFile(pricingFile, []byte(`{"gemini-4-hydrogen-high":{"input_per_1m":2.0,"cache_read_per_1m":0.1,"output_per_1m":10.0}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	cliDir := filepath.Join(tmp, "cli")
	if err := os.MkdirAll(filepath.Join(cliDir, "brain", "cost-1", ".system_generated", "logs"), 0o755); err != nil {
		t.Fatal(err)
	}
	tr := `{"step_index":0,"source":"USER_EXPLICIT","type":"USER_INPUT","status":"DONE","created_at":"2026-11-25T10:00:00Z","content":"oi"}` + "\n" +
		`{"step_index":1,"source":"MODEL","type":"PLANNER_RESPONSE","status":"DONE","created_at":"2026-11-25T10:00:05Z","model":"gemini-4-hydrogen-high","input_tokens":500000,"cache_read_tokens":1000000,"output_tokens":50000}` + "\n" +
		`{"step_index":2,"source":"MODEL","type":"PLANNER_RESPONSE","status":"DONE","created_at":"2026-11-25T10:00:10Z","model":"gemini-3.8-flash-tiered","input_tokens":1000000,"cache_read_tokens":0,"output_tokens":0}` + "\n"
	if err := os.WriteFile(filepath.Join(cliDir, "brain", "cost-1", ".system_generated", "logs", "transcript.jsonl"), []byte(tr), 0o644); err != nil {
		t.Fatal(err)
	}

	ds, err := stats.Load(stats.Config{CLIDir: cliDir, PricingPath: pricingFile})
	if err != nil {
		t.Fatal(err)
	}
	if len(ds.Sessions) != 1 {
		t.Fatalf("expected 1 session, got %d", len(ds.Sessions))
	}
	// Step 1 (custom hydrogen): 0.5*2.0 + 1.0*0.1 + 0.05*10.0 = 1.0 + 0.1 + 0.5 = 1.60
	// Step 2 (default flash): 1.0*0.75 = 0.75 => Total = 2.35
	if math.Abs(ds.Sessions[0].EstimatedCostUSD-2.35) > 1e-6 {
		t.Errorf("expected mixed-model EstimatedCostUSD=2.35, got %v", ds.Sessions[0].EstimatedCostUSD)
	}

	detail, found, err := stats.LoadSessionDetail(ds, "antigravity-cli", "cost-1")
	if err != nil || !found || len(detail.Turns) != 1 {
		t.Fatalf("LoadSessionDetail failed: found=%v err=%v turns=%d", found, err, len(detail.Turns))
	}
	if math.Abs(detail.Turns[0].EstimatedCostUSD-2.35) > 1e-6 {
		t.Errorf("expected turn EstimatedCostUSD=2.35, got %v", detail.Turns[0].EstimatedCostUSD)
	}
}

func TestPromoPricingBeforeDecember(t *testing.T) {
	tbl := stats.DefaultPricingTable()
	brt := time.FixedZone("BRT", -3*3600)
	before := time.Date(2026, 11, 30, 23, 59, 59, 0, brt)
	after := time.Date(2026, 12, 1, 0, 0, 0, 0, brt)
	for _, model := range []string{"gemini-4-argon-high", "gemini-4-carbon"} {
		// promo: 2 + 0.10*1 + 10*0.1 = 3.10 ; standard: 4 + 0.2 + 2 = 6.20 (1M in, 1M cache, 100k out)
		cb, _ := tbl.CalculateAt(model, before, 1_000_000, 1_000_000, 100_000)
		if math.Abs(cb.TotalUSD-3.10) > 1e-6 {
			t.Errorf("%s promo: got %v want 3.10", model, cb.TotalUSD)
		}
		cb, _ = tbl.CalculateAt(model, after, 1_000_000, 1_000_000, 100_000)
		if math.Abs(cb.TotalUSD-6.20) > 1e-6 {
			t.Errorf("%s standard: got %v want 6.20", model, cb.TotalUSD)
		}
	}
	// Non-promo model is unaffected by date.
	a, _ := tbl.CalculateAt("gemini-4-neon", before, 1_000_000, 0, 0)
	if math.Abs(a.TotalUSD-3.00) > 1e-6 {
		t.Errorf("neon: got %v", a.TotalUSD)
	}
}

func TestFilterClipsUsageByEventTime(t *testing.T) {
	day := func(d int) time.Time { return time.Date(2026, 11, d, 12, 0, 0, 0, time.UTC) }
	start := day(1)
	s := stats.Session{
		ID: "long", StartedAt: &start, HasTranscript: true, HasTokenTelemetry: true,
		InputTokens: 300, TotalTokens: 300, EstimatedCostUSD: 3,
		Usage: []stats.UsageEvent{
			{At: day(1), InputTokens: 100, InputCostUSD: 1},
			{At: day(10), InputTokens: 100, InputCostUSD: 1},
			{At: day(20), InputTokens: 100, InputCostUSD: 1},
		},
	}
	from, to := day(5), day(15)
	out := stats.FilterSessions([]stats.Session{s}, stats.Filter{From: &from, To: &to})
	if len(out) != 1 || out[0].TotalTokens != 100 || math.Abs(out[0].EstimatedCostUSD-1) > 1e-9 {
		t.Fatalf("expected only the day-10 event, got %+v", out)
	}
	// Session starting before the window is kept; window with no events drops it.
	f2, t2 := day(25), day(28)
	if got := stats.FilterSessions([]stats.Session{s}, stats.Filter{From: &f2, To: &t2}); len(got) != 0 {
		t.Fatalf("expected no sessions, got %d", len(got))
	}
	// Window is not leaked across sessions, and the timeline uses event days.
	sum := stats.Summarize([]stats.Session{s})
	if len(sum.Timeline) != 3 || sum.Timeline[1].TotalTokens != 100 {
		t.Fatalf("unexpected timeline: %+v", sum.Timeline)
	}
}

func TestFilterByProjects(t *testing.T) {
	sessions := []stats.Session{
		{ID: "a", Projects: []string{"/w/driveway"}, TotalTokens: 10, EstimatedCostUSD: 1},
		{ID: "b", Projects: []string{"/w/other"}, TotalTokens: 20, EstimatedCostUSD: 5},
		{ID: "c", TotalTokens: 5, EstimatedCostUSD: 2},
	}
	ids := func(f stats.Filter) string {
		var out string
		for _, s := range stats.FilterSessions(sessions, f) {
			out += s.ID
		}
		return out
	}
	if got := ids(stats.Filter{Projects: []string{"/w/driveway"}}); got != "a" {
		t.Errorf("driveway: got %q", got)
	}
	if got := ids(stats.Filter{Projects: []string{"/w/driveway", stats.ProjectNone}}); got != "ac" {
		t.Errorf("multi: got %q", got)
	}
	if got := ids(stats.Filter{}); got != "abc" {
		t.Errorf("all: got %q", got)
	}
	// Facets ignore the project selection and are ordered by cost, "none" last.
	resp := stats.BuildResponse(stats.Dataset{Sessions: sessions}, stats.Filter{Projects: []string{"/w/driveway"}})
	var keys []string
	for _, p := range resp.Facets.Projects {
		keys = append(keys, p.Key)
	}
	if len(keys) != 3 || keys[0] != "/w/other" || keys[1] != "/w/driveway" || keys[2] != stats.ProjectNone {
		t.Errorf("facet order: %v", keys)
	}
	if resp.Summary.TotalSessions != 1 {
		t.Errorf("summary sessions: %d", resp.Summary.TotalSessions)
	}
}

func TestProjectResolverSymlinkAndAlias(t *testing.T) {
	dir := t.TempDir()
	real := filepath.Join(dir, "real", "proj")
	if err := os.MkdirAll(real, 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link")
	if err := os.Symlink(filepath.Join(dir, "real"), link); err != nil {
		t.Skip("symlinks unavailable")
	}
	cfg := filepath.Join(dir, "projects.json")
	old := filepath.Join(dir, "gone", "old-name")
	body := fmt.Sprintf(`{"Nice":[%q,%q]}`, filepath.Join(dir, "real", "other"), old)
	if err := os.WriteFile(cfg, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	r, err := stats.NewProjectResolver(cfg)
	if err != nil {
		t.Fatal(err)
	}
	a := r.Resolve([]string{filepath.Join(link, "proj")})
	b := r.Resolve([]string{real})
	if len(a) != 1 || len(b) != 1 || a[0] != b[0] {
		t.Errorf("symlink should collapse: %v %v", a, b)
	}
	c := r.Resolve([]string{old})
	d := r.Resolve([]string{filepath.Join(link, "other")})
	if len(c) != 1 || c[0] != "Nice" || len(d) != 1 || d[0] != "Nice" {
		t.Errorf("alias should merge renamed folders: %v %v", c, d)
	}
}

func TestSDKSessionClassificationAndDir(t *testing.T) {
	tmp := t.TempDir()
	agDir := filepath.Join(tmp, "antigravity")
	sdkDir1 := filepath.Join(tmp, "antigravity-sdk")
	sdkDir2 := filepath.Join(tmp, "custom-sdk-agent")

	writeTranscript := func(rootDir, id, model string, tokens int64) {
		t.Helper()
		logsDir := filepath.Join(rootDir, "brain", id, ".system_generated", "logs")
		if err := os.MkdirAll(logsDir, 0o755); err != nil {
			t.Fatalf("mkdir: %v", err)
		}
		lines := fmt.Sprintf(
			"{\"step_index\":0,\"source\":\"USER_EXPLICIT\",\"type\":\"USER_INPUT\",\"created_at\":\"2026-12-10T10:00:00Z\",\"content\":\"hi\"}\n"+
				"{\"step_index\":1,\"source\":\"MODEL\",\"type\":\"PLANNER_RESPONSE\",\"created_at\":\"2026-12-10T10:00:05Z\",\"model\":%q,\"input_tokens\":%d,\"output_tokens\":10}\n",
			model, tokens,
		)
		if err := os.WriteFile(filepath.Join(logsDir, "transcript.jsonl"), []byte(lines), 0o644); err != nil {
			t.Fatalf("write transcript: %v", err)
		}
	}

	// Standard Antigravity IDE UUID session inside antigravity/brain.
	const ideID = "425872dc-5583-4de4-a8ee-f76c785b14fb"
	// SDK session written to default ~/.gemini/antigravity/brain with a 32-char hex ID (not in DB).
	const defaultSDKID = "43be657b795be3c73ac1ba7793be3d1b"
	// SDK sessions written to explicit app_data_dir paths passed via -sdk-dir.
	const customSDKID1 = "sdk-session-1"
	const customSDKID2 = "sdk-session-2"

	writeTranscript(agDir, ideID, "gemini-4-neon-medium", 1000)
	writeTranscript(agDir, defaultSDKID, "google/gemma-4-26B-A4B", 500)
	writeTranscript(sdkDir1, customSDKID1, "google/gemma-4-26B-A4B", 200)
	writeTranscript(sdkDir2, customSDKID2, "gemini-3.8-flash", 300)

	ds, err := stats.Load(stats.Config{
		AntigravityDir: agDir,
		SDKDir:         sdkDir1 + string(os.PathListSeparator) + sdkDir2,
	})
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}

	byID := make(map[string]stats.Session, len(ds.Sessions))
	for _, s := range ds.Sessions {
		byID[s.ID] = s
	}

	if got := byID[ideID].App; got != "antigravity" {
		t.Errorf("expected IDE session %s to have app antigravity, got %q", ideID, got)
	}
	for _, id := range []string{defaultSDKID, customSDKID1, customSDKID2} {
		if got := byID[id].App; got != "antigravity-sdk" {
			t.Errorf("expected SDK session %s to have app antigravity-sdk, got %q", id, got)
		}
	}

	sdkOnly := stats.BuildResponse(ds, stats.Filter{App: "antigravity-sdk", TelemetryMode: stats.TelemetryTokens})
	if sdkOnly.Summary.TotalSessions != 3 {
		t.Fatalf("expected 3 antigravity-sdk sessions, got %d", sdkOnly.Summary.TotalSessions)
	}
	if sdkOnly.Summary.TotalInputTokens != 1000 {
		t.Errorf("expected 1000 SDK input tokens, got %d", sdkOnly.Summary.TotalInputTokens)
	}

	agOnly := stats.BuildResponse(ds, stats.Filter{App: "antigravity", TelemetryMode: stats.TelemetryTokens})
	if agOnly.Summary.TotalSessions != 1 || agOnly.Sessions[0].ID != ideID {
		t.Fatalf("expected only IDE session in antigravity filter, got %+v", agOnly.Sessions)
	}
}

func TestSubagentInheritsParentProjects(t *testing.T) {
	if _, err := exec.LookPath("sqlite3"); err != nil {
		t.Skip("sqlite3 not available in PATH")
	}

	tmp := t.TempDir()
	agDir := filepath.Join(tmp, "antigravity")
	if err := os.MkdirAll(agDir, 0o755); err != nil {
		t.Fatal(err)
	}

	writeTranscript := func(id string, tokens int64) {
		t.Helper()
		logsDir := filepath.Join(agDir, "brain", id, ".system_generated", "logs")
		if err := os.MkdirAll(logsDir, 0o755); err != nil {
			t.Fatalf("mkdir: %v", err)
		}
		lines := fmt.Sprintf(
			"{\"step_index\":0,\"source\":\"USER_EXPLICIT\",\"type\":\"USER_INPUT\",\"created_at\":\"2026-12-16T09:00:00Z\",\"content\":\"hi\"}\n"+
				"{\"step_index\":1,\"source\":\"MODEL\",\"type\":\"PLANNER_RESPONSE\",\"created_at\":\"2026-12-16T09:00:05Z\",\"model\":\"gemini-4-hydrogen-medium\",\"input_tokens\":%d,\"output_tokens\":10}\n",
			tokens,
		)
		if err := os.WriteFile(filepath.Join(logsDir, "transcript.jsonl"), []byte(lines), 0o644); err != nil {
			t.Fatalf("write transcript: %v", err)
		}
	}

	writeTranscript("parent-1", 100)
	writeTranscript("sub-wt", 200)
	writeTranscript("grandchild-wt", 50)
	writeTranscript("standalone-main", 40)

	dbPath := filepath.Join(agDir, "conversation_summaries.db")
	sql := `
CREATE TABLE conversation_summaries (
  conversation_id TEXT PRIMARY KEY,
  title TEXT NOT NULL DEFAULT "",
  step_count INTEGER NOT NULL DEFAULT 0,
  last_modified_time DATETIME NOT NULL,
  workspace_uris TEXT NOT NULL DEFAULT "[]",
  source TEXT NOT NULL DEFAULT "",
  project_id TEXT NOT NULL DEFAULT "",
  agent_name TEXT NOT NULL DEFAULT "",
  parent_conversation_id TEXT NOT NULL DEFAULT "",
  nesting_depth INTEGER NOT NULL DEFAULT 0,
  app_data_dir TEXT NOT NULL DEFAULT ""
);
INSERT INTO conversation_summaries VALUES ('parent-1', 'Driveway Main', 4, '2026-12-16T09:00:05Z', '["file:///w/driveway"]', '', '', '', '', 0, 'antigravity');
INSERT INTO conversation_summaries VALUES ('sub-wt', 'Subagent Worktree', 2, '2026-12-16T09:01:05Z', '["file:///home/user/.gemini/antigravity/worktrees/sub-wt","file:///w/driveway"]', '', '', 'coder', 'parent-1', 1, 'antigravity');
INSERT INTO conversation_summaries VALUES ('grandchild-wt', 'Grandchild Worktree', 2, '2026-12-16T09:02:05Z', '["file:///home/user/.gemini/antigravity/worktrees/grandchild-wt"]', '', '', 'reviewer', 'sub-wt', 2, 'antigravity');
INSERT INTO conversation_summaries VALUES ('standalone-main', 'Standalone Worktree Main', 2, '2026-12-16T09:03:05Z', '["file:///home/user/worktrees/feature-wt"]', '', '', '', '', 0, 'antigravity');
`
	cmd := exec.Command("sqlite3", dbPath, sql)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("failed to create sqlite test db: %v (%s)", err, string(out))
	}

	ds, err := stats.Load(stats.Config{AntigravityDir: agDir})
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}

	byID := make(map[string]stats.Session, len(ds.Sessions))
	for _, s := range ds.Sessions {
		byID[s.ID] = s
	}

	for _, id := range []string{"sub-wt", "grandchild-wt"} {
		s := byID[id]
		if len(s.Projects) != 1 || s.Projects[0] != "/w/driveway" {
			t.Errorf("expected %s to inherit [/w/driveway], got %v", id, s.Projects)
		}
		if len(s.Workspaces) == 0 {
			t.Errorf("expected %s to preserve raw Workspaces for inspection", id)
		}
	}

	resp := stats.BuildResponse(ds, stats.Filter{})
	facetsByKey := make(map[string]stats.ProjectFacet, len(resp.Facets.Projects))
	for _, f := range resp.Facets.Projects {
		facetsByKey[f.Key] = f
	}
	if len(facetsByKey) != 2 {
		t.Fatalf("expected exactly 2 project facets (driveway and feature-wt), got %+v", resp.Facets.Projects)
	}
	dw, ok := facetsByKey["/w/driveway"]
	if !ok {
		t.Fatalf("missing /w/driveway facet: %+v", resp.Facets.Projects)
	}
	// parent (110) + sub-wt (210) + grandchild-wt (60) = 380 tokens across 3 sessions.
	if dw.Sessions != 3 || dw.TotalTokens != 380 {
		t.Errorf("expected /w/driveway sessions=3 tokens=380, got sessions=%d tokens=%d", dw.Sessions, dw.TotalTokens)
	}
	if wt, ok := facetsByKey["/home/user/worktrees/feature-wt"]; !ok || wt.Sessions != 1 || wt.TotalTokens != 50 {
		t.Errorf("expected standalone main worktree preserved with 1 session / 50 tokens, got %+v", wt)
	}
}

func TestProjectResolverRegexAndConfigHelpers(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "nested", "projects.json")

	cfg, err := stats.LoadProjectsConfig(cfgPath)
	if err != nil {
		t.Fatalf("LoadProjectsConfig missing file: %v", err)
	}
	if len(cfg) != 0 {
		t.Fatalf("expected empty config, got %+v", cfg)
	}

	added, err := stats.AddProjectPatterns(cfg, "datalab", []string{"agy_ping_.*", "re:datalab_setup_\\d+"}, true)
	if err != nil {
		t.Fatalf("AddProjectPatterns failed: %v", err)
	}
	if len(added) != 2 || added[0] != "re:agy_ping_.*" || added[1] != "re:datalab_setup_\\d+" {
		t.Fatalf("unexpected added patterns: %v", added)
	}
	// Duplicate add should be ignored cleanly.
	dupAdded, err := stats.AddProjectPatterns(cfg, "datalab", []string{"agy_ping_.*"}, true)
	if err != nil {
		t.Fatalf("duplicate AddProjectPatterns failed: %v", err)
	}
	if len(dupAdded) != 0 {
		t.Fatalf("expected 0 newly added on duplicate, got %v", dupAdded)
	}

	if err := stats.SaveProjectsConfig(cfgPath, cfg); err != nil {
		t.Fatalf("SaveProjectsConfig failed: %v", err)
	}

	r, err := stats.NewProjectResolver(cfgPath)
	if err != nil {
		t.Fatalf("NewProjectResolver failed: %v", err)
	}
	got := r.Resolve([]string{"/tmp/agy_ping_1234", "/tmp/agy_ping_5678", "/home/u/datalab_setup_42", "/home/u/other"})
	if len(got) != 2 || got[0] != "datalab" || got[1] != "/home/u/other" {
		t.Errorf("expected [datalab /home/u/other], got %v", got)
	}

	sessions := []stats.Session{
		{ID: "1", Workspaces: []string{"/tmp/agy_ping_1234"}, TotalTokens: 100},
		{ID: "2", Workspaces: []string{"/tmp/agy_ping_5678"}, TotalTokens: 250},
		{ID: "3", Workspaces: []string{"/home/u/other"}, TotalTokens: 999},
	}
	matches, err := stats.MatchWorkspaces(sessions, []string{"agy_ping_.*"}, true)
	if err != nil {
		t.Fatalf("MatchWorkspaces failed: %v", err)
	}
	if len(matches) != 2 {
		t.Fatalf("expected 2 matched workspaces, got %+v", matches)
	}

	// Invalid regex should return a clear error.
	if _, err := stats.AddProjectPatterns(cfg, "bad", []string{"[unclosed"}, true); err == nil {
		t.Errorf("expected error for invalid regex")
	}

	removed, deleted, err := stats.RemoveProjectPatterns(cfg, "datalab", []string{"re:agy_ping_.*"})
	if err != nil || removed != 1 || deleted {
		t.Fatalf("unexpected remove result: removed=%d deleted=%v err=%v", removed, deleted, err)
	}
	removed, deleted, err = stats.RemoveProjectPatterns(cfg, "datalab", nil)
	if err != nil || removed != 1 || !deleted {
		t.Fatalf("unexpected full project remove: removed=%d deleted=%v err=%v", removed, deleted, err)
	}
}

func TestFilterMultiAppsAndModels(t *testing.T) {
	sessions := []stats.Session{
		{ID: "1", App: "antigravity", Models: []string{"gemini-4-hydrogen-high"}, TotalTokens: 100},
		{ID: "2", App: "antigravity-cli", Models: []string{"gemini-4-neon-medium"}, TotalTokens: 200},
		{ID: "3", App: "antigravity-sdk", Models: nil, TotalTokens: 300},
		{ID: "4", App: "antigravity", Models: []string{"gemini-3"}, TotalTokens: 400},
	}

	gotApps := stats.FilterSessions(sessions, stats.Filter{Apps: []string{"antigravity-cli", "antigravity-sdk"}})
	if len(gotApps) != 2 || gotApps[0].ID != "2" || gotApps[1].ID != "3" {
		t.Fatalf("expected sessions 2 and 3 for multi-app filter, got %+v", gotApps)
	}

	gotModels := stats.FilterSessions(sessions, stats.Filter{Models: []string{"gemini-4-neon-medium", "unknown"}})
	if len(gotModels) != 2 || gotModels[0].ID != "2" || gotModels[1].ID != "3" {
		t.Fatalf("expected sessions 2 and 3 for multi-model filter, got %+v", gotModels)
	}
}

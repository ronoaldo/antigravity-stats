package stats

import (
	"bufio"
	"bytes"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
)

// DefaultConfig returns the standard ~/.gemini data directories for the current user.
func DefaultConfig() Config {
	home, err := os.UserHomeDir()
	if err != nil {
		home = os.Getenv("HOME")
	}
	return Config{
		AntigravityDir: filepath.Join(home, ".gemini", "antigravity"),
		CLIDir:         filepath.Join(home, ".gemini", "antigravity-cli"),
		SDKDir:         filepath.Join(home, ".gemini", "antigravity-sdk"),
	}
}

type summaryRow struct {
	ConversationID       string `json:"conversation_id"`
	Title                string `json:"title"`
	StepCount            int    `json:"step_count"`
	LastModifiedTime     string `json:"last_modified_time"`
	WorkspaceURIs        string `json:"workspace_uris"`
	Source               string `json:"source"`
	ProjectID            string `json:"project_id"`
	AgentName            string `json:"agent_name"`
	ParentConversationID string `json:"parent_conversation_id"`
	NestingDepth         int    `json:"nesting_depth"`
	AppDataDir           string `json:"app_data_dir"`
}

type transcriptEvent struct {
	StepIndex       int               `json:"step_index"`
	Source          string            `json:"source"`
	Type            string            `json:"type"`
	Status          string            `json:"status"`
	CreatedAt       string            `json:"created_at"`
	Content         string            `json:"content"`
	Model           string            `json:"model"`
	InputTokens     int64             `json:"input_tokens"`
	CacheReadTokens int64             `json:"cache_read_tokens"`
	OutputTokens    int64             `json:"output_tokens"`
	ToolCalls       []json.RawMessage `json:"tool_calls"`
}

type parsedEvent struct {
	StepIndex int
	Order     int
	Type      string
	Source    string
	Content   string
	CreatedAt time.Time
	HasTime   bool
	Model     string
	InputTok  int64
	CacheTok  int64
	OutputTok int64
	ToolNames []string
}

var subagentIDPattern = regexp.MustCompile(`"conversationId"\s*:\s*"([A-Za-z0-9-]+)"`)
var modelSelectionPattern = regexp.MustCompile("Model Selection`? from .*? to ([^.<\\n]+)")

type toolCallHeader struct {
	Name string `json:"name"`
}

// Dataset holds all loaded sessions and non-fatal discovery warnings.
type Dataset struct {
	Sessions []Session
	Warnings []string
	Pricing  PricingTable
	// ProjectPaths maps a project key to its friendliest display path.
	ProjectPaths map[string]string
}

type tokenUsage struct {
	At        time.Time
	Model     string
	InputTok  int64
	CacheTok  int64
	OutputTok int64
}

// Load reads session metadata and transcripts from Antigravity and Antigravity CLI directories.
func Load(cfg Config) (Dataset, error) {
	sessions := make(map[string]*Session)
	discoveredChildren := make(map[string][]string)
	usagesByID := make(map[string][]tokenUsage)
	var warnings []string
	pricing, err := LoadPricingTable(cfg.PricingPath)
	if err != nil {
		warnings = append(warnings, fmt.Sprintf("falha ao ler tabela de preços %s (usando padrão): %v", cfg.PricingPath, err))
	}
	_, lookErr := exec.LookPath("sqlite3")
	hasSqlite3 := lookErr == nil

	roots := []struct {
		app string
		dir string
	}{
		{app: "antigravity", dir: cfg.AntigravityDir},
		{app: "antigravity-cli", dir: cfg.CLIDir},
	}
	for _, dir := range filepath.SplitList(cfg.SDKDir) {
		if dir = strings.TrimSpace(dir); dir != "" {
			roots = append(roots, struct {
				app string
				dir string
			}{app: "antigravity-sdk", dir: dir})
		}
	}

	seenInSummaryDB := make(map[string]bool)

	// 1. Load metadata from conversation_summaries.db where available.
	for _, r := range roots {
		if r.dir == "" {
			continue
		}
		dbPath := filepath.Join(r.dir, "conversation_summaries.db")
		if _, err := os.Stat(dbPath); err != nil {
			continue
		}
		rows, err := loadSummaryDB(dbPath)
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("falha ao ler %s: %v", dbPath, err))
			continue
		}
		for _, row := range rows {
			if row.ConversationID == "" {
				continue
			}
			seenInSummaryDB[row.ConversationID] = true
			app := normalizeApp(row.AppDataDir, r.app)
			s, exists := sessions[row.ConversationID]
			if !exists {
				s = getOrCreateSession(sessions, row.ConversationID, app)
			} else if explicitApp := explicitAppName(row.AppDataDir); explicitApp != "" && !s.HasTranscript {
				// Prefer explicit app_data_dir over inferred DB directory when merging duplicates.
				s.App = explicitApp
			}
			if row.Title != "" && s.Title == "" {
				s.Title = row.Title
			}
			if row.StepCount > s.StepCount {
				s.StepCount = row.StepCount
			}
			if row.ProjectID != "" && s.ProjectID == "" {
				s.ProjectID = row.ProjectID
			}
			if row.AgentName != "" && s.AgentName == "" {
				s.AgentName = row.AgentName
			}
			if row.ParentConversationID != "" && s.ParentConversationID == "" {
				s.ParentConversationID = row.ParentConversationID
				s.IsSubagent = true
			}
			if row.NestingDepth > s.NestingDepth {
				s.NestingDepth = row.NestingDepth
				if row.NestingDepth > 0 {
					s.IsSubagent = true
				}
			}
			if uris := parseWorkspaceURIs(row.WorkspaceURIs); len(uris) > 0 && len(s.Workspaces) == 0 {
				s.Workspaces = uris
			}
			if t, ok := parseTimestamp(row.LastModifiedTime); ok {
				if s.LastModifiedAt == nil || t.After(*s.LastModifiedAt) {
					s.LastModifiedAt = &t
				}
			}
		}
	}

	// 2. Scan brain/* transcripts and apply annotations/*.pbtxt fallback titles.
	for _, r := range roots {
		if r.dir == "" {
			continue
		}
		brainDir := filepath.Join(r.dir, "brain")
		entries, err := os.ReadDir(brainDir)
		if err != nil {
			if !errors.Is(err, os.ErrNotExist) {
				warnings = append(warnings, fmt.Sprintf("erro ao listar %s: %v", brainDir, err))
			}
		} else {
			for _, entry := range entries {
				if !entry.IsDir() {
					continue
				}
				id := entry.Name()
				if id == "." || id == ".." {
					continue
				}
				tPath := findTranscriptPath(filepath.Join(brainDir, id))
				app := r.app
				// The Google Antigravity SDK defaults app_data_dir to ~/.gemini/antigravity,
				// writing transcripts under 32-char hex IDs without entries in conversation_summaries.db.
				if app == "antigravity" && !seenInSummaryDB[id] && isHex32ID(id) {
					app = "antigravity-sdk"
				}
				s := getOrCreateSession(sessions, id, app)
				if tPath == "" {
					continue
				}
				// Authoritatively assign App to the root that holds the actual transcript.
				if !s.HasTranscript {
					s.App = app
					s.TranscriptPath = tPath
					children, usages, err := parseTranscriptInto(tPath, s)
					if err != nil {
						warnings = append(warnings, fmt.Sprintf("erro ao ler %s: %v", tPath, err))
					} else {
						if len(children) > 0 {
							discoveredChildren[id] = append(discoveredChildren[id], children...)
						}
						if len(usages) > 0 {
							usagesByID[id] = usages
						}
					}
					if s.HasTranscript && len(s.Models) == 0 {
						if m := extractModelFromConversationStore(r.dir, id, hasSqlite3); m != "" {
							s.Models = []string{m}
							s.PrimaryModel = m
						}
					}
					if len(usagesByID[id]) > 0 {
						applySessionCosts(s, usagesByID[id], pricing)
					}
				}
			}
		}

		loadAnnotations(r.dir, sessions)
	}

	linkHierarchy(sessions, discoveredChildren)

	resolver, err := NewProjectResolver(cfg.ProjectsPath)
	if err != nil {
		warnings = append(warnings, fmt.Sprintf("falha ao ler projetos %s (ignorando aliases): %v", cfg.ProjectsPath, err))
	}
	out := make([]Session, 0, len(sessions))
	for _, s := range sessions {
		if s.IsSubagent && s.ParentConversationID != "" {
			if _, hasParent := sessions[s.ParentConversationID]; hasParent {
				continue
			}
		}
		s.Projects = resolver.Resolve(s.Workspaces)
	}
	inheritSubagentProjects(sessions)
	for _, s := range sessions {
		if s.Title == "" {
			s.Title = s.ID
		}
		out = append(out, *s)
	}

	sort.Slice(out, func(i, j int) bool {
		ti := sessionSortTime(out[i])
		tj := sessionSortTime(out[j])
		if !ti.Equal(tj) {
			return ti.After(tj)
		}
		return out[i].ID < out[j].ID
	})

	return Dataset{Sessions: out, Warnings: warnings, Pricing: pricing, ProjectPaths: resolver.DisplayPaths()}, nil
}

func getOrCreateSession(m map[string]*Session, id, app string) *Session {
	if s, ok := m[id]; ok {
		return s
	}
	s := &Session{
		ID:            id,
		App:           app,
		ToolBreakdown: make(map[string]int),
	}
	m[id] = s
	return s
}

func explicitAppName(appDataDir string) string {
	switch strings.TrimSpace(appDataDir) {
	case "antigravity", "antigravity-cli", "antigravity-sdk":
		return strings.TrimSpace(appDataDir)
	default:
		return ""
	}
}

// isHex32ID reports whether id is a 32-character hexadecimal string without hyphens,
// matching the conversation ID format emitted by the Google Antigravity SDK harness.
func isHex32ID(id string) bool {
	if len(id) != 32 {
		return false
	}
	for i := 0; i < len(id); i++ {
		c := id[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return false
		}
	}
	return true
}

func normalizeApp(appDataDir, fallback string) string {
	if explicit := explicitAppName(appDataDir); explicit != "" {
		return explicit
	}
	return fallback
}

func loadSummaryDB(dbPath string) ([]summaryRow, error) {
	if _, err := exec.LookPath("sqlite3"); err != nil {
		return nil, fmt.Errorf("binário sqlite3 não encontrado no PATH")
	}
	const query = `SELECT conversation_id, title, step_count, last_modified_time, workspace_uris, source, project_id, agent_name, parent_conversation_id, nesting_depth, app_data_dir FROM conversation_summaries;`
	cmd := exec.Command("sqlite3", "-readonly", "-json", dbPath, query)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("%v (%s)", err, strings.TrimSpace(stderr.String()))
	}
	raw := bytes.TrimSpace(stdout.Bytes())
	if len(raw) == 0 {
		return nil, nil
	}
	var rows []summaryRow
	if err := json.Unmarshal(raw, &rows); err != nil {
		return nil, err
	}
	return rows, nil
}

func extractModelFromConversationStore(rootDir, id string, hasSqlite3 bool) string {
	if hasSqlite3 {
		dbPath := filepath.Join(rootDir, "conversations", id+".db")
		if _, err := os.Stat(dbPath); err == nil {
			cmd := exec.Command("sqlite3", "-readonly", "-json", dbPath, "SELECT hex(data) AS h FROM gen_metadata LIMIT 5;")
			var stdout bytes.Buffer
			cmd.Stdout = &stdout
			if err := cmd.Run(); err == nil {
				var rows []struct {
					H string `json:"h"`
				}
				if json.Unmarshal(bytes.TrimSpace(stdout.Bytes()), &rows) == nil {
					for _, row := range rows {
						blob, err := hex.DecodeString(row.H)
						if err != nil {
							continue
						}
						if m := extractModelFromProtoBlob(blob); m != "" {
							return m
						}
					}
				}
			}
		}
	}

	pbPath := filepath.Join(rootDir, "conversations", id+".pb")
	if data, err := os.ReadFile(pbPath); err == nil {
		if m := extractModelFromProtoBlob(data); m != "" {
			return m
		}
	}
	return ""
}

// extractModelFromProtoBlob scans protobuf wire field 19 (tag 0x9a 0x01) for model IDs
// recorded in conversation gen_metadata blobs.
func extractModelFromProtoBlob(blob []byte) string {
	tag := []byte{0x9a, 0x01}
	idx := 0
	for {
		pos := bytes.Index(blob[idx:], tag)
		if pos < 0 {
			return ""
		}
		pos += idx
		if pos+3 >= len(blob) {
			return ""
		}
		slen := int(blob[pos+2])
		if slen >= 3 && slen <= 64 && pos+3+slen <= len(blob) {
			cand := blob[pos+3 : pos+3+slen]
			if isPrintableASCII(cand) {
				s := string(cand)
				if looksLikeModelID(s) {
					return s
				}
			}
		}
		idx = pos + 2
	}
}

func isPrintableASCII(b []byte) bool {
	for _, c := range b {
		if c < 33 || c > 126 {
			return false
		}
	}
	return true
}

func looksLikeModelID(s string) bool {
	low := strings.ToLower(s)
	return strings.Contains(low, "gemini") ||
		strings.Contains(low, "claude") ||
		strings.Contains(low, "gpt") ||
		strings.HasPrefix(low, "o1-") ||
		strings.HasPrefix(low, "o3-") ||
		strings.HasPrefix(low, "o4-")
}

func loadAnnotations(rootDir string, sessions map[string]*Session) {
	annDir := filepath.Join(rootDir, "annotations")
	entries, err := os.ReadDir(annDir)
	if err != nil {
		return
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".pbtxt") {
			continue
		}
		id := strings.TrimSuffix(e.Name(), ".pbtxt")
		s, ok := sessions[id]
		if !ok {
			continue
		}
		if s.Title != "" {
			continue
		}
		data, err := os.ReadFile(filepath.Join(annDir, e.Name()))
		if err != nil {
			continue
		}
		if title := extractPbtxtTitle(string(data)); title != "" {
			s.Title = title
		}
	}
}

func extractPbtxtTitle(content string) string {
	for _, line := range strings.Split(content, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "title:") {
			continue
		}
		val := strings.TrimSpace(strings.TrimPrefix(line, "title:"))
		if unq, err := strconv.Unquote(val); err == nil {
			return unq
		}
		return strings.Trim(val, `"`)
	}
	return ""
}

func findTranscriptPath(sessionBrainDir string) string {
	candidates := []string{
		filepath.Join(sessionBrainDir, ".system_generated", "logs", "transcript.jsonl"),
		filepath.Join(sessionBrainDir, ".system_generated", "logs", "transcript_full.jsonl"),
	}
	for _, p := range candidates {
		info, err := os.Stat(p)
		if err == nil && !info.IsDir() && info.Size() > 0 {
			return p
		}
	}
	return ""
}

func readTranscriptEvents(path string, keepContent bool) ([]parsedEvent, int, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, 0, err
	}
	defer f.Close()

	var events []parsedEvent
	parseErrors := 0
	reader := bufio.NewReaderSize(f, 64*1024)
	order := 0

	for {
		line, err := reader.ReadBytes('\n')
		trimmed := bytes.TrimSpace(line)
		if len(trimmed) > 0 {
			var raw transcriptEvent
			if jsonErr := json.Unmarshal(trimmed, &raw); jsonErr != nil {
				parseErrors++
			} else {
				ev := parsedEvent{
					StepIndex: raw.StepIndex,
					Order:     order,
					Type:      raw.Type,
					Source:    raw.Source,
					Model:     strings.TrimSpace(raw.Model),
					InputTok:  raw.InputTokens,
					CacheTok:  raw.CacheReadTokens,
					OutputTok: raw.OutputTokens,
				}
				if keepContent || strings.Contains(raw.Content, "conversationId") || strings.Contains(raw.Content, "Model Selection") {
					ev.Content = raw.Content
				}
				if t, ok := parseTimestamp(raw.CreatedAt); ok {
					ev.CreatedAt = t
					ev.HasTime = true
				}
				for _, tcRaw := range raw.ToolCalls {
					var tc toolCallHeader
					if json.Unmarshal(tcRaw, &tc) == nil && tc.Name != "" {
						ev.ToolNames = append(ev.ToolNames, tc.Name)
					} else {
						ev.ToolNames = append(ev.ToolNames, "unknown")
					}
				}
				events = append(events, ev)
				order++
			}
		}
		if err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			return nil, parseErrors, err
		}
	}

	// Sort chronologically by step_index, then timestamp, then original order.
	sort.Slice(events, func(i, j int) bool {
		if events[i].StepIndex != events[j].StepIndex {
			return events[i].StepIndex < events[j].StepIndex
		}
		if events[i].HasTime && events[j].HasTime && !events[i].CreatedAt.Equal(events[j].CreatedAt) {
			return events[i].CreatedAt.Before(events[j].CreatedAt)
		}
		return events[i].Order < events[j].Order
	})

	// Infer active model from USER_SETTINGS_CHANGE / Model Selection notes when
	// older transcripts omit the explicit model field on PLANNER_RESPONSE.
	inferredModel := ""
	for i := range events {
		if events[i].Content != "" {
			if m := extractModelSelection(events[i].Content); m != "" {
				inferredModel = m
			}
		}
		if events[i].Type == "PLANNER_RESPONSE" {
			if events[i].Model != "" {
				inferredModel = events[i].Model
			} else if inferredModel != "" {
				events[i].Model = inferredModel
			}
		}
	}

	return events, parseErrors, nil
}

func extractModelSelection(content string) string {
	matches := modelSelectionPattern.FindAllStringSubmatch(content, -1)
	if len(matches) == 0 {
		return ""
	}
	raw := strings.TrimSpace(matches[len(matches)-1][1])
	if raw == "" || strings.EqualFold(raw, "none") {
		return ""
	}
	return normalizeModelName(raw)
}

func normalizeModelName(raw string) string {
	var b strings.Builder
	prevDash := false
	for _, r := range strings.ToLower(strings.TrimSpace(raw)) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			prevDash = false
		} else if !prevDash && b.Len() > 0 {
			b.WriteByte('-')
			prevDash = true
		}
	}
	return strings.TrimRight(b.String(), "-")
}

func parseTranscriptInto(path string, s *Session) ([]string, []tokenUsage, error) {
	events, parseErrors, err := readTranscriptEvents(path, false)
	s.ParseErrors += parseErrors
	if err != nil {
		return nil, nil, err
	}
	if len(events) == 0 {
		return nil, nil, nil
	}

	s.HasTranscript = true
	if len(events) > s.StepCount {
		s.StepCount = len(events)
	}

	modelCounts := make(map[string]int)
	var modelOrder []string
	var firstTime, lastTime time.Time
	hasAnyTime := false
	childSet := make(map[string]struct{})
	var discoveredChildren []string
	var usages []tokenUsage
	activeModel := ""

	// Active turn tracking: each USER_INPUT starts a turn; active work ends at
	// the last event before the next USER_INPUT (or end of transcript).
	inTurn := false
	var turnStart, turnLast time.Time
	var activeTotal time.Duration

	for _, ev := range events {
		if ev.Content != "" && (ev.Type == "INVOKE_SUBAGENT" || strings.Contains(ev.Content, "Created the following subagent")) {
			for _, m := range subagentIDPattern.FindAllStringSubmatch(ev.Content, -1) {
				cid := m[1]
				if cid != "" && cid != s.ID {
					if _, seen := childSet[cid]; !seen {
						childSet[cid] = struct{}{}
						discoveredChildren = append(discoveredChildren, cid)
					}
				}
			}
		}
		if ev.HasTime {
			if !hasAnyTime || ev.CreatedAt.Before(firstTime) {
				firstTime = ev.CreatedAt
			}
			if !hasAnyTime || ev.CreatedAt.After(lastTime) {
				lastTime = ev.CreatedAt
			}
			hasAnyTime = true
		}

		switch ev.Type {
		case "USER_INPUT":
			s.UserTurns++
			if inTurn && turnLast.After(turnStart) {
				activeTotal += turnLast.Sub(turnStart)
			}
			if ev.HasTime {
				inTurn = true
				turnStart = ev.CreatedAt
				turnLast = ev.CreatedAt
			} else {
				inTurn = false
			}
		case "PLANNER_RESPONSE":
			s.ModelTurns++
			if ev.Model != "" {
				activeModel = ev.Model
				if modelCounts[ev.Model] == 0 {
					modelOrder = append(modelOrder, ev.Model)
				}
				modelCounts[ev.Model]++
			}
			for _, name := range ev.ToolNames {
				s.ToolCalls++
				s.ToolBreakdown[name]++
			}
			if inTurn && ev.HasTime && ev.CreatedAt.After(turnLast) {
				turnLast = ev.CreatedAt
			} else if !inTurn && ev.HasTime {
				// Subagents or system-started sessions without an explicit USER_INPUT.
				inTurn = true
				turnStart = ev.CreatedAt
				turnLast = ev.CreatedAt
			}
		default:
			if inTurn && ev.HasTime && ev.CreatedAt.After(turnLast) {
				turnLast = ev.CreatedAt
			}
		}

		if ev.InputTok > 0 || ev.CacheTok > 0 || ev.OutputTok > 0 {
			s.HasTokenTelemetry = true
			s.InputTokens += ev.InputTok
			s.CacheReadTokens += ev.CacheTok
			s.OutputTokens += ev.OutputTok
			model := ev.Model
			if model == "" {
				model = activeModel
			}
			usages = append(usages, tokenUsage{
				At:        ev.CreatedAt,
				Model:     model,
				InputTok:  ev.InputTok,
				CacheTok:  ev.CacheTok,
				OutputTok: ev.OutputTok,
			})
		}
	}

	if inTurn && turnLast.After(turnStart) {
		activeTotal += turnLast.Sub(turnStart)
	}

	s.TotalTokens = s.InputTokens + s.CacheReadTokens + s.OutputTokens
	s.Models = modelOrder
	s.PrimaryModel = pickPrimaryModel(modelOrder, modelCounts)

	if hasAnyTime {
		ft := firstTime
		lt := lastTime
		s.StartedAt = &ft
		s.EndedAt = &lt
		if s.LastModifiedAt == nil || lt.After(*s.LastModifiedAt) {
			s.LastModifiedAt = &lt
		}
		s.ActiveWallSeconds = activeTotal.Seconds()
	}

	return discoveredChildren, usages, nil
}

func applySessionCosts(s *Session, usages []tokenUsage, pricing PricingTable) {
	for _, u := range usages {
		m := u.Model
		if m == "" {
			m = s.PrimaryModel
		}
		cb, ok := pricing.CalculateAt(m, u.At, u.InputTok, u.CacheTok, u.OutputTok)
		if !ok {
			continue
		}
		at := u.At
		if at.IsZero() {
			at = sessionReferenceTime(*s)
		}
		s.Usage = append(s.Usage, UsageEvent{
			At: at, InputTokens: u.InputTok, CacheReadTokens: u.CacheTok, OutputTokens: u.OutputTok,
			InputCostUSD: cb.InputUSD, CacheReadCostUSD: cb.CacheReadUSD, OutputCostUSD: cb.OutputUSD, CacheSavedUSD: cb.CacheSavedUSD,
		})
		s.InputCostUSD += cb.InputUSD
		s.CacheReadCostUSD += cb.CacheReadUSD
		s.OutputCostUSD += cb.OutputUSD
		s.EstimatedCostUSD += cb.TotalUSD
		s.CacheSavedUSD += cb.CacheSavedUSD
	}
}

func linkHierarchy(sessions map[string]*Session, discoveredChildren map[string][]string) {
	// Apply subagent links discovered from transcript logs when DB lacked them.
	for parentID, childIDs := range discoveredChildren {
		parent, ok := sessions[parentID]
		if !ok {
			continue
		}
		for _, cid := range childIDs {
			child, ok := sessions[cid]
			if !ok {
				continue
			}
			if child.ParentConversationID == "" {
				child.ParentConversationID = parent.ID
			}
			child.IsSubagent = true
		}
	}

	// Build parent -> child adjacency list.
	childrenByParentID := make(map[string][]*Session)
	for _, s := range sessions {
		if s.ParentConversationID == "" {
			continue
		}
		s.IsSubagent = true
		parent, ok := sessions[s.ParentConversationID]
		if !ok {
			continue
		}
		if parent.Title != "" {
			s.ParentTitle = parent.Title
		} else {
			s.ParentTitle = parent.ID
		}
		if s.NestingDepth == 0 {
			s.NestingDepth = 1
		}
		childrenByParentID[parent.ID] = append(childrenByParentID[parent.ID], s)
	}

	for parentID, children := range childrenByParentID {
		parent := sessions[parentID]
		sort.Slice(children, func(i, j int) bool {
			ti := sessionSortTime(*children[i])
			tj := sessionSortTime(*children[j])
			if !ti.Equal(tj) {
				return ti.Before(tj)
			}
			return children[i].ID < children[j].ID
		})
		for _, c := range children {
			if !slices.Contains(parent.ChildIDs, c.ID) {
				parent.ChildIDs = append(parent.ChildIDs, c.ID)
			}
		}
		parent.ChildCount = len(parent.ChildIDs)
	}

	// Compute recursive subtree totals with cycle guard.
	var accumulate func(cur *Session, visited map[string]bool) SubtreeTotals
	accumulate = func(cur *Session, visited map[string]bool) SubtreeTotals {
		visited[cur.ID] = true
		tot := SubtreeTotals{
			UserTurns:         cur.UserTurns,
			ModelTurns:        cur.ModelTurns,
			ToolCalls:         cur.ToolCalls,
			InputTokens:       cur.InputTokens,
			CacheReadTokens:   cur.CacheReadTokens,
			OutputTokens:      cur.OutputTokens,
			TotalTokens:       cur.TotalTokens,
			EstimatedCostUSD:  cur.EstimatedCostUSD,
			ActiveWallSeconds: cur.ActiveWallSeconds,
		}
		for _, child := range childrenByParentID[cur.ID] {
			if visited[child.ID] {
				continue
			}
			sub := accumulate(child, visited)
			tot.DescendantCount += 1 + sub.DescendantCount
			tot.UserTurns += sub.UserTurns
			tot.ModelTurns += sub.ModelTurns
			tot.ToolCalls += sub.ToolCalls
			tot.InputTokens += sub.InputTokens
			tot.CacheReadTokens += sub.CacheReadTokens
			tot.OutputTokens += sub.OutputTokens
			tot.TotalTokens += sub.TotalTokens
			tot.EstimatedCostUSD += sub.EstimatedCostUSD
			tot.ActiveWallSeconds += sub.ActiveWallSeconds
		}
		return tot
	}

	for _, s := range sessions {
		if s.ChildCount == 0 {
			continue
		}
		tot := accumulate(s, make(map[string]bool))
		s.DescendantCount = tot.DescendantCount
		s.Subtree = &tot
	}
}

// inheritSubagentProjects assigns each subagent session the resolved Projects of
// its root ancestor so isolated subagent worktrees do not create separate project facets.
func inheritSubagentProjects(sessions map[string]*Session) {
	var resolveRootProjects func(s *Session, visited map[string]bool) []string
	resolveRootProjects = func(s *Session, visited map[string]bool) []string {
		if !s.IsSubagent || s.ParentConversationID == "" {
			return s.Projects
		}
		if visited[s.ID] {
			return s.Projects
		}
		visited[s.ID] = true
		parent, ok := sessions[s.ParentConversationID]
		if !ok {
			return s.Projects
		}
		return resolveRootProjects(parent, visited)
	}

	for _, s := range sessions {
		if s.IsSubagent && s.ParentConversationID != "" {
			if _, ok := sessions[s.ParentConversationID]; ok {
				s.Projects = slices.Clone(resolveRootProjects(s, make(map[string]bool)))
			}
		}
	}
}

// LoadSessionDetail resolves parent, children, and turn-by-turn breakdown for a single session.
func LoadSessionDetail(ds Dataset, app, id string) (SessionDetail, bool, error) {
	var target *Session
	byID := make(map[string][]Session)
	for i := range ds.Sessions {
		s := ds.Sessions[i]
		byID[s.ID] = append(byID[s.ID], s)
		if s.ID == id && (app == "" || s.App == app) && target == nil {
			copyS := s
			target = &copyS
		}
	}
	if target == nil {
		return SessionDetail{}, false, nil
	}

	detail := SessionDetail{Session: *target}

	if target.ParentConversationID != "" {
		if p := findSessionInMap(byID, target.App, target.ParentConversationID); p != nil {
			detail.Parent = p
		}
	}

	for _, cid := range target.ChildIDs {
		if c := findSessionInMap(byID, target.App, cid); c != nil {
			detail.Children = append(detail.Children, *c)
		}
	}

	if target.TranscriptPath != "" {
		events, _, err := readTranscriptEvents(target.TranscriptPath, true)
		if err != nil {
			return detail, true, err
		}
		pricing := ds.Pricing
		if len(pricing.Rates) == 0 {
			pricing = DefaultPricingTable()
		}
		detail.Turns = buildTurnDetails(events, target.PrimaryModel, pricing)
	}

	return detail, true, nil
}

func findSessionInMap(byID map[string][]Session, preferredApp, id string) *Session {
	candidates := byID[id]
	for _, c := range candidates {
		if c.App == preferredApp {
			copyC := c
			return &copyC
		}
	}
	if len(candidates) > 0 {
		copyC := candidates[0]
		return &copyC
	}
	return nil
}

func buildTurnDetails(events []parsedEvent, fallbackModel string, pricing PricingTable) []TurnDetail {
	var turns []TurnDetail
	var current *TurnDetail
	var turnStart, turnLast time.Time
	hasTurnTimes := false
	modelSet := make(map[string]struct{})
	activeModel := fallbackModel

	flush := func() {
		if current == nil {
			return
		}
		if hasTurnTimes {
			st := turnStart
			et := turnLast
			current.StartedAt = &st
			current.EndedAt = &et
			if et.After(st) {
				current.ActiveWallSeconds = et.Sub(st).Seconds()
			}
		}
		current.TotalTokens = current.InputTokens + current.CacheReadTokens + current.OutputTokens
		turns = append(turns, *current)
		current = nil
		hasTurnTimes = false
		modelSet = make(map[string]struct{})
	}

	ensureTurn := func(kind, prompt string, ev parsedEvent) {
		if current != nil {
			return
		}
		current = &TurnDetail{
			Index:         len(turns) + 1,
			Kind:          kind,
			PromptPreview: prompt,
			ToolBreakdown: make(map[string]int),
		}
		if ev.HasTime {
			turnStart = ev.CreatedAt
			turnLast = ev.CreatedAt
			hasTurnTimes = true
		}
	}

	for _, ev := range events {
		switch ev.Type {
		case "USER_INPUT":
			flush()
			ensureTurn("user", cleanPromptPreview(ev.Content), ev)
		case "PLANNER_RESPONSE":
			ensureTurn("agent", "", ev)
			current.ModelTurns++
			if ev.Model != "" {
				activeModel = ev.Model
				if _, ok := modelSet[ev.Model]; !ok {
					modelSet[ev.Model] = struct{}{}
					current.Models = append(current.Models, ev.Model)
				}
			}
			for _, name := range ev.ToolNames {
				current.ToolCalls++
				current.ToolBreakdown[name]++
			}
			if ev.HasTime {
				if !hasTurnTimes {
					turnStart = ev.CreatedAt
					turnLast = ev.CreatedAt
					hasTurnTimes = true
				} else if ev.CreatedAt.After(turnLast) {
					turnLast = ev.CreatedAt
				}
			}
		default:
			if current != nil && ev.HasTime && (!hasTurnTimes || ev.CreatedAt.After(turnLast)) {
				if !hasTurnTimes {
					turnStart = ev.CreatedAt
					hasTurnTimes = true
				}
				turnLast = ev.CreatedAt
			}
		}

		if current != nil && (ev.InputTok > 0 || ev.CacheTok > 0 || ev.OutputTok > 0) {
			current.InputTokens += ev.InputTok
			current.CacheReadTokens += ev.CacheTok
			current.OutputTokens += ev.OutputTok
			model := ev.Model
			if model == "" {
				model = activeModel
			}
			if cb, ok := pricing.CalculateAt(model, ev.CreatedAt, ev.InputTok, ev.CacheTok, ev.OutputTok); ok {
				current.EstimatedCostUSD += cb.TotalUSD
			}
		}
	}
	flush()
	return turns
}

func cleanPromptPreview(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	if start := strings.Index(s, "<USER_REQUEST>"); start >= 0 {
		s = s[start+len("<USER_REQUEST>"):]
		if end := strings.Index(s, "</USER_REQUEST>"); end >= 0 {
			s = s[:end]
		}
	}
	s = strings.Join(strings.Fields(s), " ")
	runes := []rune(s)
	if len(runes) > 220 {
		return string(runes[:220]) + "…"
	}
	return s
}

func pickPrimaryModel(order []string, counts map[string]int) string {
	best := ""
	bestCount := -1
	for _, m := range order {
		if counts[m] > bestCount {
			best = m
			bestCount = counts[m]
		}
	}
	return best
}

func parseWorkspaceURIs(raw string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "[]" {
		return nil
	}
	var uris []string
	if err := json.Unmarshal([]byte(raw), &uris); err != nil {
		return nil
	}
	out := make([]string, 0, len(uris))
	for _, u := range uris {
		u = strings.TrimPrefix(u, "file://")
		if u != "" {
			out = append(out, u)
		}
	}
	return out
}

func parseTimestamp(s string) (time.Time, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}, false
	}
	layouts := []string{
		time.RFC3339Nano,
		time.RFC3339,
		"2006-01-02 15:04:05.999999999-07:00",
		"2006-01-02 15:04:05.999999999Z07:00",
		"2006-01-02 15:04:05-07:00",
		"2006-01-02 15:04:05.999999999",
		"2006-01-02 15:04:05",
	}
	for _, layout := range layouts {
		if t, err := time.Parse(layout, s); err == nil {
			return t.UTC(), true
		}
	}
	return time.Time{}, false
}

func sessionSortTime(s Session) time.Time {
	if s.StartedAt != nil {
		return *s.StartedAt
	}
	if s.EndedAt != nil {
		return *s.EndedAt
	}
	if s.LastModifiedAt != nil {
		return *s.LastModifiedAt
	}
	return time.Time{}
}

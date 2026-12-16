package stats

import (
	"sort"
	"strings"
	"time"
)

// BuildResponse filters the dataset, aggregates summary metrics, and produces facets.
func BuildResponse(ds Dataset, f Filter) Response {
	facets := collectFacets(ds.Sessions)
	// Project facets reflect every filter except the project selection itself,
	// so the list stays stable while the user toggles projects.
	noProject := f
	noProject.Projects = nil
	facets.Projects = collectProjectFacets(FilterSessions(ds.Sessions, noProject), ds.ProjectPaths)
	filtered := FilterSessions(ds.Sessions, f)
	summary := Summarize(filtered)
	emptyCount := 0
	for _, s := range ds.Sessions {
		if isEmptySession(s) {
			emptyCount++
		}
	}
	return Response{
		GeneratedAt:    time.Now().UTC(),
		TotalAvailable: len(ds.Sessions),
		EmptySessions:  emptyCount,
		Filter:         f,
		Summary:        summary,
		Facets:         facets,
		Sessions:       filtered,
		Warnings:       ds.Warnings,
	}
}

func isEmptySession(s Session) bool {
	return !s.HasTranscript && s.StepCount == 0
}

// FilterSessions returns sessions matching all active filter criteria.
func FilterSessions(sessions []Session, f Filter) []Session {
	appSet := buildFilterSet(f.App, f.Apps)
	modelSet := buildFilterSet(f.Model, f.Models)
	search := strings.ToLower(strings.TrimSpace(f.Search))
	projectSet := buildFilterSet("", f.Projects)
	subMode := f.SubagentMode
	if subMode == "" {
		subMode = SubagentAll
	}

	out := make([]Session, 0, len(sessions))
	for _, s := range sessions {
		clipped := false
		if len(s.Usage) > 0 && (f.From != nil || f.To != nil) {
			var ok bool
			if s, ok = clipToWindow(s, f.From, f.To); !ok {
				continue
			}
			clipped = true
		}
		switch f.TelemetryMode {
		case TelemetryTokens:
			if !s.HasTokenTelemetry {
				continue
			}
		case TelemetryPartial:
			if isEmptySession(s) {
				continue
			}
		}
		if f.OnlyWithData && !s.HasTranscript {
			continue
		}
		if len(appSet) > 0 {
			if _, ok := appSet[s.App]; !ok {
				continue
			}
		}
		if len(modelSet) > 0 && !matchesModels(s, modelSet) {
			continue
		}
		if len(projectSet) > 0 && !matchesProjects(s, projectSet) {
			continue
		}
		switch subMode {
		case SubagentExclude:
			if s.IsSubagent {
				continue
			}
		case SubagentOnly:
			if !s.IsSubagent {
				continue
			}
		}
		if !clipped && (f.From != nil || f.To != nil) {
			ref := sessionReferenceTime(s)
			if ref.IsZero() {
				continue
			}
			if f.From != nil && ref.Before(*f.From) {
				continue
			}
			if f.To != nil && ref.After(*f.To) {
				continue
			}
		}
		if search != "" && !matchesSearch(s, search) {
			continue
		}
		out = append(out, s)
	}
	return out
}

func matchesSearch(s Session, q string) bool {
	if strings.Contains(strings.ToLower(s.Title), q) ||
		strings.Contains(strings.ToLower(s.ID), q) ||
		strings.Contains(strings.ToLower(s.PrimaryModel), q) ||
		strings.Contains(strings.ToLower(s.AgentName), q) {
		return true
	}
	for _, w := range s.Workspaces {
		if strings.Contains(strings.ToLower(w), q) {
			return true
		}
	}
	return false
}

func sessionReferenceTime(s Session) time.Time {
	if s.StartedAt != nil {
		return *s.StartedAt
	}
	if s.LastModifiedAt != nil {
		return *s.LastModifiedAt
	}
	if s.EndedAt != nil {
		return *s.EndedAt
	}
	return time.Time{}
}

func collectFacets(sessions []Session) Facets {
	appSet := make(map[string]struct{})
	modelSet := make(map[string]struct{})
	hasUnknown := false

	for _, s := range sessions {
		if s.App != "" {
			appSet[s.App] = struct{}{}
		}
		if len(s.Models) == 0 {
			hasUnknown = true
		}
		for _, m := range s.Models {
			modelSet[m] = struct{}{}
		}
	}

	apps := make([]string, 0, len(appSet))
	for a := range appSet {
		apps = append(apps, a)
	}
	sort.Strings(apps)

	models := make([]string, 0, len(modelSet)+1)
	for m := range modelSet {
		models = append(models, m)
	}
	sort.Strings(models)
	if hasUnknown {
		models = append(models, "unknown")
	}

	return Facets{Apps: apps, Models: models}
}

// Summarize computes totals, averages, breakdowns, and daily buckets for a slice of sessions.
func Summarize(sessions []Session) Summary {
	var sum Summary
	sum.TotalSessions = len(sessions)

	type groupAcc struct {
		sessions       int
		withTranscript int
		withTokens     int
		userTurns      int
		modelTurns     int
		toolCalls       int
		inputTokens     int64
		cacheReadTokens int64
		outputTokens    int64
		totalTokens     int64
		totalCostUSD   float64
		activeWall     float64
	}

	appAcc := make(map[string]*groupAcc)
	modelAcc := make(map[string]*groupAcc)
	toolAcc := make(map[string]int)
	dayAcc := make(map[string]*DayBucket)

	addToGroup := func(m map[string]*groupAcc, key string, s Session) {
		g, ok := m[key]
		if !ok {
			g = &groupAcc{}
			m[key] = g
		}
		g.sessions++
		if s.HasTranscript {
			g.withTranscript++
			g.userTurns += s.UserTurns
			g.modelTurns += s.ModelTurns
			g.toolCalls += s.ToolCalls
			g.activeWall += s.ActiveWallSeconds
		}
		if s.HasTokenTelemetry {
			g.withTokens++
			g.inputTokens += s.InputTokens
			g.cacheReadTokens += s.CacheReadTokens
			g.outputTokens += s.OutputTokens
			g.totalTokens += s.TotalTokens
			g.totalCostUSD += s.EstimatedCostUSD
		}
	}

	for _, s := range sessions {
		if s.IsSubagent {
			sum.SubagentSessions++
		} else {
			sum.MainSessions++
		}
		if s.HasTranscript {
			sum.SessionsWithTranscript++
			sum.TotalUserTurns += s.UserTurns
			sum.TotalModelTurns += s.ModelTurns
			sum.TotalToolCalls += s.ToolCalls
			sum.TotalActiveWallSeconds += s.ActiveWallSeconds
			for name, count := range s.ToolBreakdown {
				toolAcc[name] += count
			}
		}
		if s.HasTokenTelemetry {
			sum.SessionsWithTokens++
			sum.TotalInputTokens += s.InputTokens
			sum.TotalCacheReadTokens += s.CacheReadTokens
			sum.TotalOutputTokens += s.OutputTokens
			sum.TotalTokens += s.TotalTokens
			sum.TotalInputCostUSD += s.InputCostUSD
			sum.TotalCacheReadCostUSD += s.CacheReadCostUSD
			sum.TotalOutputCostUSD += s.OutputCostUSD
			sum.TotalCostUSD += s.EstimatedCostUSD
			sum.TotalCacheSavedUSD += s.CacheSavedUSD
		}

		addToGroup(appAcc, s.App, s)
		modelKey := s.PrimaryModel
		if modelKey == "" {
			modelKey = "unknown"
		}
		addToGroup(modelAcc, modelKey, s)

		if ref := sessionReferenceTime(s); !ref.IsZero() {
			day := ref.Local().Format("2006-01-02")
			b, ok := dayAcc[day]
			if !ok {
				b = &DayBucket{Date: day}
				dayAcc[day] = b
			}
			b.Sessions++
			b.UserTurns += s.UserTurns
			b.ModelTurns += s.ModelTurns
			b.ToolCalls += s.ToolCalls
			if len(s.Usage) == 0 {
				b.TotalTokens += s.TotalTokens
				b.EstimatedCostUSD += s.EstimatedCostUSD
			}
			b.ActiveWallSeconds += s.ActiveWallSeconds
		}
		// Tokens are attributed to the local day of each model call.
		for _, u := range s.Usage {
			day := u.At.Local().Format("2006-01-02")
			b, ok := dayAcc[day]
			if !ok {
				b = &DayBucket{Date: day}
				dayAcc[day] = b
			}
			b.TotalTokens += u.InputTokens + u.CacheReadTokens + u.OutputTokens
			b.EstimatedCostUSD += u.InputCostUSD + u.CacheReadCostUSD + u.OutputCostUSD
		}
	}

	// Compute averages over sessions that actually have transcript / token telemetry
	// so older sessions without logs do not dilute averages.
	if sum.SessionsWithTranscript > 0 {
		n := float64(sum.SessionsWithTranscript)
		sum.AvgUserTurns = float64(sum.TotalUserTurns) / n
		sum.AvgModelTurns = float64(sum.TotalModelTurns) / n
		sum.AvgToolCalls = float64(sum.TotalToolCalls) / n
		sum.AvgActiveWallSeconds = sum.TotalActiveWallSeconds / n
	}
	if sum.SessionsWithTokens > 0 {
		n := float64(sum.SessionsWithTokens)
		sum.AvgInputTokens = float64(sum.TotalInputTokens) / n
		sum.AvgCacheReadTokens = float64(sum.TotalCacheReadTokens) / n
		sum.AvgOutputTokens = float64(sum.TotalOutputTokens) / n
		sum.AvgTokens = float64(sum.TotalTokens) / n
		sum.AvgCostUSD = sum.TotalCostUSD / n
	}

	buildGroups := func(m map[string]*groupAcc) []GroupMetrics {
		out := make([]GroupMetrics, 0, len(m))
		for k, g := range m {
			gm := GroupMetrics{
				Key:                    k,
				Sessions:               g.sessions,
				SessionsWithTokens:     g.withTokens,
				InputTokens:            g.inputTokens,
				CacheReadTokens:        g.cacheReadTokens,
				OutputTokens:           g.outputTokens,
				TotalTokens:            g.totalTokens,
				TotalCostUSD:           g.totalCostUSD,
				TotalActiveWallSeconds: g.activeWall,
			}
			if g.withTranscript > 0 {
				n := float64(g.withTranscript)
				gm.AvgUserTurns = float64(g.userTurns) / n
				gm.AvgModelTurns = float64(g.modelTurns) / n
				gm.AvgToolCalls = float64(g.toolCalls) / n
				gm.AvgActiveWallSeconds = g.activeWall / n
			}
			if g.withTokens > 0 {
				gm.AvgTokens = float64(g.totalTokens) / float64(g.withTokens)
				gm.AvgCostUSD = g.totalCostUSD / float64(g.withTokens)
			}
			out = append(out, gm)
		}
		sort.Slice(out, func(i, j int) bool {
			if out[i].Sessions != out[j].Sessions {
				return out[i].Sessions > out[j].Sessions
			}
			return out[i].Key < out[j].Key
		})
		return out
	}

	sum.ByApp = buildGroups(appAcc)
	sum.ByModel = buildGroups(modelAcc)

	sum.TopTools = make([]ToolCount, 0, len(toolAcc))
	for name, count := range toolAcc {
		sum.TopTools = append(sum.TopTools, ToolCount{Name: name, Count: count})
	}
	sort.Slice(sum.TopTools, func(i, j int) bool {
		if sum.TopTools[i].Count != sum.TopTools[j].Count {
			return sum.TopTools[i].Count > sum.TopTools[j].Count
		}
		return sum.TopTools[i].Name < sum.TopTools[j].Name
	})
	if len(sum.TopTools) > 15 {
		sum.TopTools = sum.TopTools[:15]
	}

	sum.Timeline = make([]DayBucket, 0, len(dayAcc))
	for _, b := range dayAcc {
		sum.Timeline = append(sum.Timeline, *b)
	}
	sort.Slice(sum.Timeline, func(i, j int) bool {
		return sum.Timeline[i].Date < sum.Timeline[j].Date
	})

	return sum
}

// matchesProjects reports whether s belongs to any selected project key.
func matchesProjects(s Session, set map[string]struct{}) bool {
	if len(s.Projects) == 0 {
		_, ok := set[ProjectNone]
		return ok
	}
	for _, p := range s.Projects {
		if _, ok := set[p]; ok {
			return true
		}
	}
	return false
}

func buildFilterSet(single string, multi []string) map[string]struct{} {
	set := make(map[string]struct{})
	add := func(v string) {
		v = strings.TrimSpace(v)
		if v == "" || v == "all" {
			return
		}
		set[v] = struct{}{}
	}
	add(single)
	for _, v := range multi {
		add(v)
	}
	return set
}

func matchesModels(s Session, set map[string]struct{}) bool {
	if len(s.Models) == 0 {
		_, ok := set["unknown"]
		return ok
	}
	for _, m := range s.Models {
		if _, ok := set[m]; ok {
			return true
		}
	}
	return false
}

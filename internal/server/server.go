package server

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"strings"
	"sync"
	"time"

	"antigravity-stats/internal/stats"
)

// Server exposes the dashboard web UI, JSON API, and export endpoints.
type Server struct {
	cfg     stats.Config
	webFS   fs.FS
	mu      sync.RWMutex
	dataset stats.Dataset
}

// New creates a Server and performs an initial load of local sessions.
func New(cfg stats.Config, webFS fs.FS) (*Server, error) {
	ds, err := stats.Load(cfg)
	if err != nil {
		return nil, err
	}
	return &Server{
		cfg:     cfg,
		webFS:   webFS,
		dataset: ds,
	}, nil
}

// Handler returns the HTTP router for the dashboard.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/stats", s.handleStats)
	mux.HandleFunc("GET /api/session", s.handleSessionDetail)
	mux.HandleFunc("POST /api/refresh", s.handleRefresh)
	mux.HandleFunc("GET /api/export", s.handleExport)
	if s.webFS != nil {
		mux.Handle("GET /", http.FileServerFS(s.webFS))
	}
	return mux
}

func (s *Server) currentDataset() stats.Dataset {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.dataset
}

func (s *Server) refreshDataset() (stats.Dataset, error) {
	ds, err := stats.Load(s.cfg)
	if err != nil {
		return stats.Dataset{}, err
	}
	s.mu.Lock()
	s.dataset = ds
	s.mu.Unlock()
	return ds, nil
}

func (s *Server) handleStats(w http.ResponseWriter, r *http.Request) {
	ds := s.currentDataset()
	if r.URL.Query().Get("refresh") == "1" {
		var err error
		ds, err = s.refreshDataset()
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
	}
	filter, err := parseFilter(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	resp := stats.BuildResponse(ds, filter)
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(resp)
}

func (s *Server) handleSessionDetail(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.URL.Query().Get("id"))
	if id == "" {
		http.Error(w, "parâmetro id obrigatório", http.StatusBadRequest)
		return
	}
	app := strings.TrimSpace(r.URL.Query().Get("app"))
	detail, found, err := stats.LoadSessionDetail(s.currentDataset(), app, id)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if !found {
		http.Error(w, "sessão não encontrada", http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(detail)
}

func (s *Server) handleRefresh(w http.ResponseWriter, r *http.Request) {
	ds, err := s.refreshDataset()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"status":   "ok",
		"sessions": len(ds.Sessions),
		"warnings": ds.Warnings,
	})
}

func (s *Server) handleExport(w http.ResponseWriter, r *http.Request) {
	filter, err := parseFilter(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	resp := stats.BuildResponse(s.currentDataset(), filter)
	format := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("format")))
	if format == "" {
		format = "json"
	}

	stamp := time.Now().Format("2006-01-02")
	var (
		data        []byte
		contentType string
		ext         string
	)
	switch format {
	case "csv":
		data, err = stats.ExportCSV(resp)
		contentType = "text/csv; charset=utf-8"
		ext = "csv"
	case "json":
		data, err = stats.ExportJSON(resp)
		contentType = "application/json; charset=utf-8"
		ext = "json"
	case "html":
		data, err = stats.ExportHTML(resp)
		contentType = "text/html; charset=utf-8"
		ext = "html"
	default:
		http.Error(w, fmt.Sprintf("formato inválido: %q (use csv, json ou html)", format), http.StatusBadRequest)
		return
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="antigravity-stats-%s.%s"`, stamp, ext))
	_, _ = w.Write(data)
}

func parseFilter(r *http.Request) (stats.Filter, error) {
	q := r.URL.Query()
	f := stats.Filter{
		Apps:         q["app"],
		Models:       q["model"],
		Projects:     q["project"],
		Search:       q.Get("search"),
		OnlyWithData: q.Get("only_with_data") == "1" || q.Get("only_with_data") == "true",
	}
	if len(f.Apps) == 1 {
		f.App = f.Apps[0]
	}
	if len(f.Models) == 1 {
		f.Model = f.Models[0]
	}

	switch stats.SubagentMode(q.Get("subagent")) {
	case "", stats.SubagentAll:
		f.SubagentMode = stats.SubagentAll
	case stats.SubagentExclude:
		f.SubagentMode = stats.SubagentExclude
	case stats.SubagentOnly:
		f.SubagentMode = stats.SubagentOnly
	default:
		return stats.Filter{}, fmt.Errorf("valor inválido para subagent: %q", q.Get("subagent"))
	}

	switch stats.TelemetryMode(q.Get("telemetry")) {
	case "":
		if f.OnlyWithData {
			f.TelemetryMode = stats.TelemetryPartial
		} else {
			f.TelemetryMode = stats.TelemetryTokens
		}
	case stats.TelemetryTokens:
		f.TelemetryMode = stats.TelemetryTokens
	case stats.TelemetryPartial:
		f.TelemetryMode = stats.TelemetryPartial
	case stats.TelemetryAll:
		f.TelemetryMode = stats.TelemetryAll
	default:
		return stats.Filter{}, fmt.Errorf("valor inválido para telemetry: %q", q.Get("telemetry"))
	}

	if fromStr := strings.TrimSpace(q.Get("from")); fromStr != "" {
		t, err := parseDateBound(fromStr, false)
		if err != nil {
			return stats.Filter{}, fmt.Errorf("data inicial inválida: %w", err)
		}
		f.From = &t
	}
	if toStr := strings.TrimSpace(q.Get("to")); toStr != "" {
		t, err := parseDateBound(toStr, true)
		if err != nil {
			return stats.Filter{}, fmt.Errorf("data final inválida: %w", err)
		}
		f.To = &t
	}

	return f, nil
}

func parseDateBound(raw string, endOfDay bool) (time.Time, error) {
	if t, err := time.Parse(time.RFC3339, raw); err == nil {
		return t.UTC(), nil
	}
	d, err := time.ParseInLocation("2006-01-02", raw, time.Local)
	if err != nil {
		return time.Time{}, err
	}
	if endOfDay {
		d = d.Add(24*time.Hour - time.Nanosecond)
	}
	return d.UTC(), nil
}

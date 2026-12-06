package server_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"antigravity-stats/internal/server"
	"antigravity-stats/internal/stats"
)

func setupTestServer(t *testing.T) *server.Server {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(wd, "..", "..", "testdata")
	cfg := stats.Config{
		AntigravityDir: filepath.Join(root, "antigravity"),
		CLIDir:         filepath.Join(root, "antigravity-cli"),
	}
	webFS := fstest.MapFS{
		"index.html": {Data: []byte("<html><body>OK</body></html>")},
		"styles.css": {Data: []byte("body { color: #fff; }")},
		"app.js":     {Data: []byte("console.log('ok');")},
	}
	srv, err := server.New(cfg, webFS)
	if err != nil {
		t.Fatal(err)
	}
	return srv
}

func TestEndpoints(t *testing.T) {
	h := setupTestServer(t).Handler()

	// UI asset
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "OK") {
		t.Fatalf("GET / failed: code=%d body=%s", rec.Code, rec.Body.String())
	}

	// Filtered stats
	req = httptest.NewRequest(http.MethodGet, "/api/stats?app=antigravity-cli", nil)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/stats failed: %d", rec.Code)
	}
	var resp stats.Response
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Summary.TotalSessions != 1 || resp.Sessions[0].ID != "sess-cli-1" {
		t.Fatalf("unexpected filtered stats: %+v", resp.Summary)
	}

	// Project filter: repeated "project" params, facets stay unfiltered.
	req = httptest.NewRequest(http.MethodGet, "/api/stats?project=none&project=/nonexistent", nil)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var presp stats.Response
	if err := json.Unmarshal(rec.Body.Bytes(), &presp); err != nil {
		t.Fatal(err)
	}
	if rec.Code != http.StatusOK || presp.Summary.TotalSessions > resp.TotalAvailable {
		t.Fatalf("project filter failed: code=%d", rec.Code)
	}

	// Refresh
	req = httptest.NewRequest(http.MethodPost, "/api/refresh", nil)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /api/refresh failed: %d", rec.Code)
	}

	// Exports
	for _, tc := range []struct {
		format string
		ctype  string
	}{
		{"csv", "text/csv"},
		{"json", "application/json"},
		{"html", "text/html"},
	} {
		req = httptest.NewRequest(http.MethodGet, "/api/export?format="+tc.format, nil)
		rec = httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("export %s failed: %d", tc.format, rec.Code)
		}
		if !strings.Contains(rec.Header().Get("Content-Type"), tc.ctype) {
			t.Fatalf("export %s unexpected content-type: %s", tc.format, rec.Header().Get("Content-Type"))
		}
		if !strings.Contains(rec.Header().Get("Content-Disposition"), "attachment;") {
			t.Fatalf("export %s missing attachment header", tc.format)
		}
	}

	// Invalid export format
	req = httptest.NewRequest(http.MethodGet, "/api/export?format=xml", nil)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid format, got %d", rec.Code)
	}

	// Session detail endpoint
	req = httptest.NewRequest(http.MethodGet, "/api/session?app=antigravity-cli&id=sess-cli-1", nil)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/session failed: %d", rec.Code)
	}
	var detail stats.SessionDetail
	if err := json.Unmarshal(rec.Body.Bytes(), &detail); err != nil {
		t.Fatal(err)
	}
	if detail.Session.ID != "sess-cli-1" || len(detail.Turns) != 2 {
		t.Fatalf("unexpected session detail: id=%s turns=%d", detail.Session.ID, len(detail.Turns))
	}

	// Missing and unknown session IDs
	req = httptest.NewRequest(http.MethodGet, "/api/session", nil)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for missing id, got %d", rec.Code)
	}

	req = httptest.NewRequest(http.MethodGet, "/api/session?id=missing-id", nil)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for unknown id, got %d", rec.Code)
	}

	// Telemetry coverage filter modes: default/tokens vs partial vs invalid
	req = httptest.NewRequest(http.MethodGet, "/api/stats", nil)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/stats default failed: %d", rec.Code)
	}
	var defaultResp stats.Response
	if err := json.Unmarshal(rec.Body.Bytes(), &defaultResp); err != nil {
		t.Fatal(err)
	}
	if defaultResp.Summary.TotalSessions != 1 || defaultResp.TotalAvailable != 2 {
		t.Fatalf("expected 1 session with tokens out of 2 total, got %+v", defaultResp)
	}

	req = httptest.NewRequest(http.MethodGet, "/api/stats?telemetry=partial", nil)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/stats?telemetry=partial failed: %d", rec.Code)
	}
	var partialResp stats.Response
	if err := json.Unmarshal(rec.Body.Bytes(), &partialResp); err != nil {
		t.Fatal(err)
	}
	if partialResp.Summary.TotalSessions != 2 {
		t.Fatalf("expected 2 non-empty sessions with partial telemetry, got %d", partialResp.Summary.TotalSessions)
	}

	req = httptest.NewRequest(http.MethodGet, "/api/stats?telemetry=bogus", nil)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid telemetry mode, got %d", rec.Code)
	}
}

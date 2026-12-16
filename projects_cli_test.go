package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"antigravity-stats/internal/stats"
)

func TestProjectsCLISubcommands(t *testing.T) {
	tmp := t.TempDir()
	cfgPath := filepath.Join(tmp, "projects.json")
	agDir := filepath.Join(tmp, "ag")
	logsDir := filepath.Join(agDir, "brain", "sess-1", ".system_generated", "logs")
	if err := os.MkdirAll(logsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(logsDir, "transcript.jsonl"), []byte(
		`{"step_index":0,"source":"USER_EXPLICIT","type":"USER_INPUT","created_at":"2026-12-16T09:00:00Z","content":"ping"}`+"\n"+
			`{"step_index":1,"source":"MODEL","type":"PLANNER_RESPONSE","created_at":"2026-12-16T09:00:02Z","model":"gemini-4-hydrogen-medium","input_tokens":50,"output_tokens":10}`+"\n",
	), 0o644); err != nil {
		t.Fatal(err)
	}

	var out, errBuf bytes.Buffer
	code := runProjectsCLI([]string{"add", "-projects", cfgPath, "-regex", "datalab", "agy_ping_.*"}, &out, &errBuf)
	if code != 0 {
		t.Fatalf("projects add failed (%d): %s", code, errBuf.String())
	}
	if !strings.Contains(out.String(), "re:agy_ping_.*") {
		t.Errorf("expected re:agy_ping_.* in output, got: %s", out.String())
	}

	out.Reset()
	errBuf.Reset()
	code = runProjectsCLI([]string{"list", "-projects", cfgPath}, &out, &errBuf)
	if code != 0 {
		t.Fatalf("projects list failed (%d): %s", code, errBuf.String())
	}
	if !strings.Contains(out.String(), "datalab:") || !strings.Contains(out.String(), "re:agy_ping_.*") {
		t.Errorf("unexpected list output: %s", out.String())
	}

	cfg, err := stats.LoadProjectsConfig(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg["datalab"]) != 1 || cfg["datalab"][0] != "re:agy_ping_.*" {
		t.Fatalf("unexpected saved config: %+v", cfg)
	}

	out.Reset()
	errBuf.Reset()
	code = runProjectsCLI([]string{"test", "-antigravity-dir", agDir, "-cli-dir", filepath.Join(tmp, "none"), "-sdk-dir", "", "-regex", "agy_ping_.*"}, &out, &errBuf)
	if code != 0 {
		t.Fatalf("projects test failed (%d): %s", code, errBuf.String())
	}

	out.Reset()
	errBuf.Reset()
	code = runProjectsCLI([]string{"remove", "-projects", cfgPath, "datalab"}, &out, &errBuf)
	if code != 0 {
		t.Fatalf("projects remove failed (%d): %s", code, errBuf.String())
	}
	cfg, err = stats.LoadProjectsConfig(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg) != 0 {
		t.Fatalf("expected empty config after remove, got %+v", cfg)
	}

	// Flags placed after positional args (e.g. `add datalab -regex "agy_ping_.*"`) must still be parsed.
	out.Reset()
	errBuf.Reset()
	code = runProjectsCLI([]string{"add", "datalab", "-regex", "agy_ping_.*", "-projects", cfgPath}, &out, &errBuf)
	if code != 0 {
		t.Fatalf("projects add with trailing flags failed (%d): %s", code, errBuf.String())
	}
	cfg, err = stats.LoadProjectsConfig(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg["datalab"]) != 1 || cfg["datalab"][0] != "re:agy_ping_.*" {
		t.Fatalf("expected [re:agy_ping_.*], got %+v", cfg)
	}
}

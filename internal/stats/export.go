package stats

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"html/template"
	"strconv"
	"strings"
	"time"
)

// ExportCSV serializes filtered sessions to RFC 4180 CSV with UTF-8 BOM.
func ExportCSV(resp Response) ([]byte, error) {
	var buf bytes.Buffer
	// Write UTF-8 BOM so spreadsheets preserve accented titles.
	buf.Write([]byte{0xEF, 0xBB, 0xBF})

	w := csv.NewWriter(&buf)
	header := []string{
		"id",
		"app",
		"title",
		"is_subagent",
		"parent_conversation_id",
		"parent_title",
		"child_count",
		"descendant_count",
		"primary_model",
		"models",
		"started_at",
		"ended_at",
		"last_modified_at",
		"has_transcript",
		"has_token_telemetry",
		"step_count",
		"user_turns",
		"model_turns",
		"tool_calls",
		"input_tokens",
		"cache_read_tokens",
		"output_tokens",
		"total_tokens",
		"estimated_cost_usd",
		"cache_saved_usd",
		"active_wall_seconds",
		"total_wall_seconds",
		"workspaces",
	}
	if err := w.Write(header); err != nil {
		return nil, err
	}

	for _, s := range resp.Sessions {
		row := []string{
			s.ID,
			s.App,
			s.Title,
			strconv.FormatBool(s.IsSubagent),
			s.ParentConversationID,
			s.ParentTitle,
			strconv.Itoa(s.ChildCount),
			strconv.Itoa(s.DescendantCount),
			s.PrimaryModel,
			strings.Join(s.Models, "|"),
			formatOptTime(s.StartedAt),
			formatOptTime(s.EndedAt),
			formatOptTime(s.LastModifiedAt),
			strconv.FormatBool(s.HasTranscript),
			strconv.FormatBool(s.HasTokenTelemetry),
			strconv.Itoa(s.StepCount),
			strconv.Itoa(s.UserTurns),
			strconv.Itoa(s.ModelTurns),
			strconv.Itoa(s.ToolCalls),
			strconv.FormatInt(s.InputTokens, 10),
			strconv.FormatInt(s.CacheReadTokens, 10),
			strconv.FormatInt(s.OutputTokens, 10),
			strconv.FormatInt(s.TotalTokens, 10),
			fmt.Sprintf("%.4f", s.EstimatedCostUSD),
			fmt.Sprintf("%.4f", s.CacheSavedUSD),
			fmt.Sprintf("%.2f", s.ActiveWallSeconds),
			fmt.Sprintf("%.2f", s.TotalWallSeconds),
			strings.Join(s.Workspaces, "|"),
		}
		if err := w.Write(row); err != nil {
			return nil, err
		}
	}

	w.Flush()
	if err := w.Error(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// ExportJSON serializes the full response payload (summary + filtered sessions) as formatted JSON.
func ExportJSON(resp Response) ([]byte, error) {
	return json.MarshalIndent(resp, "", "  ")
}

var htmlExportTmpl = template.Must(template.New("report").Funcs(template.FuncMap{
	"fmtFloat": func(v float64) string {
		return fmt.Sprintf("%.2f", v)
	},
	"fmtInt64": func(v int64) string {
		return formatGroupedInt(v)
	},
	"fmtUSD": func(v float64) string {
		return fmt.Sprintf("$%.2f", v)
	},
	"fmtDur": func(sec float64) string {
		return FormatDuration(sec)
	},
	"fmtDate": func(t *time.Time) string {
		if t == nil {
			return "-"
		}
		return t.Local().Format("2006-01-02 15:04")
	},
	"join": func(items []string) string {
		if len(items) == 0 {
			return "-"
		}
		return strings.Join(items, ", ")
	},
}).Parse(`<!DOCTYPE html>
<html lang="pt-BR">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Relatório Antigravity Stats</title>
<style>
:root {
  --bg: #0f1419;
  --surface: #171e26;
  --border: #283340;
  --text: #e6edf3;
  --muted: #8b9bb0;
  --accent: #38bdf8;
}
* { box-sizing: border-box; }
body {
  margin: 0;
  padding: 24px;
  font-family: system-ui, -apple-system, Segoe UI, Roboto, sans-serif;
  background: var(--bg);
  color: var(--text);
  line-height: 1.5;
}
header { margin-bottom: 20px; }
h1 { margin: 0 0 4px; font-size: 1.5rem; }
.meta { color: var(--muted); font-size: 0.9rem; }
.kpis {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(190px, 1fr));
  gap: 12px;
  margin-bottom: 24px;
}
.card {
  background: var(--surface);
  border: 1px solid var(--border);
  border-radius: 10px;
  padding: 14px;
}
.card-label { color: var(--muted); font-size: 0.8rem; text-transform: uppercase; letter-spacing: 0.04em; }
.card-value { font-size: 1.35rem; font-weight: 700; margin-top: 6px; color: var(--accent); }
.card-sub { color: var(--muted); font-size: 0.82rem; margin-top: 4px; }
table {
  width: 100%;
  border-collapse: collapse;
  background: var(--surface);
  border: 1px solid var(--border);
  border-radius: 10px;
  overflow: hidden;
  font-size: 0.86rem;
}
th, td {
  padding: 9px 10px;
  border-bottom: 1px solid var(--border);
  text-align: left;
  vertical-align: top;
}
th { background: #1d2630; color: var(--muted); font-weight: 600; }
.num { text-align: right; font-variant-numeric: tabular-nums; }
.badge {
  display: inline-block;
  padding: 2px 7px;
  border-radius: 999px;
  font-size: 0.75rem;
  border: 1px solid var(--border);
}
</style>
</head>
<body>
<header>
  <h1>Antigravity &amp; Antigravity CLI — Relatório de Sessões</h1>
  <div class="meta">Gerado em {{.GeneratedAt.Local.Format "2006-01-02 15:04:05"}} · {{.Summary.TotalSessions}} sessões ({{.Summary.SessionsWithTranscript}} com transcript, {{.Summary.SessionsWithTokens}} com telemetria de tokens)</div>
</header>

<section class="kpis">
  <article class="card">
    <div class="card-label">Média Turnos (Usuário)</div>
    <div class="card-value">{{fmtFloat .Summary.AvgUserTurns}}</div>
    <div class="card-sub">Total: {{.Summary.TotalUserTurns}}</div>
  </article>
  <article class="card">
    <div class="card-label">Média Turnos (Modelo)</div>
    <div class="card-value">{{fmtFloat .Summary.AvgModelTurns}}</div>
    <div class="card-sub">Total: {{.Summary.TotalModelTurns}}</div>
  </article>
  <article class="card">
    <div class="card-label">Média Tool Calls</div>
    <div class="card-value">{{fmtFloat .Summary.AvgToolCalls}}</div>
    <div class="card-sub">Total: {{.Summary.TotalToolCalls}}</div>
  </article>
  <article class="card">
    <div class="card-label">Média Tokens / Sessão</div>
    <div class="card-value">{{fmtFloat .Summary.AvgTokens}}</div>
    <div class="card-sub">Total: {{fmtInt64 .Summary.TotalTokens}} ({{fmtUSD .Summary.TotalCostUSD}} · {{.Summary.SessionsWithTokens}} sessões)</div>
  </article>
  <article class="card">
    <div class="card-label">Wall Time Ativo (Média)</div>
    <div class="card-value">{{fmtDur .Summary.AvgActiveWallSeconds}}</div>
    <div class="card-sub">Total: {{fmtDur .Summary.TotalActiveWallSeconds}}</div>
  </article>
  <article class="card">
    <div class="card-label">Wall Time Total (Média)</div>
    <div class="card-value">{{fmtDur .Summary.AvgTotalWallSeconds}}</div>
    <div class="card-sub">Total: {{fmtDur .Summary.TotalWallSeconds}}</div>
  </article>
</section>

<table>
  <thead>
    <tr>
      <th>Sessão</th>
      <th>Origem</th>
      <th>Tipo</th>
      <th>Modelo</th>
      <th>Início</th>
      <th class="num">Turnos (U/M)</th>
      <th class="num">Tools</th>
      <th class="num">Tokens</th>
      <th class="num">Custo (USD)</th>
      <th class="num">Wall Ativo</th>
      <th class="num">Wall Total</th>
    </tr>
  </thead>
  <tbody>
    {{range .Sessions}}
    <tr>
      <td><strong>{{.Title}}</strong><div class="meta">{{.ID}}</div></td>
      <td><span class="badge">{{.App}}</span></td>
      <td>{{if .IsSubagent}}Subagente{{else}}Principal{{end}}</td>
      <td>{{if .PrimaryModel}}{{.PrimaryModel}}{{else}}-{{end}}</td>
      <td>{{fmtDate .StartedAt}}</td>
      <td class="num">{{.UserTurns}} / {{.ModelTurns}}</td>
      <td class="num">{{.ToolCalls}}</td>
      <td class="num">{{if .HasTokenTelemetry}}{{fmtInt64 .TotalTokens}}{{else}}-{{end}}</td>
      <td class="num">{{if .HasTokenTelemetry}}{{fmtUSD .EstimatedCostUSD}}{{else}}-{{end}}</td>
      <td class="num">{{fmtDur .ActiveWallSeconds}}</td>
      <td class="num">{{fmtDur .TotalWallSeconds}}</td>
    </tr>
    {{end}}
  </tbody>
</table>
</body>
</html>
`))

// ExportHTML renders a standalone offline HTML report for the filtered dataset.
func ExportHTML(resp Response) ([]byte, error) {
	var buf bytes.Buffer
	if err := htmlExportTmpl.Execute(&buf, resp); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// FormatDuration formats seconds into a compact human-readable duration.
func FormatDuration(sec float64) string {
	if sec <= 0 {
		return "0s"
	}
	d := time.Duration(sec * float64(time.Second))
	if d < time.Minute {
		return fmt.Sprintf("%.1fs", sec)
	}
	h := int(d.Hours())
	m := int(d.Minutes()) % 60
	s := int(d.Seconds()) % 60
	if h > 0 {
		return fmt.Sprintf("%dh %02dm %02ds", h, m, s)
	}
	return fmt.Sprintf("%dm %02ds", m, s)
}

func formatOptTime(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

func formatGroupedInt(n int64) string {
	sign := ""
	if n < 0 {
		sign = "-"
		n = -n
	}
	s := strconv.FormatInt(n, 10)
	if len(s) <= 3 {
		return sign + s
	}
	var out []byte
	rem := len(s) % 3
	if rem > 0 {
		out = append(out, s[:rem]...)
		if len(s) > rem {
			out = append(out, ',')
		}
	}
	for i := rem; i < len(s); i += 3 {
		out = append(out, s[i:i+3]...)
		if i+3 < len(s) {
			out = append(out, ',')
		}
	}
	return sign + string(out)
}

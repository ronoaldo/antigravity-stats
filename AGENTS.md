# AGENTS.md

Guidelines for coding agents working in `antigravity-stats`.

## Project Overview

`antigravity-stats` is a self-contained Go application (with zero external module dependencies in `go.mod`) that inspects local Antigravity and Antigravity CLI session data (`~/.gemini/antigravity` and `~/.gemini/antigravity-cli`), computes usage/cost/wall-time metrics, and serves an embedded web dashboard (`//go:embed web/*`).

## Core Architecture

- **`main.go`**: Parses CLI flags (`-addr`, `-antigravity-dir`, `-cli-dir`, `-pricing`, `-summary`), embeds `web/*`, initializes `internal/server.Server`, and handles graceful HTTP shutdown.
- **`internal/stats/`**:
  - `types.go`: Canonical JSON/API data structures (`Session`, `SubtreeTotals`, `TurnDetail`, `SessionDetail`, `Summary`, `Filter`, `Response`).
  - `loader.go`: Reads `conversation_summaries.db` (via `sqlite3` CLI `-json`), `brain/<id>/.system_generated/logs/transcript.jsonl` / `transcript_full.jsonl`, `annotations/*.pbtxt`, and `conversations/<id>.db` / `.pb`. Links parent/subagent hierarchies and rolls up `SubtreeTotals`.
  - `pricing.go`: Built-in USD rates per 1M tokens (`DefaultPricingTable`), prefix boundary matching (`Lookup`), and cost/cache-savings calculation (`Calculate`).
  - `aggregate.go`: Filtering (`FilterSessions`), metric aggregation (`Summarize`, `BuildResponse`), daily buckets, and facets.
  - `export.go`: `ExportCSV`, `ExportJSON`, and `ExportHTML` (intentionally kept as a clean, flat, minimal HTML data report).
- **`internal/server/`**:
  - `server.go`: Standard library `net/http` mux (`GET /`, `GET /api/stats`, `GET /api/session`, `POST /api/refresh`, `GET /api/export`).
- **`web/`**:
  - Pure HTML/CSS/JS embedded at compile time via `//go:embed web/*` (non-recursive glob — keep all static web assets directly in `web/`).
  - Follows the `ronoaldo.com` Stitch design systems: **Clean & Comfy Tech** (`data-theme="light"`) and **Cyber Cloud** (`data-theme="dark"`), styled via CSS custom properties in `web/styles.css`.
  - Bilingual UI (`pt-BR` and `en`) managed via `web/i18n.js` (`window.AGStatsI18n`).

## Engineering & Style Rules

1. **Zero external dependencies**:
   - Keep `go.mod` free of third-party Go modules; rely on the Go standard library (`sqlite3` is invoked as an optional external CLI binary when available).
   - Do not add JavaScript frameworks, bundlers, or CSS CDN scripts (e.g., no Tailwind CDN) to `web/` or `export.go`.
2. **HTML & CSS discipline**:
   - Avoid inline `style=""` attributes and duplicated CSS rules. Keep theme tokens centralized under `:root, [data-theme="light"]` and `[data-theme="dark"]` in `web/styles.css`.
   - Maintain both `light` (Clean & Comfy) and `dark` (Cyber Cloud) themes whenever modifying UI components.
   - Keep every user-facing UI string localized in both `'pt-BR'` and `'en'` inside `web/i18n.js` and avoid hardcoding untranslated strings in `web/app.js` or `web/index.html`.
3. **HTML Export (`internal/stats/export.go`)**:
   - Keep `ExportHTML` flat, minimal, printable, and self-contained with basic CSS focused purely on data and statistics.
4. **Go conventions**:
   - Use `go doc` to verify standard library APIs.
   - Preserve existing comments/docstrings on untouched code.
   - Keep `//go:embed web/*` compatibility in mind if adding assets under `web/` (single directory depth unless `main.go` embed pattern is updated).
5. **Testing & Verification**:
   - Add or update unit/integration tests in `internal/stats/stats_test.go` and `internal/server/server_test.go` (using fixtures in `testdata/` or `t.TempDir()`).
   - Always run after edits:
     ```bash
     go test -v ./...
     go vet ./...
     go build -o antigravity-stats .
     ```
   - When modifying `web/`, also verify the running server and inspect the live UI in a browser (checking both themes, both languages, console errors, and `/api/stats`, `/api/session`, `/api/export`).
6. **Git**:
   - Never commit or push unless explicitly requested by the user.
   - Never commit the compiled `antigravity-stats` binary (listed in `.gitignore`).

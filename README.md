# Antigravity Stats

> **[🇧🇷 Leia em Português (pt-BR)](README.pt-BR.md)**

Local observability dashboard and CLI summary tool for **Antigravity**, **Antigravity CLI**, and **Antigravity SDK** sessions. Built purely with the Go standard library and zero external runtime JavaScript dependencies.

## Features

- **Multi-source local discovery**: Reads session metadata (`conversation_summaries.db` via `sqlite3` CLI when present), transcript logs (`brain/<id>/.system_generated/logs/transcript.jsonl` or `transcript_full.jsonl`), fallback titles (`annotations/*.pbtxt`), and model metadata (`conversations/<id>.db` or `.pb`).
- **Parent / Subagent hierarchy**: Automatically links subagent sessions to their parent conversation, computes subtree rollups, and supports both **Hierarchy** (expandable tree) and **Flat list** views.
- **Token & estimated API cost analytics**: Tracks input, cache-read, and output tokens, cache-hit savings, and estimated USD value per model (with support for custom JSON pricing overrides via `-pricing`).
- **Turn & wall-time metrics**: Counts user/model turns, tool calls (with top tool breakdown), active wall time (per user-turn window), and total session wall time.
- **Interactive web dashboard**:
  - **Dual `ronoaldo.com` Stitch Design System**: Switch seamlessly between **Clean & Comfy** (light) and **Cyber Cloud** (dark).
  - **Bilingual UI**: Instant switch between **English (`EN`)** and **Português (`PT`)**.
  - **Filtering & sorting**: Filter by origin (`antigravity`, `antigravity-cli`, `antigravity-sdk`), model, subagent visibility, telemetry completeness (`tokens`, `partial`, `all`), date range presets, and text search.
  - **Session detail modal**: Turn-by-turn breakdown, parent/child navigation, and tool usage pills.
- **Exports**: Download filtered datasets as **CSV** (UTF-8 BOM), **JSON**, or a clean flat **HTML** report.

## Requirements

- **Go 1.27+** (or compatible toolchain defined in `go.mod`)
- **`sqlite3` CLI** (optional, recommended): used to query `conversation_summaries.db` and `conversations/<id>.db` without CGO/external SQLite drivers. If `sqlite3` is missing, transcript scanning still works with a non-fatal warning.

## Quick Start

```bash
# Build the binary (embeds web/ assets)
go build -o antigravity-stats .

# Run the local dashboard server (default http://127.0.0.1:8787)
./antigravity-stats
```

Or run directly without building:

```bash
go run .
```

## CLI Flags

| Flag | Default | Description |
| --- | --- | --- |
| `-addr` | `127.0.0.1:8787` | Local HTTP server listen address |
| `-antigravity-dir` | `~/.gemini/antigravity` | Antigravity data directory |
| `-cli-dir` | `~/.gemini/antigravity-cli` | Antigravity CLI data directory |
| `-sdk-dir` | `~/.gemini/antigravity-sdk` | Antigravity SDK `app_data_dir` directory (supports multiple paths separated by `:` on Linux/macOS); SDK sessions written to the default `~/.gemini/antigravity/brain` are also auto-classified as `antigravity-sdk` |
| `-pricing` | `""` | Optional JSON file overriding model rates per 1M tokens |
| `-projects` | `""` | Optional JSON file grouping folders into named projects (e.g. renamed/moved folders). Defaults to `<user config dir>/antigravity-stats/projects.json` when it exists |
| `-summary` | `false` | Print aggregated summary JSON (telemetry-complete sessions) and exit |

### Projects (`-projects` and `projects` CLI)

Sessions are grouped by working folder. Symlinked paths are merged automatically.
To merge renamed/moved folders or dynamic workspaces (using `re:` Go regular expressions), pass a JSON file mapping a project name to its folders or regex patterns:

```json
{
  "driveway": ["/home/me/workspace/driveway", "/home/me/workspace/old-driveway-name"],
  "datalab": ["re:agy_ping_.*"]
}
```

You can manage `<user config dir>/antigravity-stats/projects.json` directly via the `projects` subcommand:

```bash
antigravity-stats projects test -regex "agy_ping_.*"
antigravity-stats projects add -regex datalab "agy_ping_.*"
antigravity-stats projects list
antigravity-stats projects remove datalab "re:agy_ping_.*"
```

### Custom Pricing Override (`-pricing`)

Pass a JSON file mapping model IDs or prefixes to USD rates per 1,000,000 tokens:

```json
{
  "gemini-4-hydrogen": {
    "input_per_1m": 1.50,
    "cache_read_per_1m": 0.075,
    "output_per_1m": 7.50
  }
}
```

## HTTP API Endpoints

| Method & Path | Description |
| --- | --- |
| `GET /` | Embedded web dashboard (`web/`) |
| `GET /api/stats` | Filtered summary, facets, and session list (`app`, `model`, `subagent`, `telemetry`, `from`, `to`, `search`, `refresh=1`) |
| `GET /api/session` | Detailed session hierarchy and turn-by-turn breakdown (`id` required, optional `app`) |
| `POST /api/refresh` | Reloads session data from disk |
| `GET /api/export` | Exports filtered data (`format=csv\|json\|html` plus filter query params) |

## Project Layout

```text
.
├── main.go                     # Entry point, CLI flags, embedded web FS, HTTP server lifecycle
├── internal/
│   ├── server/
│   │   ├── server.go           # HTTP handlers and query filter parsing
│   │   └── server_test.go      # HTTP endpoint tests
│   └── stats/
│       ├── types.go            # Core structs (Session, Filter, Summary, SessionDetail, etc.)
│       ├── loader.go           # Disk discovery, transcript/protobuf/SQLite parsing, hierarchy linking
│       ├── pricing.go          # Built-in model rates, prefix lookup, and cost calculation
│       ├── aggregate.go        # Filtering, summary aggregation, timeline buckets, facets
│       ├── export.go           # CSV, JSON, and flat HTML report exporters
│       └── stats_test.go       # Unit and E2E tests using testdata/
├── web/
│   ├── index.html              # Dashboard HTML shell
│   ├── styles.css              # Dual theme CSS (Clean & Comfy Light / Cyber Cloud Dark)
│   ├── i18n.js                 # Portuguese (pt-BR) and English (en) translations
│   └── app.js                  # Dashboard state, charts, table tree, modal, theme & lang switching
└── testdata/                   # Fixture sessions for automated tests
```

## Running Tests

```bash
go test -v ./...
```

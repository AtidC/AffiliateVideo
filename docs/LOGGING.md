# AffiliateVideo development logging

## Correlation ID

The UI creates one UUID and sends it as `X-Request-ID`. The Go API validates
the header, returns it in the response header, and attaches the same UUID to
every JSONL log entry for that request (including outbound web service / I/O
calls via `context.Context`). If the header is missing or invalid, the API
generates a UUID.

Use one UUID to follow the complete flow:

```text
ui.action -> api.request -> server handler (source) -> outbound I/O (source) -> api.response
```

Every backend line carries a `source` field identifying the emitting code
location as `package.(*Type).Function` (e.g.
`server.(*Server).handleCreateProject`, `statestore.(*D1Ledger).do`). There
is no `event` field.

## Browser log

Development mode writes JSON lines to the browser console and stores the most
recent 200 entries in `localStorage` under `affiliate-video.logs.v1`.

Inspect or export the stored entries from the browser console:

```javascript
window.affiliateVideoLogs.get()
window.affiliateVideoLogs.download()
window.affiliateVideoLogs.clear()
```

Browser entries include `requestID`, `component` (`ui` or `api`), `event`,
`action`, `method`, `path`, `status`, `elapsed_ms`, `input`, and `output`.

## Backend JSONL log

`make dev-backend` writes JSONL to `/tmp/affiliate-video-backend.log` by
default. Override the path with `BACKEND_LOG_FILE`.

```bash
make dev-backend
make dev-backend BACKEND_LOG_FILE=/tmp/my-backend.jsonl
```

Every JSONL entry uses the timestamp format `YYYY-MM-DDTHH:MM:SS.mmm`
(3-digit milliseconds, local time) with `time`, `level`, `requestID`,
`source`, and `msg` ordered first.

### 1. HTTP Request Summary (1 line per request)

- Skip CORS `OPTIONS` preflight requests when `status < 400`.
- Emit **one** summary line after the handler finishes (no duplicate
  `started` + `completed` lines and no duplicated `input`).
- `source` identifies the emitting handler, e.g.
  `"server.(*Server).handleCreateProject"` (unregistered paths fall back to
  `"server.requestLoggingMiddleware"`).
- `msg` describes the action in short plain language (e.g.
  `"Read wallet balance"`, `"Create project"`, `"Generate creative preview"`,
  `"Confirm and generate video"`).
- Omit `input` / `output` when empty (no noisy `null` fields).
- **Do not emit `elapsed_ms`** on the HTTP wrapper line — `elapsed_ms` is
  recorded only on outbound web service / I/O calls.
- Always include `error` with the real root-cause error string when an
  internal or upstream error occurs (client JSON responses stay safe and do
  not leak internal secrets/details).

### 2. Outbound Web Service / I/O Calls

Every outbound call to an external service or storage adapter logs one line
correlated by `requestID` from `context.Context`:

- Targets: `worker_state`, `worker_config`, `llm`, `higgsfield`
- Fields: `source` (e.g. `"statestore.(*D1Ledger).do"`,
  `"llm.(*OpenAICompatClient).GenerateCreativePlan"`), `msg` in short plain
  language (e.g. `"Save project to state store"`, `"Call LLM"` — method and
  URL live in their own fields), `target`, `method`, `url`,
  **`elapsed_ms`**, `status`, **`input`** (truncated to 8 KB),
  **`output`** (truncated to 8 KB), and `error` when the call fails
- Security redaction:
  - Never log `Authorization`, `X-State-Token`, or API keys
  - Redact `/provider-config` `output` strictly as `"[redacted]"`

Example line:

```json
{"time":"2026-12-26T09:44:47","level":"INFO","requestID":"b7c1e382-…","source":"statestore.(*D1Ledger).do","msg":"Save project to state store","target":"worker_state","method":"POST","url":"https://…/state/project","elapsed_ms":213,"status":201}
```

Follow or grep the log:

```bash
make backend-log-tail
make backend-log-grep BACKEND_LOG_REQUEST_ID=<requestID>
```

The log file is append-only. Remove it explicitly when a fresh demo is needed:

```bash
rm /tmp/affiliate-video-backend.log
```

## Agent evidence workflow (VS Code agents, e.g. Antigravity)

The backend log lives outside the workspace (`/tmp/...`), so VS Code agents
cannot read it directly. During testing, the implementation engineer copies
evidence into the gitignored workspace folder `.agent-evidence/`:

- `.agent-evidence/backend-log.jsonl` — full backend log snapshot
  (`make evidence-log`)
- `.agent-evidence/backend-log-<requestID>.jsonl` — one request's lines
  (`make evidence-log-grep BACKEND_LOG_REQUEST_ID=<requestID>`)
- `.agent-evidence/<step>-<name>.png` — browser screenshots captured during
  UI testing (e.g. `01-product-input.png`)

VS Code agents can open these files directly. The equivalent VS Code tasks
are `evidence: copy backend log` and `evidence: grep backend log by
requestID` (`.vscode/tasks.json`), which also stream live output into the
Terminal panel.

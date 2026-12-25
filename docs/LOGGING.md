# AffiliateVideo development logging

## Correlation ID

The UI creates one UUID and sends it as `X-Request-ID`. The Go API validates
the header, returns it in the response header, and attaches the same UUID to
every JSONL log entry for that request (including outbound web service / I/O
calls via `context.Context`). If the header is missing or invalid, the API
generates a UUID.

Use one UUID to follow the complete flow:

```text
ui.action -> api.request -> http.request -> io.call (worker_state / llm / higgsfield) -> api.response
```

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

Every JSONL entry uses the timestamp format `YYYY-MM-DDTHH:MM:SS` with
`time`, `level`, `requestID`, and `msg` ordered first.

### 1. HTTP Request Summary (1 line per request)

- Skip CORS `OPTIONS` preflight requests when `status < 400`.
- Emit **one** `event: "http.request"` line after the handler finishes (no
  duplicate `started` + `completed` lines and no duplicated `input`).
- `msg` describes the action in plain language (e.g. `"Read wallet balance"`,
  `"Create project"`, `"Generate creative preview"`, `"Confirm and generate video"`).
- Omit `input` / `output` when empty (no noisy `null` fields).
- **Do not emit `elapsed_ms`** on the HTTP wrapper line — `elapsed_ms` is
  recorded only on outbound web service / I/O calls.
- Always include `error` with the real root-cause error string when an
  internal or upstream error occurs (client JSON responses stay safe and do
  not leak internal secrets/details).

### 2. Outbound Web Service / I/O Calls (`event: "io.call"`)

Every outbound call to an external service or storage adapter logs one
`event: "io.call"` line correlated by `requestID` from `context.Context`:

- Targets: `worker_state`, `worker_config`, `llm`, `higgsfield`
- Fields: `requestID`, `msg` (e.g. `"I/O worker_state: POST /project"`),
  `event: "io.call"`, `target`, `method`, `url`, **`elapsed_ms`**, `status`,
  **`input`** (truncated to 8 KB), **`output`** (truncated to 8 KB), and
  `error` when the call fails
- Security redaction:
  - Never log `Authorization`, `X-State-Token`, or API keys
  - Redact `/provider-config` `output` strictly as `"[redacted]"`

Follow or grep the log:

```bash
make backend-log-tail
make backend-log-grep BACKEND_LOG_REQUEST_ID=<requestID>
```

The log file is append-only. Remove it explicitly when a fresh demo is needed:

```bash
rm /tmp/affiliate-video-backend.log
```

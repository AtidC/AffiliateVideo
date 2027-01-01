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

`make dev-backend` writes compact structured JSONL to
`/tmp/affiliate-video-backend.log` by default. Override the path with
`BACKEND_LOG_FILE`.

```bash
make dev-backend
make dev-backend BACKEND_LOG_FILE=/tmp/my-backend.jsonl
```

Every JSONL entry uses the timestamp format `YYYY-MM-DDTHH:MM:SS.mmm`
(3-digit milliseconds, local time) with `time`, `level`, `requestID`,
`source`, and `msg` ordered first. Raw request/response bodies (such as LLM
system prompts or full video plans) are **never** dumped into the main JSONL
log, so every line stays valid JSON and UTF-8 safe.

### 1. HTTP Request Summary (1 line per request)

- Skip CORS `OPTIONS` preflight requests when `status < 400`.
- Emit **one** compact summary line after the handler finishes (no duplicate
  `started` + `completed` lines).
- `source` identifies the emitting handler, e.g.
  `"server.(*Server).handleCreateProject"` (unregistered paths fall back to
  `"server.requestLoggingMiddleware"`).
- `msg` describes the action in short plain language (e.g.
  `"Read wallet balance"`, `"Create project"`, `"Generate video prompt"`).
- Size and metadata fields instead of raw `input` / `output` dumps:
  - `req_bytes`, `resp_bytes` (omitted when 0)
  - `meta`: compact subset of non-sensitive fields (`presetId`, `archetype`,
    `voiceMode`, `durationSeconds`, `format`, `revision`, `productImageEdits`,
    `contentType`, `resolution`, `aspectRatio`, `product_image_count`,
    `has_character_image`, `video_count`, `draft_count`, `project_count`,
    `character_count`, `transaction_count`, `id`, `projectId`, `runId`,
    `stage`, `plan_status`, `error_code`, `error_message`).
- **Do not emit `elapsed_ms`** on the HTTP wrapper line — `elapsed_ms` is
  recorded only on outbound web service / I/O calls.
- Always include `error` with the real root-cause error string when an
  internal or upstream error occurs (client JSON responses stay safe and do
  not leak internal secrets/details).

### 2. Outbound Web Service / I/O Calls

Every outbound call to an external service or storage adapter logs one compact
line correlated by `requestID` from `context.Context`:

- Targets: `worker_state`, `worker_config`, `llm`, `higgsfield`, `omise`
- Common fields: `source`, `msg`, `target`, `method`, `url`, **`elapsed_ms`**,
  `status` (omitted when 0), `req_bytes`, `resp_bytes`, `phase` (`dns`,
  `connect`, `tls`, `write_req`, `await_headers`, `got_headers`,
  `stream_read`, `json_read`, `done`), `error_kind` (`idle_timeout`,
  `total_timeout`, `parent_canceled`, `dial_error`, `tls_error`, `http_error`,
  `stream_error`, `decode_error`, `request_error`), `error_snippet` (UTF-8-safe,
  max 512 bytes, only on error), `meta`, and `error` when the call fails.
- Additional `meta` fields for `llm` calls (`httptrace` + stream summary):
  - Request: `model`, `stream`, `json_mode`, `reasoning_effort`,
    `max_thinking_tokens`, `max_completion_tokens`, `temperature`,
    `system_bytes`, `user_text_bytes`, `image_count`, `image_hosts`
  - Network trace: `dns_ms`, `connect_ms`, `tls_ms`, `reused_conn`,
    `wrote_req_ms`, `ttfb_ms`
  - Response headers (when received): `cf_ray`, `x_request_id`
  - SSE summary: `ttft_ms`, `chunks`, `reasoning_chars`, `content_chars`,
    `finish_reason`, and UTF-8-safe `content_tail` (only on error or
    `finish_reason != "stop"`)
  - Error flags: `idle_fired`, `total_timeout_fired`, `parent_ctx_err`
- Security redaction:
  - Never log `Authorization`, `X-State-Token`, or API keys
  - Redact `/provider-config` and Omise `output` strictly as `"[redacted]"`

Example lines:

```json
{"time":"2026-12-31T17:45:01.213","level":"INFO","requestID":"b7c1e382-…","source":"statestore.(*D1Ledger).do","msg":"Save project to state store","elapsed_ms":213,"method":"POST","phase":"done","req_bytes":412,"resp_bytes":628,"status":201,"target":"worker_state","url":"https://…/state/project"}
{"time":"2026-12-31T17:45:27.450","level":"INFO","requestID":"56e76270-…","source":"llm.(*OpenAICompatClient).GenerateVideoPromptPlan","msg":"Generate creative plan with LLM","elapsed_ms":26459,"meta":{"chunks":1881,"connect_ms":34,"content_chars":13269,"dns_ms":12,"finish_reason":"stop","image_count":2,"image_hosts":["d3snorpfx4xhv8.cloudfront.net"],"json_mode":true,"model":"deepseek-ai/deepseek-v4.1-flash-1214","reasoning_chars":9356,"reasoning_effort":"low","reused_conn":false,"stream":true,"system_bytes":10828,"tls_ms":51,"ttfb_ms":2140,"ttft_ms":2902,"user_text_bytes":1945,"wrote_req_ms":99},"method":"POST","phase":"done","req_bytes":13044,"resp_bytes":48120,"status":200,"target":"llm","url":"https://api-cdn.deploy.com/api/v1/chat/completions"}
{"time":"2026-12-31T17:52:51.050","level":"ERROR","requestID":"8e85c3b3-…","source":"llm.(*OpenAICompatClient).GenerateVideoPromptPlan","msg":"Generate creative plan with LLM","elapsed_ms":45000,"error":"llm: idle timeout after 45s waiting for stream chunk: Post \"https://api-cdn.deploy.com/api/v1/chat/completions\": context canceled","error_kind":"idle_timeout","meta":{"connect_ms":38,"dns_ms":10,"idle_fired":true,"image_count":2,"image_hosts":["d3snorpfx4xhv8.cloudfront.net"],"json_mode":true,"model":"deepseek-ai/deepseek-v4.1-flash-1214","reused_conn":false,"stream":true,"system_bytes":10828,"tls_ms":49,"total_timeout_fired":false,"user_text_bytes":1884,"wrote_req_ms":102},"method":"POST","phase":"await_headers","req_bytes":12980,"target":"llm","url":"https://api-cdn.deploy.com/api/v1/chat/completions"}
```

### 3. Optional Raw Payload Dumps (`LOG_DUMP_DIR`)

Raw payload dumping is **disabled by default**. When debugging requires
inspecting full request/response payloads locally, set `LOG_DUMP_DIR`:

```bash
LOG_DUMP_DIR=/tmp/affiliate-video-dumps make dev-backend
```

- Directory mode `0o700`, file mode `0o600`, sanitized filenames
  (`<timestamp>-<seq>-<requestID>-<target>-req.bin` / `-resp.bin`).
- The log entry includes `dump_path` (or `dump_error` if writing fails, never
  failing the request).
- **Security redaction:** Never dumps `Authorization`, `X-State-Token`, API
  keys, calls marked `RedactOutput: true` (`/provider-config`, Omise), or HTTP
  bodies under `/v1/payments/` and `/v1/webhooks/`.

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

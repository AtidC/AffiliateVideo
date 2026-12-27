# TASK-014 — Backend SSE Streaming for `OpenAICompatClient` + Switch LLM to `deepseek-ai/deepseek-v4.1-flash-1214`

- **Status:** `DONE`
- **Owner:** GitHub Copilot (Implementation Engineer)
- **Reviewer:** Antigravity (PM / BA / SA / UX-UI / QA)
- **Depends on:** `TASK-012` (`DONE`)
- **Report path:** `docs/handoffs/reports/TASK-014-report.md`
- **Contract reference:** `contracts/provider/deploy.md`
- **Logging reference:** `docs/LOGGING.md` (updated log pattern: `source` + human-readable `msg`, no `event` field)

---

## 1. Objective & Root Cause

`llm.(*OpenAICompatClient).GenerateCreativePlan` hits timeout errors due to 3 root causes:

1. `NewOpenAICompatClient` hardcodes `Client: &http.Client{Timeout: 90 * time.Second}` in `backend/internal/adapter/llm/openai_compat.go`.
2. Deploy.com defaults `reasoning_effort` to `max` when `LLM_REASONING_EFFORT` is unset, causing long/runaway thinking-token spend on reasoning models with vision input.
3. Non-streaming (`Stream: false`) keeps the HTTP response silent for 60–90+s with no per-chunk idle timeout, no TTFT/chunk telemetry, and risk of proxy idle drops.

This task implements **Option A (Backend SSE Streaming)** while keeping the Go → Frontend HTTP contract unchanged, adds `max_thinking_tokens`, `timeoutSeconds`, and `idleTimeoutSeconds` controls, and updates `worker/wrangler.toml` `[vars]` to target **`deepseek-ai/deepseek-v4.1-flash-1214`** with recommended anti-timeout tuning.

---

## 2. Allowed Files / Scope

### Modify
- `backend/internal/adapter/llm/openai_compat.go`
- `backend/internal/adapter/llm/openai_compat_test.go`
- `backend/internal/usecase/creative/service.go`
- `backend/internal/adapter/statestore/provider_config.go`
- `backend/cmd/api/main.go`
- `worker/src/provider_config.js`
- `worker/wrangler.toml`
- `worker/test/state.test.mjs`

### Create
- `docs/handoffs/reports/TASK-014-report.md`

### Out of Scope (DO NOT modify)
- `web/` (keep Go → Frontend HTTP contract unchanged)
- `extension/`
- `app/`
- `backend/go.mod`, `backend/go.sum` (no new dependencies)
- `worker/src/state.js`, `worker/src/index.js`
- `.env` (local user env file — do NOT read/edit/commit)
- Do **NOT** rename `name = "affiliate-video-shopee-lookup"` or `binding = "STATE_DB"` in `worker/wrangler.toml`
- Do **NOT** run `wrangler deploy`

---

## 3. Technical Specification

### 3.1 `backend/internal/adapter/llm/openai_compat.go`

Add package-level defaults:
- `DefaultTotalTimeout = 180 * time.Second`
- `DefaultIdleTimeout = 45 * time.Second`

Add fields on `OpenAICompatClient`:
- `Stream bool` (default `true` in `NewOpenAICompatClient`)
- `MaxThinkingTokens int` (`0` = omit from request JSON)
- `TotalTimeout time.Duration` (default `DefaultTotalTimeout` in `NewOpenAICompatClient`)
- `IdleTimeout time.Duration` (default `DefaultIdleTimeout` in `NewOpenAICompatClient`)

Add setters on `*OpenAICompatClient`:
- `SetStream(enabled bool)`
- `SetMaxThinkingTokens(n int)`
- `SetTimeouts(total, idle time.Duration)` (only override when `> 0`)

**CRITICAL `http.Client.Timeout` pitfall:**
- In `NewOpenAICompatClient`, set `Client: &http.Client{}` (`Timeout: 0` — do **NOT** set `90 * time.Second`, because `http.Client.Timeout` cuts off reading long SSE streams even while chunks are actively arriving).
- In `client()`, if `c.Client == nil`, return `&http.Client{}` (instead of `http.DefaultClient`, or safe default with `Timeout: 0`).
- Enforce timeouts per call inside `doChat`:
  1. `totalTimeout := c.TotalTimeout`; if `<= 0`, use `DefaultTotalTimeout`.
  2. `idleTimeout := c.IdleTimeout`; if `<= 0`, use `DefaultIdleTimeout`.
  3. Create `totalCtx, totalCancel := context.WithTimeout(ctx, totalTimeout)` (`defer totalCancel()`).
  4. Create `reqCtx, reqCancel := context.WithCancel(totalCtx)` (`defer reqCancel()`).
  5. Track idle timeout atomically (`var idleFired atomic.Bool`).
  6. Use `timer := time.AfterFunc(idleTimeout, func() { idleFired.Store(true); reqCancel() })` (`defer timer.Stop()`).
  7. Clone/rebind request with `httpReq = httpReq.Clone(reqCtx)`.
  8. On every SSE line read from the stream (and immediately after receiving headers before scanning), reset the timer (`timer.Reset(idleTimeout)`).
  9. When returning an error caused by cancellation/deadline, distinguish clearly:
     - If `idleFired.Load()`: `fmt.Errorf("llm: idle timeout after %s waiting for stream chunk: %w", idleTimeout, err)`
     - Else if `errors.Is(totalCtx.Err(), context.DeadlineExceeded)`: `fmt.Errorf("llm: total timeout after %s: %w", totalTimeout, err)`
     - Else return wrapped parent/network error as-is.

Add `MaxThinkingTokens int ` + `` `json:"max_thinking_tokens,omitempty"` `` to `chatRequest`.
Set `Stream: c.Stream` and `MaxThinkingTokens: c.MaxThinkingTokens` (when `> 0`) in **both** `GenerateCreativePlan` and `CheckPromptQA`.
When `c.Stream` is `true`, set header `Accept: text/event-stream` on `httpReq`.

**SSE parsing & fallback in `doChat`:**
- Log **one** outbound I/O line via `logger.LogIO(ctx, logger.IOEvent{Source: source, Msg: msg, Target: "llm", ...})` per request, following `docs/LOGGING.md` (carry `source` and short plain-language `msg`; do **NOT** emit an `event` field; never log `Authorization`).
- On `c.client().Do(httpReq)` error: call `logger.LogIO` (preserving `Source: source`, `Msg: msg`, `Target: "llm"`) with `ElapsedMs`, `Input: body`, `Err`, and return classified error.
- On `resp.StatusCode != http.StatusOK`: read up to `1<<20` bytes, call `logger.LogIO` (preserving `Source: source`, `Msg: msg`, `Target: "llm"`) with `Status`, `ElapsedMs`, `Input: body`, `Output: raw`, and return `fmt.Errorf("llm: http %d: %s", resp.StatusCode, errorMessage(raw))`.
- Determine streaming response via `c.Stream && strings.Contains(strings.ToLower(resp.Header.Get("Content-Type")), "text/event-stream")`:
  - **Streaming path:**
    - Use `bufio.Scanner` with `scanner.Buffer(make([]byte, 64*1024), 1024*1024)`.
    - Track `chunks int`, `ttftMs int64` (set on first non-empty content or reasoning delta, `-1` or `0` if none), `finishReason string`, `contentBuf strings.Builder`, `reasoningChars int`.
    - For each line:
      - `timer.Reset(idleTimeout)`
      - Trim trailing `\r` and whitespace. Ignore empty lines and comment lines starting with `:`.
      - Only handle lines starting with `data:`. Strip `data:` prefix and trim whitespace.
      - If payload is `[DONE]`, stop loop cleanly.
      - Decode JSON chunk supporting:
        - `error: { message }` (OpenAI-style)
        - `status_code` + `message` (Deploy-style)
        - `choices[0].delta.content`
        - `choices[0].delta.reasoning_content` (DeepSeek) and `choices[0].delta.reasoning` (GLM)
        - `choices[0].finish_reason`
      - If chunk contains `error.message` or top-level `message` (with empty `choices`), call `logger.LogIO` (preserving `Source: source`, `Msg: msg`, `Target: "llm"`) with `Err` and return `fmt.Errorf("llm: %s", msg)`.
      - Accumulate `delta.content` into `contentBuf`; add `len(delta.reasoning_content) + len(delta.reasoning)` to `reasoningChars`; increment `chunks`; record `ttftMs` on first delta with content or reasoning; capture `finish_reason` when non-empty.
    - Check `scanner.Err()` (classify idle timeout vs total timeout vs scan error); if error, call `logger.LogIO` (preserving `Source: source`, `Msg: msg`, `Target: "llm"`) with summary output + `Err` and return it.
    - `elapsedMs := time.Since(startedAt).Milliseconds()`.
    - Build structured `output` JSON bytes:
      ```go
      map[string]any{
          "ttft_ms":         ttftMs,
          "chunks":          chunks,
          "reasoning_chars": reasoningChars,
          "content_chars":   len(content),
          "finish_reason":   finishReason,
          "content":         content,
      }
      ```
    - Call `logger.LogIO` once (preserving `Source: source`, `Msg: msg`, `Target: "llm"`) with `Status: resp.StatusCode`, `ElapsedMs: elapsedMs`, `Input: body`, `Output: summaryBytes`.
    - If `strings.TrimSpace(content) == ""` return `ErrInvalidOutput`.
    - Return `strings.TrimSpace(content), nil`.
  - **Non-streaming / JSON fallback path** (when `!c.Stream` OR server responds with `application/json` even when `Stream: true`):
    - Keep existing `io.LimitReader(resp.Body, 4<<20)` + `chatResponse` JSON decode + single `logger.LogIO` behavior, with the same `totalCtx`/`idleTimeout` classification on read errors.

> **Note:** Remember to call `logger.LogIO` with `Output` containing `summaryBytes` (or `raw` on non-stream) and **never** include API keys or `Authorization` headers.

### 3.2 `backend/internal/usecase/creative/service.go`

Add optional-interface setter methods following the existing pattern (`SetLLMReasoningEffort`, `SetLLMMaxCompletionTokens`):
- `SetLLMStream(enabled bool)` → checks `interface{ SetStream(bool) }`
- `SetLLMMaxThinkingTokens(n int)` → checks `interface{ SetMaxThinkingTokens(int) }`
- `SetLLMTimeouts(total, idle time.Duration)` → checks `interface{ SetTimeouts(time.Duration, time.Duration) }`

### 3.3 `backend/internal/adapter/statestore/provider_config.go`

Extend `ProviderConfig.LLM` and `providerConfigResponse.LLM`:
- `Stream string` (`json:"stream"`) — `"false"` / `"0"` disables streaming; empty keeps adapter default (`true`)
- `MaxThinkingTokens int` (from `json:"maxThinkingTokens"` string via `strconv.Atoi`, only when `> 0`)
- `TimeoutSeconds int` (from `json:"timeoutSeconds"` string via `strconv.Atoi`, only when `> 0`)
- `IdleTimeoutSeconds int` (from `json:"idleTimeoutSeconds"` string via `strconv.Atoi`, only when `> 0`)

### 3.4 `backend/cmd/api/main.go`

In `applyProviderConfig`:
- `setDefaultEnv("LLM_STREAM", cfg.LLM.Stream)`
- If `cfg.LLM.MaxThinkingTokens > 0`: `setDefaultEnv("LLM_MAX_THINKING_TOKENS", strconv.Itoa(cfg.LLM.MaxThinkingTokens))`
- If `cfg.LLM.TimeoutSeconds > 0`: `setDefaultEnv("LLM_TIMEOUT_SECONDS", strconv.Itoa(cfg.LLM.TimeoutSeconds))`
- If `cfg.LLM.IdleTimeoutSeconds > 0`: `setDefaultEnv("LLM_IDLE_TIMEOUT_SECONDS", strconv.Itoa(cfg.LLM.IdleTimeoutSeconds))`

When wiring `creativeService`:
- `LLM_STREAM`: if `"false"` or `"0"`, call `creativeService.SetLLMStream(false)` (if `"true"` or `"1"`, call `creativeService.SetLLMStream(true)`).
- `LLM_MAX_THINKING_TOKENS`: if valid int `> 0`, call `creativeService.SetLLMMaxThinkingTokens(n)`.
- `LLM_TIMEOUT_SECONDS` and `LLM_IDLE_TIMEOUT_SECONDS`: parse positive ints into `time.Duration` seconds and call `creativeService.SetLLMTimeouts(total, idle)`.

### 3.5 `worker/src/provider_config.js`

Expose the 4 new optional vars under `llm`:
```js
stream: env.LLM_STREAM || '',
maxThinkingTokens: env.LLM_MAX_THINKING_TOKENS || '',
timeoutSeconds: env.LLM_TIMEOUT_SECONDS || '',
idleTimeoutSeconds: env.LLM_IDLE_TIMEOUT_SECONDS || '',
```

### 3.6 `worker/wrangler.toml`

Add/configure under `[vars]` (keep existing `name`, `main`, `compatibility_date`, `[[d1_databases]]` untouched!):
```toml
LLM_MODEL = "deepseek-ai/deepseek-v4.1-flash-1214"
LLM_BASE_URL = "https://api-cdn.deploy.com/api/v1"
LLM_REASONING_EFFORT = "low"
LLM_MAX_COMPLETION_TOKENS = "4000"
LLM_MAX_THINKING_TOKENS = "2048"
LLM_FREQUENCY_PENALTY = "0.3"
LLM_PRESENCE_PENALTY = "0.2"
LLM_STREAM = "true"
LLM_TIMEOUT_SECONDS = "180"
LLM_IDLE_TIMEOUT_SECONDS = "45"
```

---

## 4. Tests Required

### 4.1 `backend/internal/adapter/llm/openai_compat_test.go`
- Update `TestOpenAICompatGenerateCreativePlan` (currently asserts `!gotBody.Stream`) to expect `gotBody.Stream == true`, `Accept: text/event-stream`, and respond with `Content-Type: text/event-stream` SSE chunks ending with `data: [DONE]`.
- Keep existing tests working (they return JSON without `text/event-stream`, so they also exercise the JSON fallback path!).
- Add focused tests:
  1. `TestOpenAICompatStreamDisabled` — `SetStream(false)` sends `stream: false` and decodes JSON response.
  2. `TestOpenAICompatStreamJSONFallback` — `Stream == true` (default) still succeeds when server responds with `application/json`.
  3. `TestOpenAICompatStreamReasoningAndContent` — SSE stream with `delta.reasoning_content` + `delta.reasoning` + multi-chunk `delta.content` + `finish_reason: "stop"` returns concatenated content cleanly.
  4. `TestOpenAICompatStreamIdleTimeout` — server sends headers + initial comment/chunk then stalls longer than `IdleTimeout`; verify error contains `"idle timeout"`.
  5. `TestOpenAICompatStreamChunkError` — SSE chunk containing OpenAI `error.message` or Deploy `status_code`+`message` fails with that message.
  6. `TestOpenAICompatStreamEmptyContent` — SSE stream with only reasoning / `[DONE]` returns `ErrInvalidOutput`.
  7. `TestOpenAICompatMaxThinkingTokens` — `SetMaxThinkingTokens(2048)` sends `"max_thinking_tokens":2048`; `0` omits it.

### 4.2 `worker/test/state.test.mjs`
- Import `handleProviderConfig` from `'../src/provider_config.js'`.
- Add test verifying `GET /provider-config` returns `llm.model`, `llm.stream`, `llm.maxThinkingTokens`, `llm.timeoutSeconds`, `llm.idleTimeoutSeconds` when present in `env` and enforces `X-State-Token` (`401` on invalid/missing token).

---

## 5. Acceptance Criteria

1. `OpenAICompatClient` defaults to `Stream: true`, `Client.Timeout: 0`, `TotalTimeout: 180s`, `IdleTimeout: 45s`.
2. Both `GenerateCreativePlan` and `CheckPromptQA` send `stream` and `max_thinking_tokens` (when `> 0`), consume SSE when `Content-Type: text/event-stream`, and fall back to JSON decode when `!Stream` or response is `application/json`.
3. Per-chunk idle timeout and overall total timeout produce distinct, readable errors; `timer.Stop()` and `cancel()` are always deferred (no goroutine/timer leaks).
4. Each LLM request emits **exactly one** `logger.LogIO` entry with `source` (`llm.(*OpenAICompatClient).GenerateCreativePlan` or `llm.(*OpenAICompatClient).CheckPromptQA`), human-readable `msg`, `target: "llm"`, no `event` field, and SSE `output` (`{ttft_ms, chunks, reasoning_chars, content_chars, finish_reason, content}`) — and **never** logs `Authorization` or API keys.
5. `worker/wrangler.toml` `[vars]` configures `deepseek-ai/deepseek-v4.1-flash-1214`, `api-cdn.deploy.com`, `low` reasoning effort, `max_completion_tokens = "4000"`, `max_thinking_tokens = "2048"`, anti-loop penalties, `LLM_STREAM = "true"`, `LLM_TIMEOUT_SECONDS = "180"`, `LLM_IDLE_TIMEOUT_SECONDS = "45"`.
6. Go → Frontend HTTP contract and `web/` are completely unchanged.
7. All mandatory verification commands pass with zero new dependencies.

---

## 6. Mandatory Verification Commands

```bash
cd backend && CGO_ENABLED=0 go test -count=1 ./... && go vet ./...
node --test worker/test/*.test.mjs
cd web && npm test && npm run typecheck && npm run build
git diff --stat web/package.json backend/go.mod
```

(Or run via `.vscode/tasks.json`, and store screenshots/logs if captured in `.agent-evidence/` per `docs/LOGGING.md`.)

---

## 7. Handoff Report

Write full report to `docs/handoffs/reports/TASK-014-report.md` with status `READY_FOR_TEST` (or `BLOCKED`), listing:
- Files modified/created
- Exact commands run and actual output
- Any risks or edge cases discovered

---

## 8. Post-QA Manual Steps (User only — do NOT run in Copilot)

1. Check local `.env` for any old `LLM_MODEL` (or `LLM_STREAM`, `LLM_BASE_URL`, `LLM_REASONING_EFFORT`) override — remember `cmd/api/main.go` gives local env vars precedence over `/provider-config`.
2. Deploy Worker config: `cd worker && npx wrangler deploy`.
3. Restart Backend (`make dev-backend` or VS Code task).
4. Trigger prompt generation and confirm in `.agent-evidence/backend-log.jsonl` (or `LOG_FILE`) that the line with `"source":"llm.(*OpenAICompatClient).GenerateCreativePlan"` and `"target":"llm"` (no `event` field) logs `"model":"deepseek-ai/deepseek-v4.1-flash-1214"`, `"stream":true`, `ttft_ms`, and `chunks`.

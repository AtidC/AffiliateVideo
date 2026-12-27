# TASK-014 Handoff Report — Backend SSE Streaming for `OpenAICompatClient` + Switch LLM to `deepseek-ai/deepseek-v4.1-flash-1214`

- **Task ID:** `TASK-014`
- **Status:** `DONE` (ผ่าน QA หลัง Fix Round 1 โดย Antigravity — 2026-12-26)
- **Date:** 2026-12-26
- **Task File:** `docs/handoffs/TASK-014.md`

---

## 1. Changed Files

### แก้ไข (Modified)

| ไฟล์ | สรุป |
|---|---|
| `backend/internal/adapter/llm/openai_compat.go` | เพิ่ม `DefaultTotalTimeout = 180s`, `DefaultIdleTimeout = 45s`; fields `Stream` (default `true`), `MaxThinkingTokens`, `TotalTimeout`, `IdleTimeout`; setters `SetStream`/`SetMaxThinkingTokens`/`SetTimeouts` (override เมื่อ `> 0` เท่านั้น); **`Client: &http.Client{}` (Timeout: 0)** — ย้าย timeout ไป enforce ต่อ call ใน `doChat` ผ่าน `totalCtx` (180s) + `reqCtx` + idle timer (`time.AfterFunc` reset ทุก SSE line และหลังได้ headers) พร้อม `defer timer.Stop()`/`defer cancel()` ครบ; แยก error: `"llm: idle timeout after 45s waiting for stream chunk"` vs `"llm: total timeout"`; `chatRequest` เพิ่ม `max_thinking_tokens,omitempty`; ทั้ง `GenerateCreativePlan` และ `CheckPromptQA` ส่ง `Stream`/`MaxThinkingTokens` + header `Accept: text/event-stream` เมื่อ stream เปิด; `doChat` แยกเป็น `consumeStream` (SSE: `bufio.Scanner` 64KB/1MB, รองรับ `error.message`, `status_code`+`message`, `delta.content`, `delta.reasoning_content`, `delta.reasoning`, `finish_reason`, `[DONE]`, comment `:` lines, TTFT/chunks/reasoning_chars แล้ว log io.call เดียวด้วย structured summary) และ `consumeJSON` (fallback เมื่อ `!Stream` หรือ Content-Type เป็น `application/json`) |
| `backend/internal/adapter/llm/openai_compat_test.go` | อัปเดต `TestOpenAICompatGenerateCreativePlan` (expect `Stream == true`, `Accept: text/event-stream`, mock ตอบ JSON → ครอบ fallback path); เพิ่ม 7 tests: `StreamDisabled`, `StreamJSONFallback`, `StreamReasoningAndContent`, `StreamIdleTimeout` (idle 200ms, stall 3s → error มี "idle timeout"), `StreamChunkError` (OpenAI + Deploy shapes), `StreamEmptyContent` (→ `ErrInvalidOutput`), `MaxThinkingTokens` (2048 ส่ง / 0 ไม่ส่ง) |
| `backend/internal/usecase/creative/service.go` | เพิ่ม `SetLLMStream`, `SetLLMMaxThinkingTokens`, `SetLLMTimeouts` (optional-interface pattern เดียวกับ setters เดิม) |
| `backend/internal/adapter/statestore/provider_config.go` | `ProviderConfig.LLM` + `providerConfigResponse.LLM` เพิ่ม `Stream` (string), `MaxThinkingTokens`, `TimeoutSeconds`, `IdleTimeoutSeconds` (parse จาก string เมื่อ `> 0`) |
| `backend/cmd/api/main.go` | `applyProviderConfig` ส่ง `LLM_STREAM`/`LLM_MAX_THINKING_TOKENS`/`LLM_TIMEOUT_SECONDS`/`LLM_IDLE_TIMEOUT_SECONDS` เข้า env (env เดิมมี precedence); wiring: `LLM_STREAM` (`"false"`/`"0"` → ปิด, อื่น ๆ → เปิด), thinking tokens, timeouts (วินาที → `time.Duration`) |
| `worker/src/provider_config.js` | expose `stream`, `maxThinkingTokens`, `timeoutSeconds`, `idleTimeoutSeconds` ใต้ `llm` |
| `worker/wrangler.toml` | `[vars]` เพิ่ม: `LLM_MODEL = "deepseek-ai/deepseek-v4.1-flash-1214"`, `LLM_BASE_URL = "https://api-cdn.deploy.com/api/v1"`, `LLM_REASONING_EFFORT = "low"`, `LLM_MAX_COMPLETION_TOKENS = "4000"`, `LLM_MAX_THINKING_TOKENS = "2048"`, `LLM_FREQUENCY_PENALTY = "0.3"`, `LLM_PRESENCE_PENALTY = "0.2"`, `LLM_STREAM = "true"`, `LLM_TIMEOUT_SECONDS = "180"`, `LLM_IDLE_TIMEOUT_SECONDS = "45"` (ไม่แตะ `name`/`main`/`compatibility_date`/`[[d1_databases]]`) |
| `worker/test/state.test.mjs` | เพิ่ม import `handleProviderConfig` + test: `GET /provider-config` คืน `llm.model/stream/maxThinkingTokens/timeoutSeconds/idleTimeoutSeconds` และ 401 เมื่อ token ผิด/ขาด |

### สร้างใหม่ (Create)

- `docs/handoffs/reports/TASK-014-report.md` (รายงานฉบับนี้)

---

## 2. Summary of Changes

- **SSE streaming เป็น default:** `OpenAICompatClient` ส่ง `stream: true` + `Accept: text/event-stream` แล้ว consume chunk-by-chunk — ไม่มี silent connection ยาว ๆ อีก; ถ้า server ตอบ `application/json` (หรือ `LLM_STREAM=false`) จะ fallback ไป JSON decode path เดิมได้ทันที
- **Timeout ใหม่ 2 ชั้นต่อ call:** total 180s + idle 45s (reset ทุก chunk) — `http.Client.Timeout` เป็น 0 เพื่อไม่ตัด stream ที่ยังไหลอยู่; error แยกชนิดอ่านง่าย
- **Telemetry:** `io.call` log ของ LLM มี `ttft_ms`, `chunks`, `reasoning_chars`, `content_chars`, `finish_reason`, `content` (SSE) — ใช้หา root cause ตอนช้า/วนลูปได้
- **Config ผ่าน Worker:** ค่า tuning ทั้งหมดอยู่ใน `wrangler.toml [vars]` และไหลผ่าน `/provider-config` → env → service setters (local `.env` ยัง override ได้ตามเดิม)
- **Go → Frontend contract ไม่เปลี่ยน:** ไม่แตะ `web/`, `extension/`, `app/`, `go.mod`, `go.sum`

## 3. Commands Executed & Actual Output

```text
$ cd backend && go build ./... && go vet ./...          → ผ่าน (ไม่มี output)
$ cd backend && CGO_ENABLED=0 go test -count=1 ./...    → ok ทุก 13 packages (รวม adapter/llm 3.1s)
$ node --test worker/test/*.test.mjs                    → tests 16, pass 16, fail 0
$ cd web && npm test                                    → Test Files 10 passed, Tests 81 passed
$ cd web && npm run typecheck                           → ผ่าน
$ cd web && npm run build                               → ✓ built in 595ms
$ git diff --stat web/package.json backend/go.mod       → (ว่าง — ไม่มี dependency เปลี่ยน)
$ gofmt -l (ไฟล์ที่แก้)                                  → สะอาด (drift ที่เหลือเป็นของเดิมในส่วนที่ไม่ได้แก้)
```

**Live smoke test** (backend จริง + .env ของเครื่อง, พอร์ต 8092/8093 — ล้าง process/ไฟล์ชั่วคราวแล้ว):

- `POST /v1/projects` → 201; `POST /v1/projects/{id}/creative-preview` → 500 (`internal_error`)
- Log เห็บ `io.call` จาก `llm.(*OpenAICompatClient).GenerateCreativePlan` ครบ: `stream:true` ใน payload, error `"llm: http 400: Bad Request"` ถูก classify และ log ถูกต้อง
- **สาเหตุ 400 ไม่ใช่จากโค้ดใหม่:** `.env` ของเครื่อง override `LLM_BASE_URL=https://api-sf1-cdn.deploy.com/api/v1` + `LLM_MODEL=zai-org/glm-5.3-flash` (env ชนะ provider-config ตาม spec) — endpoint/model นี้ตอบ 400 ทั้งกรณี `stream:true` **และ** `stream:false` (ทดสอบเทียบแล้ว) จึงเป็นปัญหาของ endpoint/model เดิมใน `.env` ไม่เกี่ยวกับ SSE

## 4. Acceptance Criteria Checklist

- [x] `Stream: true`, `Client.Timeout: 0`, `TotalTimeout: 180s`, `IdleTimeout: 45s` เป็น default
- [x] ทั้ง 2 method ส่ง `stream` + `max_thinking_tokens` (เมื่อ > 0), consume SSE เมื่อ `text/event-stream`, fallback JSON เมื่อ `!Stream` หรือ `application/json`
- [x] idle/total timeout error แยกชัด; `timer.Stop()` + `cancel()` deferred ครบ (ไม่มี goroutine/timer leak)
- [x] 1 `io.call` ต่อ request; ไม่ log `Authorization`/API keys (SSE summary ไม่มี headers)
- [x] `wrangler.toml [vars]` ครบตาม spec ข้อ 3.6
- [x] `web/` ไม่ถูกแตะ (81 tests + typecheck + build ผ่าน)
- [x] Verification commands ผ่านหมด ไม่มี dependency ใหม่

## 5. Risks / Edge Cases / Follow-ups

1. **`.env` ของเครื่องยัง override ด้วย endpoint/model เก่า** (`api-sf1-cdn.deploy.com` + `glm-5.3-flash`) ซึ่งตอบ 400 อยู่ในตอนนี้ — ตาม Post-QA Manual Steps ข้อ 1 ผู้ใช้ต้องลบ/แก้ `LLM_BASE_URL`/`LLM_MODEL` ใน `.env` ก่อน แล้ว deploy worker (`npx wrangler deploy`) แล้ว restart backend จึงจะได้ model ใหม่ + streaming จริง
2. **Deploy.com ไม่ได้ document `max_thinking_tokens`** (เหมือนกรณี `response_format`) — ถ้า provider reject ให้ตั้ง `LLM_MAX_THINKING_TOKENS` ออกจาก `[vars]` (โค้ด omit เมื่อ 0)
3. **SSE กับ proxy/CDN:** ถ้า provider ตอบ `text/event-stream` แต่ buffer ทั้งก้อน (ไม่ flush จริง) TTFT จะสูงแต่ยังทำงานได้ — ดูได้จาก `ttft_ms`/`chunks` ใน log
4. `consumeJSON` ใช้ `DefaultIdleTimeout` ในการ classify read error (JSON path ไม่มี idle timer ราย chunk) — พฤติกรรมเดิมคือ client timeout 90s ซึ่งถูกลบไปแล้ว ตอนนี้คุมด้วย total 180s
5. ไม่ได้รัน `wrangler deploy` (ตาม Out of Scope) — ค่าใหม่จะมีผลหลังผู้ใช้ deploy เอง

---

## 6. QA Fix Round 1 & Sign-off (Antigravity — 2026-12-26)

ตามที่ Product Owner อนุมัติให้ Antigravity ช่วยแก้ bug จาก Code Review โดยตรง แก้ครบทั้ง 3 จุดแล้ว:

### รายการแก้ไข
1. **`QA-BUG-1` (High) — Non-streaming & JSON fallback timeout isolation (`backend/internal/adapter/llm/openai_compat.go`):**
   - สร้าง `idleTimeout` timer เฉพาะเมื่อ `c.Stream == true` เท่านั้น (ไม่ตัด `LLM_STREAM=false` ก่อน `TotalTimeout`)
   - หยุด `timer.Stop()` ก่อนเข้า `consumeJSON` เพื่อให้ JSON fallback ใช้ `totalTimeout` เต็ม
   - ส่ง `totalTimeout` และ `idleTimeout` เข้า `classifyTimeout`, `consumeStream`, และ `consumeJSON` (ลบค่า hardcode `DefaultIdleTimeout`) และอัปเดต error message เป็น `"llm: total timeout after %s: %w"`
   - คำนวณ `classified` ครั้งเดียวใน `callErr != nil`
   - เพิ่ม tests ใน `openai_compat_test.go`: `TestOpenAICompatNonStreamingNotKilledByIdleTimeout` และ `TestOpenAICompatTotalTimeoutMessage`
2. **`QA-BUG-2` (Medium) — `TestOpenAICompatMaxThinkingTokens` ยิงผิด server (`backend/internal/adapter/llm/openai_compat_test.go`):**
   - ย้ายการสร้าง `srv2` ขึ้นก่อน `c2 := NewOpenAICompatClient("k", srv2.URL, "")`
   - อ่าน raw body ของ `srv2` แล้วยืนยัน `len(raw2) > 0` และ `!strings.Contains(string(raw2), "max_thinking_tokens")`
3. **`QA-BUG-3` (Low) — `ttftMs` overwrite + spec/logging alignment (`openai_compat.go`, `openai_compat_test.go`):**
   - ใช้ flag `gotFirstToken` แทนการเช็ก `ttftMs == 0` เพื่อกัน chunk ถัดไปเขียนทับกรณี chunk แรกมาใน `0ms`
   - อัปเดต comment บน `consumeStream` และ `streamSummary` จาก `io.call` เป็น `logger.LogIO` outbound I/O line ให้ตรงกับ `docs/LOGGING.md`
   - ปรับ `TestOpenAICompatGenerateCreativePlan` ให้ mock ตอบ `Content-Type: text/event-stream` + SSE chunks + `data: [DONE]`

### ผลรัน Verification หลังแก้ไข
```text
$ cd backend && CGO_ENABLED=0 go test -count=1 ./... && go vet ./...  → PASS (14 packages: cmd/api, adapter/llm, adapter/statestore, adapter/video, domain, platform/logger, pricing, server, usecase/*; go vet สะอาด)
$ node --test worker/test/*.test.mjs                                   → PASS (16/16)
$ cd web && npm test && npm run typecheck && npm run build             → PASS (10 files, 81/81 tests; built in 578ms)
$ git diff --stat web/package.json backend/go.mod                      → (ว่าง — ไม่มี dependency เปลี่ยน)
```
> หมายเหตุ: ลองรัน `go test -race -count=1 ./internal/adapter/llm/...` เพิ่มเติมแล้วติดข้อจำกัด linker/dyld ของ macOS (`dyld: missing LC_UUID load command`) ซึ่งเป็นปัญหา toolchain ของเครื่องนี้ ไม่ใช่ test failure หรือ race condition; คำสั่งมาตรฐานของ repo (`CGO_ENABLED=0 go test -count=1 ./... && go vet ./...`) ผ่าน 100%

**QA Verdict:** `DONE` (พร้อมให้ User ทำ Post-QA manual steps ใน `TASK-014.md` §8: ตรวจ/แก้ `.env`, `cd worker && npx wrangler deploy`, และ restart Backend)

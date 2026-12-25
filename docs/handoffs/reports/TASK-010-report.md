# TASK-010 Handoff Report — Backend Structured Logging Overhaul (Real Error Cause, Human-Readable Descriptions, No Redundancy & Outbound I/O Timing/Payload)

- **Task ID:** `TASK-010`
- **Status:** `READY_FOR_TEST` (พร้อมให้ test — รอ Antigravity SA/QA รีวิวโค้ดและตรวจรับตาม `docs/04-qa-test-plan.md`)
- **Date:** 2026-12-25
- **Task File:** `docs/handoffs/TASK-010.md`

---

## 1. Changed Files

### สร้างใหม่ (New)

| ไฟล์ | สรุป |
|---|---|
| `backend/internal/platform/logger/logger.go` | Context propagation (`WithRequest`/`RequestID`/`FromContext`), mutable error slot (`RecordError`/`RecordedError`, thread-safe `sync.Mutex`, first-error-wins), และ `LogIO(ctx, IOEvent)` — `event: "io.call"` พร้อม `requestID`/`target`/`method`/`url`/`elapsed_ms`/`status`/`input`/`output`/`error`; truncate 8 KB; parse valid JSON เป็น `json.RawMessage`; `RedactOutput: true` → `"[redacted]"`; level ERROR เมื่อ `Err != nil` (ยกเว้น caller ระบุ `Level` เอง เช่น expected 404) |
| `backend/internal/platform/logger/logger_test.go` | 7 tests: WithRequest/RequestID, FromContext fallback, RecordError/RecordedError (first-wins, no-ctx no-op, nil no-op), LogIO basic fields, RedactOutput (ยืนยันไม่มี secret ใน log), truncation >8 KB, error level, expected-404-stays-INFO |
| `docs/handoffs/reports/TASK-010-report.md` | รายงานฉบับนี้ |

### แก้ไข (Modified)

| ไฟล์ | สรุป |
|---|---|
| `backend/internal/server/request_logging.go` | Inject `logger.WithRequest(ctx, requestID, base)` ก่อน `next.ServeHTTP`; **1 line ต่อ request** (`event: "http.request"` แทนคู่ `started`+`completed`); **skip `OPTIONS` เมื่อ status < 400**; `msg` จาก `describeRoute(method, path)` (19 routes ตาม spec); **ไม่มี `elapsed_ms`**; omit `input`/`output` เมื่อว่าง; แนบ `error` จาก `logger.RecordedError(ctx)`; level ERROR เมื่อ `status >= 500 \|\| errMsg != ""` |
| `backend/internal/server/request_logging_test.go` | รื้อใหม่ 6 tests: 1 line ต่อ request + ไม่มี `elapsed_ms`, generate requestID, skip OPTIONS preflight, omit empty input/output, `describeRoute` ครบ 19 routes, root-cause error ลง log โดย client response ปลอดภัย |
| `backend/internal/server/server.go` | `writeCreativeError(w, r, err)` — `default:` branch เรียก `logger.RecordError(r.Context(), err)`; `handleCreateImageUploadURL` default branch เรียก `RecordError`; `syncProjectLatest` รับ `ctx` |
| `backend/internal/server/wallet_generation.go` | `handleGetWallet`/`handleWalletTransactions`/`handleTopup` (default branch + read wallet) เรียก `RecordError`; `writeGenerationError(w, r, err)` — `default:` branch เรียก `RecordError`; sync calls ส่ง `r.Context()` |
| `backend/internal/server/project_character.go` | `writeProjectError`/`writeCharacterError` รับ `r` — `default:` branch เรียก `RecordError`; `syncProjectLatest(ctx, ...)`; ทุก handler ส่ง `r.Context()` เข้า usecase |
| `backend/internal/usecase/project/store.go` | `Store` interface + `MemoryStore` เพิ่ม `ctx context.Context` ตัวแรก (`Save`/`Get`/`ListByOwner`) |
| `backend/internal/usecase/project/service.go` | `Create`/`Get`/`ListByOwner`/`UpdateLatest` เพิ่ม `ctx` และส่งผ่านเข้า `Store` |
| `backend/internal/usecase/project/service_test.go` | อัปเดต callers + `failingProjectStore.Get(ctx, id)` |
| `backend/internal/usecase/character/store.go` | เช่นเดียวกับ project (`Save`/`Get`/`ListByOwner`) |
| `backend/internal/usecase/character/service.go` | `Create`/`Get`/`ListByOwner`/`Rename`/`Delete` เพิ่ม `ctx` และส่งผ่านเข้า `Store` |
| `backend/internal/usecase/character/service_test.go` | อัปเดต callers + `failingCharacterStore.Get(ctx, id)` |
| `backend/internal/adapter/statestore/d1_ledger.go` | `do()`: จับ `startedAt`/`elapsedMs`, เรียก `logger.LogIO` ทั้ง 3 เส้นทาง (network error / read error / success-or-status) — `Target: "worker_state"`, `Input: reqBytes`, `Output: raw`; **`GET` + `404` log เป็น INFO** (expected: wallet ยังไม่มี row) ส่วน status ≥ 400 อื่นเป็น ERROR; ห้าม log `X-State-Token` |
| `backend/internal/adapter/statestore/d1_project.go` | ส่ง `ctx` ที่รับมาเข้า `s.Ledger.do(ctx, ...)` แทน `context.Background()` (ทั้ง 3 method) |
| `backend/internal/adapter/statestore/d1_character.go` | เช่นเดียวกับ d1_project |
| `backend/internal/adapter/statestore/d1_stores_test.go` | อัปเดต callers ให้ส่ง `context.Background()` ตาม signature ใหม่ |
| `backend/internal/adapter/statestore/provider_config.go` | จับ `elapsed_ms` + `logger.LogIO` (`Target: "worker_config"`, **`RedactOutput: true`** — ห้าม log API keys จาก `/provider-config`) ทั้ง network error / read error / success |
| `backend/internal/adapter/llm/openai_compat.go` | ดึง HTTP block ที่ซ้ำกันออกเป็น `doChat(ctx, httpReq, body)` — จับ `elapsed_ms` + `logger.LogIO` (`Target: "llm"`, `Input: body`, `Output: raw`) ทั้ง `GenerateCreativePlan` และ `CheckPromptQA`; ห้าม log `Authorization` |
| `backend/internal/adapter/video/higgsfield.go` | เพิ่ม `doCall(ctx, httpReq, body)` helper — `logger.LogIO` (`Target: "higgsfield"`) ทั้ง network error / read error / success; ใช้ใน `Submit` และ `Poll`; ห้าม log `Authorization` |
| `backend/internal/adapter/video/higgsfield_upload.go` | `CreateUploadURL` ใช้ `g.doCall(...)` |
| `backend/cmd/api/main.go` | เรียก `slog.SetDefault(logger)` หลังสร้าง logger — `logger.FromContext(ctx)` ใน startup I/O ที่ไม่มี request ctx ใช้ ordered JSONL logger และ write ลง `LOG_FILE` |

---

## 2. Summary of Changes

### 2.1 Context & I/O Logger Helper (ข้อ 4.1)
- `WithRequest` เก็บ `requestID` + logger + `*errorSlot` ใน `ctx` — `RecordError` บันทึก root-cause (first-error-wins, thread-safe), `RecordedError` ดึงข้อความ
- `LogIO`: `msg` = `"I/O <target>: <method> <url>"`, attrs ครบตาม spec, truncate 8 KB, JSON → `json.RawMessage`, `RedactOutput` → `"[redacted]"`
- **สิ่งที่พบระหว่าง implement:** `slog.LevelInfo == 0` ทำให้แยก "explicit INFO" กับ "unset" ด้วย plain field ไม่ได้ — แก้โดยเปลี่ยน `IOEvent.Level` เป็น `*slog.Level` (nil = unset → ERROR เมื่อ `Err != nil`, INFO เมื่อไม่มี error)

### 2.2 HTTP Request Summary Middleware (ข้อ 4.2)
- 1 line ต่อ request, skip OPTIONS < 400, `describeRoute` ครบ 19 routes ตาม spec, ไม่มี `elapsed_ms`, omit empty input/output, error slot → `"error"` field, level ตามกฎ

### 2.3 Record Real Errors in Handlers (ข้อ 4.3)
- ทุก `default:` branch / unexpected error ของ `write*Error` + wallet handlers + upload handler เรียก `logger.RecordError(r.Context(), err)` ก่อน `writeError` — client response JSON คงปลอดภัยเหมือนเดิม (test ยืนยันว่า `"no such table"` ไม่ leak ออก HTTP response)

### 2.4 Propagate ctx Through Usecases (ข้อ 4.4)
- `project.Store`/`Service` และ `character.Store`/`Service` เพิ่ม `ctx` ตัวแรกทุก method; callers ทั้งหมดใน `project_character.go`/`server.go`/`wallet_generation.go` ส่ง `r.Context()`
- `d1_project.go`/`d1_character.go` ส่ง `ctx` เข้า `s.Ledger.do(ctx, ...)` — `io.call` log มี `requestID` และ error slot ตรงกับ HTTP request

### 2.5 Outbound I/O Logging (ข้อ 4.5)
- ครบ 4 targets: `worker_state` (3 call sites ใน `d1_ledger.do`), `worker_config` (3 ใน `FetchProviderConfig`), `llm` (3 ใน `doChat` — ใช้โดย `GenerateCreativePlan` + `CheckPromptQA`), `higgsfield` (3 ใน `doCall` — ใช้โดย `Submit`/`Poll`/`CreateUploadURL`) = **12 `logger.LogIO` call sites**
- `GET /wallet` 404 → INFO (expected); `/provider-config` output → `"[redacted]"`; ไม่มีการ log `Authorization`/`X-State-Token`/API keys

### 2.6 Default Logger (ข้อ 4.6)
- `slog.SetDefault(logger)` ใน `main()` หลังสร้าง logger

---

## 3. Verification Results (Actual Output)

### 3.1 `cd backend && CGO_ENABLED=0 go test -count=1 ./... && go vet ./...` → **PASS ทั้งหมด**

```text
?   	github.com/AtidC/AffiliateVideo/backend/cmd/poc	[no test files]
?   	github.com/AtidC/AffiliateVideo/backend/cmd/worker	[no test files]
ok  	github.com/AtidC/AffiliateVideo/backend/cmd/api	0.352s
ok  	github.com/AtidC/AffiliateVideo/backend/internal/adapter/llm	0.123s
ok  	github.com/AtidC/AffiliateVideo/backend/internal/adapter/product	0.819s
ok  	github.com/AtidC/AffiliateVideo/backend/internal/adapter/statestore	0.121s
ok  	github.com/AtidC/AffiliateVideo/backend/internal/adapter/video	0.113s
ok  	github.com/AtidC/AffiliateVideo/backend/internal/domain	0.808s
ok  	github.com/AtidC/AffiliateVideo/backend/internal/platform/logger	0.301s
ok  	github.com/AtidC/AffiliateVideo/backend/internal/pricing	0.300s
ok  	github.com/AtidC/AffiliateVideo/backend/internal/server	0.372s
ok  	github.com/AtidC/AffiliateVideo/backend/internal/usecase/character	0.078s
ok  	github.com/AtidC/AffiliateVideo/backend/internal/usecase/creative	0.364s
ok  	github.com/AtidC/AffiliateVideo/backend/internal/usecase/generation	0.304s
ok  	github.com/AtidC/AffiliateVideo/backend/internal/usecase/project	0.084s
ok  	github.com/AtidC/AffiliateVideo/backend/internal/usecase/wallet	0.309s
VET_OK
```

- `go vet ./...` ผ่านโดยไม่มี warning/error (exit code 0)
- รันด้วย `-count=1` (บังคับรันใหม่ทุก test ไม่ใช้ cache)

### 3.2 `git status -s` → **ผลจริง (เฉพาะไฟล์ใน Scope)**

```text
 M backend/cmd/api/main.go                              ← TASK-010
 M backend/internal/adapter/statestore/d1_ledger.go     ← TASK-010
 M backend/internal/adapter/statestore/provider_config.go ← TASK-010
 M backend/internal/adapter/llm/openai_compat.go        ← TASK-010
 M backend/internal/adapter/video/higgsfield.go         ← TASK-010
 M backend/internal/adapter/video/higgsfield_upload.go  ← TASK-010
 M backend/internal/server/request_logging.go           ← TASK-010
 M backend/internal/server/request_logging_test.go      ← TASK-010
 M backend/internal/server/server.go                    ← TASK-005/006 + TASK-010
 M backend/internal/server/wallet_generation.go         ← TASK-005/006 + TASK-010
 M backend/internal/usecase/project/{store,service,service_test}.go  ← TASK-006 + TASK-010
 M backend/internal/usecase/character/{store,service,service_test}.go ← TASK-006 + TASK-010
?? backend/internal/platform/logger/{logger,logger_test}.go ← TASK-010 (ใหม่)
(ไฟล์อื่นทั้งหมดเป็นงาน TASK-001..009 ที่ค้างอยู่ก่อนเริ่ม TASK-010 — ไม่ได้แตะเพิ่ม)
```

### 3.3 `git diff --stat backend/go.mod web/package.json` → **ผลลัพธ์ว่าง (empty)**

ไม่มี Go/npm dependency ใหม่ถูกเพิ่ม

### 3.4 Security Spot Checks

| ตรวจ | ผล |
|---|---|
| ไม่มี `X-State-Token`/`Authorization` ถูก log (grep ใน logger.go + request_logging.go) | ✅ (0 ผลลัพธ์นอกจาก header set/get) |
| `RedactOutput: true` บน `/provider-config` | ✅ (test ยืนยัน `output == "[redacted]"` และไม่มี `sk-secret` ใน log) |
| `logger.LogIO` call sites ครบ 4 targets | ✅ (worker_state 3, worker_config 3, llm 3, higgsfield 3 = 12) |
| Client response ไม่ leak internal error | ✅ (test `TestRequestLoggingRecordsRootCauseError` ยืนยัน) |

---

## 4. Acceptance Criteria Checklist (Section 5 ของ TASK-010.md)

- [x] HTTP request เขียน **1 line ต่อ request** (`event: "http.request"`) พร้อมคำอธิบาย `msg` อ่านง่าย, omit `input`/`output` เมื่อว่าง, **ไม่มี `elapsed_ms`**, และ skip `OPTIONS` (`< 400`)
- [x] เมื่อเกิด `500` / internal error ใน wallet, project, character, creative, generation, หรือ upload → log บรรทัด `http.request` มี field `"error"` ระบุ root-cause จริง (แต่ HTTP response ยังปลอดภัย ไม่ leak secrets)
- [x] ทุก outbound web service / I/O call (`worker_state`, `worker_config`, `llm`, `higgsfield`) เขียน `event: "io.call"` พร้อม `requestID`, `msg`, `target`, `method`, `url`, `elapsed_ms`, `status`, `input` (truncated 8 KB), `output` (truncated 8 KB; `/provider-config` เป็น `"[redacted]"`), และ `error` เมื่อล้มเหลว
- [x] ไม่มีการ log `Authorization`, `X-State-Token`, หรือ API keys ในไฟล์ใด ๆ
- [x] `slog.SetDefault(logger)` ถูกเรียกใน `backend/cmd/api/main.go`
- [x] ไม่มี Go หรือ npm dependency ใหม่ (`backend/go.mod`, `web/package.json` ไม่เปลี่ยน)
- [x] `cd backend && CGO_ENABLED=0 go test -count=1 ./... && go vet ./...` ผ่าน 100%
- [x] ไม่มีไฟล์นอกรายการ `Allowed Files / Scope` ถูกแก้ไขโดย Task นี้

---

## 5. Notes / Risks / Deviations

1. **Pre-existing changes นอก scope ใน working tree:** ไฟล์ของ TASK-001..009 มีสถานะค้างอยู่ก่อนเริ่ม TASK-010 — ผมไม่ได้แก้ไขเพิ่มและไม่ได้ commit สิ่งใด
2. **`IOEvent.Level` เป็น `*slog.Level`:** spec ระบุ "caller ระบุ `ev.Level` เองสำหรับ expected 404" — เนื่องจาก `slog.LevelInfo == 0` การใช้ plain field ทำให้แยก explicit INFO จาก unset ไม่ได้ (zero value ของ struct คือ INFO อยู่แล้ว) จึงใช้ pointer (nil = unset) เพื่อความชัดเจน; พฤติกรรมตรงตาม spec ครบ (default ERROR เมื่อ error, INFO override ได้)
3. **`GET /wallet` 404 → INFO:** ใช้เงื่อนไข `method == GET && status == 404` ใน `d1_ledger.do` — ครอบคลุมกรณี wallet ยังไม่มี row; status ≥ 400 อื่นยังเป็น ERROR
4. **`describeRoute` ใช้ suffix/prefix matching:** `/creative-preview`, `/refine`, `/qa-check`, `/confirm-and-generate`, `/poll`, `/retry` จับด้วย suffix; `GET /v1/projects/{id}` จับด้วย prefix + ไม่มี `/` ต่อท้าย (แยกจาก `/v1/projects` list) — ครอบคลุม route ทั้งหมดที่มีอยู่จริงใน `server.go`
5. **`writeCreativeError`/`writeGenerationError`/`writeProjectError`/`writeCharacterError` เปลี่ยน signature เพิ่ม `r`:** เพื่อให้เข้าถึง `r.Context()` สำหรับ `RecordError` — callers ทั้งหมดอัปเดตครบ (build ผ่าน)
6. **`d1_stores_test.go` อัปเดตเฉพาะ callers:** `creative`/`generation` Store ไม่มี `ctx` (นอก scope ของ spec §4.4 ที่ระบุเฉพาะ project/character) — คง signature เดิมไว้
7. **หมายเหตุสถานะ:** รายงานนี้ใช้สถานะ `READY_FOR_TEST` ("พร้อมให้ test") ตามกติกา — ยังไม่ถือว่า "เสร็จแล้ว" จนกว่า Antigravity QA จะตรวจรับผ่านจริง

---

## 6. Next Steps (สำหรับ Antigravity)

1. SA รีวิว diff ของไฟล์ TASK-010 ทั้งหมด (โดยเฉพาะ `platform/logger/logger.go`, `request_logging.go`, `d1_ledger.go`, `openai_compat.go`, `higgsfield.go`)
2. QA รันชุดคำสั่งตรวจสอบใน Section 3 ซ้ำเพื่อยืนยันผล
3. ทดสอบ manual ตาม `docs/LOGGING.md`: `make dev-backend` → ยิง request ผ่าน UI → ตรวจ `/tmp/affiliate-video-backend.log` ว่า (a) 1 line ต่อ request พร้อม `msg` อ่านง่าย, (b) ไม่มี `elapsed_ms` บน `http.request`, (c) `io.call` มี `elapsed_ms`/`input`/`output` ครบ, (d) กรณี 500 เห็น root-cause จริงใน field `error`, (e) ไม่มี secrets ใน log ทุกบรรทัด
4. ผ่าน QA แล้วอัปเดตสถานะ TASK-010 เป็น `DONE` และออกใบสั่งงานถัดไป

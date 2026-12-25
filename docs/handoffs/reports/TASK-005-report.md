# TASK-005 Handoff Report — Phase 4A: Backend D1 Persistence, Reference Quota Invariant (1–49 / 50), Draft Auto-Approve, Ownership Guards & Layer 2 Critic LLM QA

- **Task ID:** `TASK-005`
- **Status:** `READY_FOR_TEST` (พร้อมให้ test — รอ Antigravity SA/QA รีวิวโค้ดและตรวจรับตาม `docs/04-qa-test-plan.md`)
- **Date:** 2026-12-25
- **Task File:** `docs/handoffs/TASK-005.md`
- **QA Fix Round 1:** แก้ครบ 4 จุดจาก Section 8 (QA-BUG-1 ถึง QA-BUG-4) — ดู Section 7 ด้านล่าง

---

## 1. Changed Files

### สร้างใหม่ (New)

| ไฟล์ | สรุป |
|---|---|
| `backend/internal/usecase/creative/store.go` | Interface `Store` (SavePlan/Plan/ApprovePlan/Components/ComponentHistory) + default `MemoryStore` (thread-safe, พฤติกรรมเหมือนเดิม 100%) |
| `backend/internal/usecase/generation/store.go` | `RunRecord` (Run/Scenes/Request/Outstanding/ReconciledActual) + Interface `Store` (Save/Update/Get/GetByKey) + default `MemoryStore` (thread-safe, idempotency key index) |
| `backend/internal/adapter/statestore/d1_creative.go` | `D1CreativeStore` implement `creative.Store` เรียก Worker `/state/plan`, `/state/plan/approve`, `/state/components`, `/state/component-history` ด้วย `X-State-Token` (reuse `D1Ledger.do` pattern) — 404 → `creative.ErrNotFound` |
| `backend/internal/adapter/statestore/d1_generation.go` | `D1GenerationStore` implement `generation.Store` เรียก Worker `/state/run`, `/state/run/update`, `/state/run/by-key` — 404 → `generation.ErrNotFound`, 409 → `ErrDuplicateKey` |
| `backend/internal/adapter/statestore/d1_stores_test.go` | `httptest.NewServer` fake Worker: save/get/approve/components/history ของ `D1CreativeStore` + save/update/get/getByKey/404 ของ `D1GenerationStore` |
| `docs/handoffs/reports/TASK-005-report.md` | รายงานฉบับนี้ |

### แก้ไข (Modified)

| ไฟล์ | สรุป |
|---|---|
| `worker/src/state.js` | `putRun` `ON CONFLICT(id) DO UPDATE` อัปเดตครบ: `estimate`, `reserved`, `actual`, `status`, `request_json`, `outstanding`, `reconciled`, `updated_at` |
| `worker/test/state.test.mjs` | เพิ่ม test `/state/run/update` ยืนยันอัปเดต `actual/reserved/estimate/outstanding/reconciled/status/request` และดึงกลับผ่าน `/state/run` ตรงกัน (18 tests รวม) |
| `backend/internal/domain/creative.go` | เพิ่ม `PromptQAIssue` (Severity/Category/Shot/Message/Suggestion) และ `PromptQAReport` (ProjectID/Revision/Status/Summary/Issues/CheckedAt/Cached) |
| `backend/internal/adapter/llm/client.go` | เพิ่ม `QACheckRequest` (ProductTitle/VideoPrompt/DurationSeconds/ReferenceCount) + optional interface `QAChecker` |
| `backend/internal/adapter/llm/prompt_templates.go` | เพิ่ม `qaSystemPrompt` + `buildQAUserPrompt` — ตรวจ object_count/continuity/physics/other, สั่งตอบ JSON ตาม `PromptQAReport`, ถือข้อความเป็น untrusted data |
| `backend/internal/adapter/llm/openai_compat.go` | Implement `CheckPromptQA(ctx, req)` บน `OpenAICompatClient` (`ErrNotConfigured` เมื่อไม่มี API key) |
| `backend/internal/adapter/llm/openai_compat_test.go` | เพิ่ม 2 tests: request/response parsing ของ `CheckPromptQA` + `ErrNotConfigured` |
| `backend/internal/usecase/creative/service.go` | Delegate อ่าน/เขียน plan/components ไป `Store` (คง `NewService` = MemoryStore, เพิ่ม `NewServiceWithStore`); เพิ่ม `CheckPromptQA(ctx, projectID, revision)` — revision 0 = latest, cache ตาม `(projectId, revision)`, `ErrQANotSupported` เมื่อ adapter ไม่รองรับ |
| `backend/internal/usecase/creative/service_test.go` | เพิ่ม 4 tests: restart persistence ผ่าน shared Store, `CheckPromptQA` parse + cache (`Cached: true`, ไม่ยิง LLM ซ้ำ), `ErrQANotSupported`, not-found |
| `backend/internal/usecase/generation/service.go` | เพิ่ม `NewServiceWithStore`; **runID collision-resistant** `run-<UnixNano>-<seq>`; **ADR-06 quota** (`validateReferenceQuota`: product 1–49, character ≤1, total ≤50) ก่อนจองเงิน; persist ผ่าน `Store` ทุกจังหวะ (create/submit/poll/retry/reconcile) |
| `backend/internal/usecase/generation/service_test.go` | เพิ่ม 3 tests: quota (0/50 product reject, 2 character reject, 49+1 allow), runID collision-resistant, persistence ข้าม restart (Get + GetByKey) |
| `backend/internal/adapter/video/higgsfield.go` | บังคับ ADR-06 quota เดียวกันใน `Submit` ก่อนยิง HTTP — คืน `ErrUnsupported` เมื่อเกินโควตาหรือไม่มีรูปสินค้า (ไม่มี T2V fallback) |
| `backend/internal/adapter/video/higgsfield_test.go` | เพิ่ม test reject `0 product`, `50 product`, `2 character` **โดยไม่ยิง network** + allow 1 และ 49+1 |
| `backend/internal/server/server.go` | เพิ่ม constructor `NewWithFullServices` (inject `generation.Service`); เพิ่ม route `POST /v1/projects/{id}/qa-check`; `GET /v1/projects/{id}/creative-plans/{revision}` รับ `"0"`/`"latest"`; บังคับ `X-User-ID` บน `POST /v1/uploads/image` |
| `backend/internal/server/wallet_generation.go` | `handleConfirmAndGenerate`: **draft auto-approve** (ADR-04) ก่อน reserve + submit; `handleGetRun`/`handlePollRun`/`handleRetryScene`: บังคับ `X-User-ID` (401) + ตรวจ `run.OwnerID == userID` (403 `forbidden`) |
| `backend/internal/server/wallet_generation_test.go` | อัปเดต `TestConfirmAndGenerateFlow` (draft auto-approve + already-approved + idempotent); เพิ่ม `TestRunOwnershipGuards` (401/403/owner-ok) และ `TestConfirmAndGenerateQuotaViolation` (50 product / 0 product / 2 character → 422) |
| `backend/internal/server/creative_test.go` | เพิ่ม `TestGetPlanLatestAndZero` (`latest` และ `0` คืน revision ล่าสุด) และ `TestQACheckEndpointCaches` (ครั้งที่ 2 คืน `cached: true`, LLM ถูกเรียกครั้งเดียว) |
| `backend/cmd/api/main.go` | เมื่อ `STATE_API_URL` + `STATE_TOKEN` ถูกตั้ง → สร้าง `D1CreativeStore` + `D1GenerationStore` → `creative.NewServiceWithStore` + `generation.NewServiceWithStore` → `server.NewWithFullServices` |

---

## 2. Summary of Changes

### 2.1 D1 Persistence ข้าม Restart (ADR-05)
- Worker `putRun` upsert ครบทุก field พร้อม test ยืนยัน
- `creative.Service` และ `generation.Service` มี `Store` interface + `MemoryStore` default — พฤติกรรมเดิมไม่เปลี่ยน (tests เดิมผ่านหมด)
- `D1CreativeStore`/`D1GenerationStore` แปล error ของ Worker API (`not_found` → `ErrNotFound`, `duplicate_key` → `ErrDuplicateKey`) และ wire ใน `main.go` เมื่อมี `STATE_API_URL`+`STATE_TOKEN`
- `runID` เป็น `run-<UnixNano>-<seq>` — ไม่ชนกันหลัง restart (test ยืนยัน 2 runs ติดกันได้ ID ต่างกัน)

### 2.2 ADR-06 Reference Quota Invariant
- บังคับ 2 ชั้น: `generation.Service.ConfirmAndGenerate` (ก่อนจองเงิน — reject ไม่หักเงิน) และ `HiggsfieldGenerator.Submit` (ก่อนยิง HTTP — reject โดยไม่ network)
- กฎ: `1 <= product_image <= 49`, `character_image <= 1`, `product + character <= 50`, ไม่มี T2V fallback

### 2.3 ADR-04 Draft Auto-Approve
- `POST /v1/projects/{id}/confirm-and-generate` รับแผน `draft` → approve อัตโนมัติ → reserve + submit ในคลิกเดียว; แผน `approved` ดำเนินการต่อได้ปกติ (test ครอบทั้ง 2 เส้นทาง + idempotent repeat)

### 2.4 Auth & Ownership Guards (QA-FIN-04)
- `X-User-ID` บังคับบน `POST /v1/uploads/image`, `GET /v1/generation-runs/{id}`, `POST .../poll`, `POST .../scenes/{sceneId}/retry` (ว่าง → 401 `unauthorized`)
- Cross-owner access → 403 `forbidden` (ตรวจ `run.OwnerID == userID` ก่อนดำเนินการทุก endpoint)

### 2.5 Layer 2 Critic LLM QA
- `POST /v1/projects/{id}/qa-check` (รับ `{ revision?: number }`, default 0 = latest) คืน `PromptQAReport`
- Cache ตาม `(projectId, revision)`: เรียกซ้ำคืนผลเดิม `Cached: true` โดยไม่ยิง LLM (test ยืนยัน `calls == 1`)
- Adapter ไม่รองรับ → `ErrQANotSupported`; ไม่มี API key → `ErrNotConfigured`

---

## 3. Verification Results (Actual Output)

### 3.1 `cd backend && CGO_ENABLED=0 go test ./... && go vet ./...` → **PASS ทั้งหมด** *(รันใหม่หลัง QA Fix Round 1)*

```text
ok  	github.com/AtidC/AffiliateVideo/backend/cmd/api	(cached)
ok  	github.com/AtidC/AffiliateVideo/backend/internal/adapter/llm	(cached)
ok  	github.com/AtidC/AffiliateVideo/backend/internal/adapter/product	(cached)
ok  	github.com/AtidC/AffiliateVideo/backend/internal/adapter/statestore	(cached)
ok  	github.com/AtidC/AffiliateVideo/backend/internal/adapter/video	(cached)
ok  	github.com/AtidC/AffiliateVideo/backend/internal/domain	(cached)
ok  	github.com/AtidC/AffiliateVideo/backend/internal/pricing	(cached)
ok  	github.com/AtidC/AffiliateVideo/backend/internal/server	(cached)
ok  	github.com/AtidC/AffiliateVideo/backend/internal/usecase/creative	(cached)
ok  	github.com/AtidC/AffiliateVideo/backend/internal/usecase/generation	(cached)
ok  	github.com/AtidC/AffiliateVideo/backend/internal/usecase/wallet	(cached)
VET_OK
```

- `go vet ./...` ผ่านโดยไม่มี warning/error (exit code 0)

### 3.2 `node --test worker/test/*.test.mjs` → **PASS ทั้งหมด (18/18)** *(รันใหม่หลัง QA Fix Round 1)*

```text
ℹ tests 18
ℹ pass 18
ℹ fail 0
```

### 3.3 `cd web && npm test && npm run typecheck && npm run build` → **PASS ทั้งหมด**

```text
 Test Files  8 passed (8)
      Tests  52 passed (52)
   Start at  15:57:57
   Duration  412ms

> affiliate-video-web@1.0.0 typecheck
> tsc --noEmit
(ไม่มี error)

> affiliate-video-web@1.0.0 build
✓ 84 modules transformed.
dist/index.html                   0.97 kB │ gzip:  0.49 kB
dist/assets/index-Qs9zpUbV.css   36.55 kB │ gzip:  6.72 kB
dist/assets/index-chpserWF.js   360.55 kB │ gzip: 110.03 kB
✓ built in 578ms
```

### 3.4 `git status -s` / `git diff --stat` → **ผลจริง**

```text
 M backend/cmd/api/main.go                              ← TASK-005
 M backend/internal/adapter/llm/client.go               ← TASK-005
 M backend/internal/adapter/llm/openai_compat.go        ← TASK-005
 M backend/internal/adapter/llm/openai_compat_test.go   ← TASK-005
 M backend/internal/adapter/llm/prompt_templates.go     ← TASK-005
 M backend/internal/adapter/video/higgsfield.go         ← TASK-005
 M backend/internal/adapter/video/higgsfield_test.go    ← TASK-005
 M backend/internal/domain/creative.go                  ← TASK-005
 M backend/internal/server/creative_test.go             ← TASK-005
 M backend/internal/server/server.go                    ← TASK-005
 M backend/internal/server/wallet_generation.go         ← TASK-005
 M backend/internal/server/wallet_generation_test.go    ← TASK-005
 M backend/internal/usecase/creative/service.go         ← TASK-005
 M backend/internal/usecase/creative/service_test.go    ← TASK-005
 M backend/internal/usecase/generation/service.go       ← TASK-005
 M backend/internal/usecase/generation/service_test.go  ← TASK-005
 M worker/src/state.js                                  ← TASK-001 + TASK-005
?? backend/internal/adapter/statestore/d1_creative.go   ← TASK-005 (ใหม่)
?? backend/internal/adapter/statestore/d1_generation.go ← TASK-005 (ใหม่)
?? backend/internal/adapter/statestore/d1_stores_test.go ← TASK-005 (ใหม่)
?? backend/internal/usecase/creative/store.go           ← TASK-005 (ใหม่)
?? backend/internal/usecase/generation/store.go         ← TASK-005 (ใหม่)
(ไฟล์อื่นทั้งหมดเป็นงาน TASK-001..004 ที่ค้างอยู่ก่อนเริ่ม TASK-005 — ไม่ได้แตะเพิ่ม)

 33 files changed, 2208 insertions(+), 888 deletions(-)
```

### 3.5 Dependency Manifest Check

```bash
git diff --stat backend/go.mod web/package.json
```

→ **ผลลัพธ์ว่าง (empty)** — ไม่มี npm/Go dependency ใหม่ถูกเพิ่ม

---

## 4. Acceptance Criteria Checklist (Section 5 ของ TASK-005.md)

- [x] `worker/src/state.js` (`putRun`) อัปเดต `estimate`, `reserved`, `actual`, `status`, `request_json`, `outstanding`, `reconciled`, `updated_at` ครบเมื่อ `ON CONFLICT(id)` พร้อม test ใน `worker/test/state.test.mjs`
- [x] `creative.Service` และ `generation.Service` รองรับ `Store` interface พร้อม `D1CreativeStore` / `D1GenerationStore` และ wire ใน `backend/cmd/api/main.go`
- [x] `runID` collision-resistant และ persistence ข้าม restart มี unit test รองรับ
- [x] ADR-06 quota (`1 <= product_image <= 49`, `character_image <= 1`, total `<= 50`) บังคับทั้งใน `generation.Service` และ `HiggsfieldGenerator` พร้อม test
- [x] ADR-04 draft auto-approve ทำงานใน `POST /v1/projects/{id}/confirm-and-generate` (รองรับทั้ง `draft` และ `approved`)
- [x] `X-User-ID` บังคับบน `/v1/uploads/image` และ run endpoints; cross-owner access คืน `403 forbidden`
- [x] `GET /v1/projects/{id}/creative-plans/latest` และ `0` ทำงานได้จริง
- [x] `POST /v1/projects/{id}/qa-check` (Layer 2 Critic QA) ทำงานได้จริงพร้อม cache ตาม `(projectId, revision)`
- [x] ไม่มี npm/Go dependency ใหม่ถูกเพิ่ม (`backend/go.mod`, `web/package.json` ไม่เปลี่ยน)
- [x] `cd backend && CGO_ENABLED=0 go test ./... && go vet ./...` ผ่าน 100%
- [x] `node --test worker/test/*.test.mjs` และ `cd web && npm test && npm run typecheck && npm run build` ผ่าน 100%
- [x] ไม่มีไฟล์นอกรายการ `Allowed Files / Scope` ถูกแก้ไขโดย Task นี้

---

## 7. QA Fix Round 1 (Section 8 ของ TASK-005.md — QA-BUG-1 ถึง QA-BUG-4)

แก้ครบทั้ง 4 จุดภายในไฟล์ Scope เดิมของ TASK-005 เท่านั้น:

### `QA-BUG-1` [P0 — `generation.Service` เขียนลง `Store` แต่ไม่เคยอ่านจาก `Store` หลัง restart + เงินค้างใน `reserved`] — **FIXED**
- เพิ่ม helper `loadState(runID)`: ตรวจ `s.runs[runID]` ก่อน ถ้าไม่พบเรียก `s.store.Get(runID)` (นอก lock) แล้ว hydrate เข้า `s.runs[runID]` + `s.byKey` — นำไปใช้ใน `Run`, `Scenes`, `Poll`, `RetryScene`
- `ConfirmAndGenerate`: เมื่อไม่พบ `req.IdempotencyKey` ใน `s.byKey` ตรวจ `s.store.GetByKey(...)` ก่อนเรียก `Reserve` — พบแล้ว hydrate และคืน `rec.Run` โดยไม่หักเงินซ้ำ
- หาก `s.persist(...)` ล้มเหลวหลัง `Reserve` สำเร็จ → เรียก `s.ledger.Release(...)` คืนเงิน + ลบ entry ออกจาก `s.runs`/`s.byKey`
- `TestGenerationPersistsAcrossRestart` รื้อใหม่ให้ทดสอบผ่าน public API ของ `second`: `second.Run(run.ID)`, `second.Scenes(run.ID)`, `second.ConfirmAndGenerate` ด้วย `IdempotencyKey` เดิมคืน `run.ID` เดิมโดย wallet ไม่เปลี่ยน, และ `second.Poll` บน run ที่ยัง `processing` ข้าม restart ได้จริง
- เพิ่ม `TestConfirmReleasesFundsWhenPersistFails` (failing store → wallet กลับเป็น 50000/0)

### `QA-BUG-2` [P0 — Query Parameter ไม่ได้ `url.QueryEscape` + `errorsAs` ไม่รองรับ wrapped error] — **FIXED**
- `d1_creative.go` / `d1_generation.go`: ใช้ `url.QueryEscape(...)` กับ `projectID`, `kind`, `runID`, `idempotencyKey` ทุกจุด
- เปลี่ยน `errorsAs` เป็น `errors.As` จาก standard library (รองรับ wrapped error) และลบ dead structs `planDTO` / `runRecordDTO`
- เพิ่ม `TestD1StoresEscapeSpecialCharacters`: projectID `p:a&b=1 c`, kind `concept:a&b=1`, idempotencyKey `key:a&b=1` round trip ผ่าน query string ได้ถูกต้อง

### `QA-BUG-3` [P1 — `handleConfirmAndGenerate` approve แผน `draft` ก่อนตรวจเงิน/โควตา] — **FIXED**
- ย้าย `s.creative.Approve(projectID)` ไปเรียก **หลัง** `ConfirmAndGenerate` สำเร็จเท่านั้น — 402/422 ทำให้แผนยังเป็น `draft` แก้ไขต่อได้
- หาก `plan.Status != "approved"` และ `req.PlanRevision > 0`: ตรวจเทียบกับ revision ล่าสุด (`s.creative.Plan(projectID, 0)`) — ไม่ตรงคืน `409 version_conflict` (ไม่ approve revision ผิดตัว)
- เพิ่ม `TestFailedConfirmKeepsDraftEditable`: 402 → แผนยัง `draft` + แก้ component ได้; 422 → แผนยัง `draft`; stale revision → 409 + แผนยัง `draft`

### `QA-BUG-4` [P1 — `writeCreativeError` ขาด `ErrQANotSupported` และ `handleQACheck` กลืน invalid JSON] — **FIXED**
- `writeCreativeError`: เพิ่ม `case errors.Is(err, creative.ErrQANotSupported): writeError(w, http.StatusNotImplemented, "qa_not_supported", "LLM adapter does not support prompt QA")`
- `handleQACheck`: ตรวจ decode error — อนุญาตเฉพาะ `err == nil || errors.Is(err, io.EOF)` กรณีอื่นคืน `400 invalid_request`
- เพิ่ม `TestQACheckNotSupportedReturns501` (501 + code `qa_not_supported`) และ `TestQACheckInvalidBodyReturns400` (400)

---

## 5. Notes / Risks / Deviations

1. **Pre-existing changes นอก scope ใน working tree:** ไฟล์ของ TASK-001..004 และ `.github/copilot-instructions.md`, `contracts/provider/higgsfield.md` มีสถานะค้างอยู่ก่อนเริ่ม TASK-005 — ผมไม่ได้แก้ไขเพิ่มและไม่ได้ commit สิ่งใด
2. **`TestConfirmAndGenerateFlow` ถูกอัปเดตตามที่ TASK-005 กำหนด:** เดิมคาดหวัง 422 เมื่อแผนยังเป็น draft — ตอนนี้ auto-approve ทำงานแล้ว test จึงตรวจ draft auto-approve + already-approved + idempotent repeat แทน (ไม่ใช่การลดความเข้มงวด แต่เปลี่ยนพฤติกรรมตาม ADR-04)
3. **`creative.Service` ไม่มี mutex ภายในอีกต่อไป:** การป้องกัน concurrency ย้ายไปที่ `Store` (`MemoryStore` มี mutex ของตัวเอง) — พฤติกรรม Refine/EditComponent ยังตรวจ version conflict ผ่าน Store เหมือนเดิม (tests เดิมผ่านทั้งหมด)
4. **`D1CreativeStore.SavePlan` ส่ง plan เป็น JSON object ตรง ๆ** (ไม่ใช่ `{planJson}` wrapper) เพื่อให้ `GET /state/plan` คืน domain plan ได้โดยตรง — ตรงกับพฤติกรรม Worker ที่เก็บ `plan_json` เป็น JSON ดิบ
5. **QA cache อยู่ในหน่วยความจำของ Service:** restart จะทำให้ cache หายและ QA ถูกเรียกใหม่ — ยังไม่ persist ลง D1 (spec กำหนด cache ตาม `(projectId, revision)` ในหน่วยความจำของ service ก็เพียงพอสำหรับ Phase 4A; การ persist cache เป็น follow-up ได้)
6. **`ReferenceCount` ที่ส่งเข้า QA:** ใช้ `len(plan.Product.Facts)` เป็น proxy ชั่วคราวเพราะ plan ไม่เก็บจำนวนรูปที่ผู้ใช้เลือกไว้ — จะแก้เป็นค่าจริงเมื่อ Projects API (TASK-006) เก็บ reference images ลง D1
7. **หมายเหตุสถานะ:** รายงานนี้ใช้สถานะ `READY_FOR_TEST` ("พร้อมให้ test") ตามกติกา — ยังไม่ถือว่า "เสร็จแล้ว" จนกว่า Antigravity QA จะตรวจรับผ่านจริง

---

## 8. Next Steps (สำหรับ Antigravity)

1. SA รีวิว diff ของไฟล์ TASK-005 ทั้งหมด (โดยเฉพาะ `store.go` ทั้งสอง, D1 adapters, `wallet_generation.go`, `main.go`) รวมถึง QA Fix Round 1 ใน Section 7
2. QA รันชุดคำสั่งตรวจสอบใน Section 3 ซ้ำเพื่อยืนยันผล
3. ทดสอบ integration กับ D1 จริง: ตั้ง `STATE_API_URL`+`STATE_TOKEN` แล้วรัน backend — สร้าง plan → restart backend → plan/run ยังอยู่ (รวม `Run`/`Scenes`/`Poll`/`RetryScene` และ idempotent repeat ไม่หักเงินซ้ำ); ตรวจ `confirm-and-generate` บนแผน draft (approve หลังสำเร็จเท่านั้น); ตรวจ 401/403 ด้วย user ต่างกัน; ตรวจ `qa-check` cache + 501/400; ตรวจ query params ที่มีอักขระพิเศษ
4. ผ่าน QA แล้วอัปเดตสถานะ TASK-005 เป็น `DONE` และออกใบสั่งงาน `TASK-006`

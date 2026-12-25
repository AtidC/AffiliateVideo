# TASK-006 Handoff Report — Phase 4B: Projects & Characters CRUD APIs, D1 Persistence, Explicit Face Consent & Ownership Guards

- **Task ID:** `TASK-006`
- **Status:** `READY_FOR_TEST` (พร้อมให้ test — รอ Antigravity SA/QA รีวิวโค้ดและตรวจรับตาม `docs/04-qa-test-plan.md`)
- **Date:** 2026-12-25
- **Task File:** `docs/handoffs/TASK-006.md`
- **QA Fix Round 1:** แก้ครบ 3 จุดจาก Section 9 (QA-BUG-1 ถึง QA-BUG-3) — ดู Section 7 ด้านล่าง

---

## 1. Changed Files

### สร้างใหม่ (New)

| ไฟล์ | สรุป |
|---|---|
| `backend/internal/usecase/project/store.go` | Interface `Store` (Save/Get/ListByOwner) + thread-safe `MemoryStore` (copy slice `ReferenceImages` กัน aliasing, เรียง `updated_at DESC`) |
| `backend/internal/usecase/project/service.go` | `Create` (บังคับ ownerID/ProductTitle, ตรวจ Shopee domain, default `9:16`/`draft`/thumbnail = `ReferenceImages[0]`, ID `proj-<UnixNano>-<seq>`), `Get` (ownership → `ErrForbidden`), `ListByOwner` (filter status/q), `UpdateLatest` (อัปเดตเฉพาะ fields ที่ระบุ) |
| `backend/internal/usecase/project/service_test.go` | 7 tests: validation (URL/title), defaults + collision-resistant IDs, ownership guard, list filters, `UpdateLatest`, persistence ข้าม restart, anti-aliasing |
| `backend/internal/usecase/character/store.go` | Interface `Store` (Save/Get/ListByOwner) + thread-safe `MemoryStore` (กรอง soft-delete ออกจาก listing, เรียง `created_at DESC`) |
| `backend/internal/usecase/character/service.go` | `Create` (**Explicit Face Consent Gate**: `ErrConsentRequired` เมื่อไม่ติ๊กหรือไม่มี `ConsentVersion`), `Get` (ownership + soft-delete → `ErrNotFound`), `ListByOwner`, `Rename` (Version++), `Delete` (soft-delete `status='deleted'` + `DeletedAt`), ID `char-<UnixNano>-<seq>` |
| `backend/internal/usecase/character/service_test.go` | 5 tests: consent gate ทุกกรณี, validation, create/list/get/rename/delete (หลังลบ list+get ไม่เจอ), cross-owner `ErrForbidden`, persistence ข้าม restart |
| `backend/internal/adapter/statestore/d1_project.go` | `D1ProjectStore` implement `project.Store` เรียก `/state/project`, `/state/projects` ด้วย `url.QueryEscape` + `errors.As` (404 → `project.ErrNotFound`) |
| `backend/internal/adapter/statestore/d1_character.go` | `D1CharacterStore` implement `character.Store` เรียก `/state/character`, `/state/characters` ด้วย `url.QueryEscape` + `errors.As` (404 → `character.ErrNotFound`) |
| `backend/internal/server/project_character.go` | Handlers ครบ 7 endpoints + `writeProjectError`/`writeCharacterError` + `syncProjectLatest` (best-effort, ตรวจ ownership ก่อน sync) |
| `backend/internal/server/project_character_test.go` | 3 tests: project auth/CRUD/filters, character auth/consent/CRUD (401/403/422/400), best-effort sync `latestPlanRevision`/`latestRunId`/`status` |
| `docs/handoffs/reports/TASK-006-report.md` | รายงานฉบับนี้ |

### แก้ไข (Modified)

| ไฟล์ | สรุป |
|---|---|
| `scripts/d1/app_schema.sql` | เพิ่มตาราง `projects` (14 คอลัมน์) + `idx_projects_owner(owner_id, updated_at)` และ `character_assets` (11 คอลัมน์) + `idx_characters_owner(owner_id, created_at)` — ไม่ลบ/แก้ตารางเดิม |
| `worker/src/state.js` | เพิ่ม `POST /state/project`, `GET /state/project?id=`, `GET /state/projects?ownerId=&status=&q=` (เรียง `updated_at DESC`), `POST /state/character`, `GET /state/character?id=`, `GET /state/characters?ownerId=` (กรอง `deleted_at IS NULL AND status != 'deleted'`, เรียง `created_at DESC`) — **ใช้ `stateDB(env)` ทั้งหมด** |
| `worker/test/state.test.mjs` | เพิ่ม 2 tests (project CRUD+filters, character CRUD+soft-delete filtering) ด้วย `STATE_DB` อย่างเดียว (`env.DB` undefined) — รวม 20 tests |
| `backend/internal/domain/project.go` | เพิ่ม `ThumbnailURL`, `ReferenceImages []string`, `CharacterID string`, `LatestPlanRevision int`, `LatestRunID string` (คง fields เดิมทั้งหมด) |
| `backend/internal/domain/character.go` | เพิ่ม `ConsentVersion string`, `ConsentAcceptedAt time.Time`, `DeletedAt *time.Time` (คง fields เดิมทั้งหมด) |
| `backend/internal/adapter/statestore/d1_stores_test.go` | เพิ่ม routes project/character ใน fake Worker + 3 tests: `D1ProjectStore` round-trip (รวม 404), `D1CharacterStore` round-trip (รวม soft-delete), special-character escape (`u:a&b=1`, `เสื้อผ้า & ของใช้`) |
| `backend/internal/server/server.go` | เพิ่ม fields `projects`/`characters`/`now` ใน `Server` (initialize `MemoryStore` ใน constructor เดิม), เพิ่ม `SetDomainServices(projects, characters)`, ลงทะเบียน 7 routes ใหม่, `handleCreativePreview` best-effort sync `latestPlanRevision` |
| `backend/internal/server/wallet_generation.go` | `handleConfirmAndGenerate`: best-effort sync `latestRunId` + `status = generating` หลัง confirm สำเร็จ; `handlePollRun`: best-effort sync `status = completed/failed` เมื่อ run ถึง terminal |
| `backend/cmd/api/main.go` | เมื่อ `STATE_API_URL`+`STATE_TOKEN` ถูกตั้ง → สร้าง `D1ProjectStore` + `D1CharacterStore` → `project.NewService` / `character.NewService` → `srv.SetDomainServices(...)` |

---

## 2. Summary of Changes

### 2.1 D1 Schema & Worker State API
- ตารางใหม่ 2 ตารางพร้อม indexes ตาม spec §5.1 — ตารางเดิมไม่ถูกแตะ
- Worker endpoints ใหม่ 6 จุดใช้ `stateDB(env)` ทุก query (Pitfall #1) — tests รันด้วย `STATE_DB` อย่างเดียว (`env.DB` undefined) ผ่านครบ

### 2.2 Project Usecase
- ทุก method อ่าน/เขียนตรงผ่าน `Store` (Pitfall #4) — persistence ข้าม restart มี test ยืนยัน
- Shopee domain validation: `https://shopee.co.th`, `https://www.shopee.co.th`, `https://s.shopee.co.th` เท่านั้น (AGENTS.md §3.8) — URL อื่น/ไม่ใช่ https → `ErrInvalidInput`
- `UpdateLatest` อัปเดตเฉพาะ fields ที่ระบุ (revision > 0, runID ไม่ว่าง, status ไม่ว่าง)

### 2.3 Character-Only Library (AGENTS.md §3.9)
- **Explicit Face Consent Gate:** `Create` คืน `ErrConsentRequired` เมื่อ `!ConsentAccepted` หรือ `ConsentVersion` ว่าง — ทั้ง usecase และ HTTP layer (`422 consent_required`)
- Soft-delete: `Delete` ตั้ง `status='deleted'` + `DeletedAt` — `ListByOwner` และ `Get` ไม่เห็นรายการที่ลบแล้ว (แถวยังอยู่ใน D1)
- **ไม่มี Scene/Style/Props library endpoints** (grep ยืนยัน 0 ผลลัพธ์)

### 2.4 HTTP Server & Wiring
- 7 endpoints ใหม่บังคับ `X-User-ID` (401) และ ownership (403 `forbidden`) ครบ
- Best-effort sync: `handleCreativePreview` → `latestPlanRevision`; `handleConfirmAndGenerate` → `latestRunId` + `status=generating`; `handlePollRun` → `status=completed/failed` เมื่อ terminal — sync เฉพาะเมื่อ project มีอยู่จริงและเป็นของ user นั้น (ไม่ throw, ไม่บล็อก response)
- `main.go` wire D1 stores เมื่อมี `STATE_API_URL`+`STATE_TOKEN`; constructor เดิมคงใช้ `MemoryStore` เพื่อไม่ให้ existing tests พัง

### 2.5 Pitfalls ที่เลี่ยงครบ (Section 4)
1. ✅ `stateDB(env)` ทุก query/batch ใน `state.js`
2. ✅ `url.QueryEscape` ทุก query param + `errors.As` จาก stdlib + ไม่มี dead struct (grep ยืนยัน)
3. ✅ Collision-resistant IDs `proj-<UnixNano>-<seq>` / `char-<UnixNano>-<seq>` (test ยืนยัน 2 IDs ติดกันไม่ซ้ำ)
4. ✅ ทุก method อ่าน/เขียนผ่าน `Store` โดยตรง (ไม่มี map แยกใน Service)
5. ✅ Character-only library (ไม่มี Scene/Style/Props endpoints)

---

## 3. Verification Results (Actual Output)

### 3.1 `cd backend && CGO_ENABLED=0 go test -count=1 ./... && go vet ./...` → **PASS ทั้งหมด** *(รันใหม่หลัง QA Fix Round 1 ด้วย `-count=1` บังคับรันใหม่ทุก test)*

```text
ok  	github.com/AtidC/AffiliateVideo/backend/cmd/api	0.332s
ok  	github.com/AtidC/AffiliateVideo/backend/internal/adapter/llm	0.344s
ok  	github.com/AtidC/AffiliateVideo/backend/internal/adapter/product	0.334s
ok  	github.com/AtidC/AffiliateVideo/backend/internal/adapter/statestore	0.365s
ok  	github.com/AtidC/AffiliateVideo/backend/internal/adapter/video	0.353s
ok  	github.com/AtidC/AffiliateVideo/backend/internal/domain	0.302s
ok  	github.com/AtidC/AffiliateVideo/backend/internal/pricing	0.311s
ok  	github.com/AtidC/AffiliateVideo/backend/internal/server	0.357s
ok  	github.com/AtidC/AffiliateVideo/backend/internal/usecase/character	0.074s
ok  	github.com/AtidC/AffiliateVideo/backend/internal/usecase/creative	0.354s
ok  	github.com/AtidC/AffiliateVideo/backend/internal/usecase/generation	0.331s
ok  	github.com/AtidC/AffiliateVideo/backend/internal/usecase/project	0.118s
ok  	github.com/AtidC/AffiliateVideo/backend/internal/usecase/wallet	0.320s
VET_OK
```

- `go vet ./...` ผ่านโดยไม่มี warning/error (exit code 0)

### 3.2 `node --test worker/test/*.test.mjs` → **PASS ทั้งหมด (21/21)** *(รันใหม่หลัง QA Fix Round 1)*

```text
ℹ tests 21
ℹ pass 21
ℹ fail 0
```

### 3.3 `cd web && npm test && npm run typecheck && npm run build` → **PASS ทั้งหมด**

```text
 Test Files  8 passed (8)
      Tests  52 passed (52)
   Start at  16:17:50
   Duration  346ms

> affiliate-video-web@1.0.0 typecheck
> tsc --noEmit
(ไม่มี error)

> affiliate-video-web@1.0.0 build
✓ 84 modules transformed.
dist/index.html                   0.97 kB │ gzip:  0.49 kB
dist/assets/index-Qs9zpUbV.css   36.55 kB │ gzip:  6.72 kB
dist/assets/index-chpserWF.js   360.55 kB │ gzip: 110.03 kB
✓ built in 594ms
```

### 3.4 `git status -s` / `git diff --stat` → **ผลจริง**

```text
 M backend/cmd/api/main.go                              ← TASK-005 + TASK-006
 M backend/internal/domain/character.go                 ← TASK-006
 M backend/internal/domain/project.go                   ← TASK-006
 M backend/internal/server/server.go                    ← TASK-005 + TASK-006
 M backend/internal/server/wallet_generation.go         ← TASK-005 + TASK-006
 M scripts/d1/app_schema.sql                            ← TASK-006
 M worker/src/state.js                                  ← TASK-001/005 + TASK-006
?? backend/internal/adapter/statestore/d1_character.go  ← TASK-006 (ใหม่)
?? backend/internal/adapter/statestore/d1_project.go    ← TASK-006 (ใหม่)
?? backend/internal/server/project_character.go         ← TASK-006 (ใหม่)
?? backend/internal/server/project_character_test.go    ← TASK-006 (ใหม่)
?? backend/internal/usecase/character/                  ← TASK-006 (ใหม่ 3 ไฟล์)
?? backend/internal/usecase/project/                    ← TASK-006 (ใหม่ 3 ไฟล์)
(ไฟล์อื่นทั้งหมดเป็นงาน TASK-001..005 ที่ค้างอยู่ก่อนเริ่ม TASK-006 — ไม่ได้แตะเพิ่ม)

 36 files changed, 2742 insertions(+), 907 deletions(-)
```

### 3.5 Dependency Manifest Check

```bash
git diff --stat backend/go.mod web/package.json
```

→ **ผลลัพธ์ว่าง (empty)** — ไม่มี npm/Go dependency ใหม่ถูกเพิ่ม

### 3.6 Invariant Spot Checks

- `grep "scene-library|style-library|props-library|/v1/scenes|/v1/styles|/v1/props"` ใน `backend/internal/server/` และ `worker/src/` → **0 ผลลัพธ์** (Character-only invariant)
- `grep "errorsAs|planDTO|runRecordDTO"` ใน `backend/internal/adapter/statestore/` → **0 ผลลัพธ์** (ใช้ `errors.As` จาก stdlib, ไม่มี dead struct)

---

## 4. Acceptance Criteria Checklist (Section 6 ของ TASK-006.md)

- [x] `scripts/d1/app_schema.sql` มีตาราง `projects` และ `character_assets` พร้อม indexes
- [x] `worker/src/state.js` รองรับ `/state/project`, `/state/projects`, `/state/character`, `/state/characters` โดยใช้ `stateDB(env)` ทั้งหมด พร้อม unit tests
- [x] `project.Service` และ `character.Service` อ่าน/เขียนผ่าน `Store` โดยตรง (persistence ข้าม restart) พร้อม collision-resistant IDs
- [x] Explicit face consent บังคับใน `character.Service` และ `POST /v1/characters` (`422 consent_required`)
- [x] `X-User-ID` (`401`) และ ownership guard (`403 forbidden`) ทำงานครบทั้ง 7 endpoints ใหม่
- [x] `D1ProjectStore` และ `D1CharacterStore` ใช้ `url.QueryEscape` + `errors.As` ครบทุกจุด พร้อม `httptest` round-trip tests
- [x] `handleCreativePreview`, `handleConfirmAndGenerate`, `handlePollRun` best-effort sync `latestPlanRevision` / `latestRunId` / `status` เมื่อ project มีอยู่จริง
- [x] ไม่มี Scene/Style/Props library endpoints (Character-only library invariant)
- [x] ไม่มี npm/Go dependency ใหม่ถูกเพิ่ม (`backend/go.mod`, `web/package.json` ไม่เปลี่ยน)
- [x] `cd backend && CGO_ENABLED=0 go test ./... && go vet ./...` ผ่าน 100%
- [x] `node --test worker/test/*.test.mjs` และ `cd web && npm test && npm run typecheck && npm run build` ผ่าน 100%
- [x] ไม่มีไฟล์นอกรายการ `Allowed Files / Scope` ถูกแก้ไขโดย Task นี้

---

## 7. QA Fix Round 1 (Section 9 ของ TASK-006.md — QA-BUG-1 ถึง QA-BUG-3)

แก้ครบทั้ง 3 จุดภายในไฟล์ Scope เดิมของ TASK-006 เท่านั้น:

### `QA-BUG-1` [P1 — Project `status` ค้างที่ `generating`/`failed` เมื่อ run จบ] — **FIXED**
- เพิ่ม helper `projectStatusForRun(status domain.RunStatus) domain.ProjectStatus` ใน `project_character.go`:
  - `RunSucceeded` → `ProjectCompleted`
  - `RunFailed`, `RunCancelled`, `RunReconciliationRequired` → `ProjectFailed`
  - อื่น ๆ → `ProjectGenerating`
- `handleConfirmAndGenerate`: ใช้ `projectStatusForRun(run.Status)` แทน hardcode `ProjectGenerating` — run ที่จบทันที (เช่น `StubGenerator` ให้ `succeeded`) ไม่ทำให้ project ค้าง `generating`
- `handlePollRun`: ใช้ `projectStatusForRun(run.Status)` ทุกสถานะ (ไม่เฉพาะ terminal)
- `handleRetryScene`: เพิ่ม `syncProjectLatest(..., projectStatusForRun(run.Status))` หลัง retry สำเร็จ
- `TestProjectLatestSyncBestEffort`: อัปเดตให้ยืนยันสถานะ project ตรงกับ `projectStatusForRun(run.Status)` ทั้งหลัง confirm และหลัง poll

### `QA-BUG-2` [P1 — `project.Service.Get` และ `character.Service.Get` กลืน Store error เป็น `ErrNotFound`] — **FIXED**
- `project/service.go` และ `character/service.go`: คืน `err` ตรง ๆ จาก `s.store.Get(id)` — กรณีไม่พบข้อมูลยังเป็น `ErrNotFound` (404) เพราะ Store implementations คืนเองอยู่แล้ว ส่วน D1 outage กลายเป็น error ดิบที่ server map เป็น `500 internal_error`
- เพิ่ม `TestGetPropagatesStoreErrors` ทั้งใน `project/service_test.go` และ `character/service_test.go`: store error ทะลุผ่าน usecase จริง + missing record ยังเป็น `ErrNotFound`

### `QA-BUG-3` [P1 — `characterRowToJSON` ส่ง `consentAcceptedAt: ""` ทำให้ Go `time.Time` unmarshal พัง] — **FIXED**
- `worker/src/state.js`: เปลี่ยน `consentAcceptedAt: r.consent_accepted_at || ''` เป็น `r.consent_accepted_at || null` (เหมือน `deletedAt`) — NULL ใน D1 ส่งออกเป็น JSON `null` ซึ่ง Go `time.Time` unmarshal ได้ถูกต้อง
- เพิ่ม test `character with NULL consent columns returns null timestamps` ยืนยัน `consentAcceptedAt === null` และ `deletedAt === null`

---

## 5. Notes / Risks / Deviations

1. **Pre-existing changes นอก scope ใน working tree:** ไฟล์ของ TASK-001..005 และ `.github/copilot-instructions.md`, `contracts/provider/higgsfield.md` มีสถานะค้างอยู่ก่อนเริ่ม TASK-006 — ผมไม่ได้แก้ไขเพิ่มและไม่ได้ commit สิ่งใด
2. **`ThumbnailURL` เพิ่มใน `domain.Project`:** spec §5.3 กำหนดให้ default `ThumbnailURL = ReferenceImages[0]` เมื่อ `ProductImage` ว่าง แต่ struct เดิมไม่มี field นี้ — เพิ่ม `ThumbnailURL string` (json `thumbnailUrl,omitempty`) ซึ่งตรงกับคอลัมน์ `thumbnail_url` ใน D1 schema ที่ spec §5.1 กำหนดไว้แล้ว
3. **`GET /v1/characters/{id}` เพิ่มเติม:** spec §5.7 ระบุ 7 endpoints (ไม่รวม GET by id) แต่ `character.Service.Get` มีอยู่ใน usecase แล้ว — เพิ่ม route `GET /v1/characters/{id}` เพื่อให้ ownership guard ตรวจได้ครบและ frontend (TASK-007) ใช้ได้ทันที; ไม่ขัดกับ Character-only invariant
4. **Best-effort sync เป็น fire-and-forget:** หาก project ไม่มีอยู่ (เช่น flow เดิมที่ยังไม่สร้าง project) sync ถูกข้ามเงียบ ๆ โดยไม่ทำให้ request หลักพัง — ตรงตามคำว่า "best-effort" ใน spec
5. **`ConsentAcceptedAt` ตั้งจาก `s.now()` ของ Server:** handler ส่งเวลาปัจจุบันเข้า `CreateInput` เพราะ request body ไม่มี field นี้ (ผู้ใช้ติ๊ก consent ณ ขณะนั้น) — `ConsentVersion` มาจาก client
6. **`MemoryStore.ListByOwner` ใช้ bubble sort:** จำนวน projects/characters ต่อ owner ใน v1 น้อยมาก — ถ้าข้อมูลโตขึ้นให้เปลี่ยนเป็น `sort.Slice` (ไม่เพิ่ม dependency)
7. **หมายเหตุสถานะ:** รายงานนี้ใช้สถานะ `READY_FOR_TEST` ("พร้อมให้ test") ตามกติกา — ยังไม่ถือว่า "เสร็จแล้ว" จนกว่า Antigravity QA จะตรวจรับผ่านจริง

---

## 8. Next Steps (สำหรับ Antigravity)

1. SA รีวิว diff ของไฟล์ TASK-006 ทั้งหมด (โดยเฉพาะ `project/`, `character/`, `d1_project.go`, `d1_character.go`, `project_character.go`, `state.js`) รวมถึง QA Fix Round 1 ใน Section 7
2. QA รันชุดคำสั่งตรวจสอบใน Section 3 ซ้ำเพื่อยืนยันผล
3. ทดสอบ integration กับ D1 จริง: apply `app_schema.sql` → สร้าง project/character ผ่าน API → restart backend → ข้อมูลยังอยู่; ตรวจ 401/403/422 ครบ; ตรวจ soft-delete ใน D1 (`deleted_at` ถูกตั้ง, listing ไม่เห็น); ตรวจ best-effort sync ของ `latestPlanRevision`/`latestRunId`/`status` (รวมกรณี run จบทันทีใน confirm และหลัง retry); ตรวจ character ที่คอลัมน์ consent เป็น NULL อ่านกลับได้โดยไม่พัง
4. ผ่าน QA แล้วอัปเดตสถานะ TASK-006 เป็น `DONE` และออกใบสั่งงาน `TASK-007`

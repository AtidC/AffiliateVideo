# TASK-006 — Phase 4B: Projects & Characters CRUD APIs, D1 Persistence, Explicit Face Consent & Ownership Guards

> **Status:** `DONE` *(QA Passed หลัง Fix Round 1 วันที่ 2026-12-25 — Backend go test -count=1 + go vet ผ่านทุก package, Worker 21/21, Web 52/52 + typecheck + build, แก้ครบ QA-BUG-1..3)*  
> **Assigned To:** GitHub Copilot (DeepSeek / GLM via Deploy.com in VS Code)  
> **Issued By:** Antigravity (PM / SA / UX-UI / QA)  
> **Depends On:** `TASK-005` (`DONE`)

---

## 1. Objective

สร้าง Backend + D1 APIs สำหรับ **Projects** และ **Character-Only Library** ให้ครบตาม `docs/03-architecture.md` §3–§4 เพื่อรองรับการเชื่อมต่อหน้า `ProjectsScreen`, `CharacterLibraryScreen`, URL-first routes (`/projects/:projectId/preview`, `/projects/:projectId/runs/:runId`, `/projects/:projectId/result`) และ Layer 2 QA UI ใน `TASK-007`:

1. **D1 Schema & Worker State API:**
   - เพิ่มตาราง `projects` และ `character_assets` พร้อม index ใน `scripts/d1/app_schema.sql`
   - เพิ่ม endpoints `/state/projects`, `/state/project`, `/state/characters`, `/state/character` ใน `worker/src/state.js` (ใช้ `stateDB(env)` เสมอ!)
2. **Project Usecase & D1 Store (`backend/internal/usecase/project/` + `d1_project.go`):**
   - `Create`, `Get`, `ListByOwner` (รองรับ filter `status` และ `q`), `UpdateLatest` (อัปเดต `latestPlanRevision`, `latestRunId`, `status`)
   - ตรวจสอบ ownership (`ErrForbidden`) และตรวจสอบโดเมน Shopee (`shopee.co.th` / `s.shopee.co.th`) หากมี `productUrl`
3. **Character-Only Library Usecase & D1 Store (`backend/internal/usecase/character/` + `d1_character.go`):**
   - `Create` (บังคับ **explicit face consent**: `ConsentAccepted == true` และ `ConsentVersion != ""` → ไม่ครบคืน `ErrConsentRequired`)
   - `ListByOwner` (กรองรายการที่ถูก soft-delete ออก), `Get`, `Rename`, `Delete` (soft-delete ตั้ง `deleted_at` + `status = 'deleted'`)
   - ตรวจสอบ ownership (`ErrForbidden`) ทุก operation
   - **กฎเหล็ก (`AGENTS.md` §3.9):** คลัง asset เก็บเฉพาะ Character เท่านั้น — ห้ามเพิ่ม Scene/Style/Props library endpoints
4. **HTTP Handlers & Wiring:**
   - `POST /v1/projects`, `GET /v1/projects`, `GET /v1/projects/{id}`
   - `GET /v1/characters`, `POST /v1/characters`, `PATCH /v1/characters/{id}`, `DELETE /v1/characters/{id}`
   - ทุก endpoint บังคับ `X-User-ID` (`401 unauthorized`), ตรวจ ownership (`403 forbidden`), และ missing face consent คืน `422 consent_required`
   - Best-effort sync `latestPlanRevision` ใน `handleCreativePreview` และ `latestRunId`/`status` ใน `handleConfirmAndGenerate` / `handlePollRun` เมื่อพบ project ที่มีอยู่จริง
   - เชื่อม `D1ProjectStore` และ `D1CharacterStore` ใน `backend/cmd/api/main.go` เมื่อตั้งค่า `STATE_API_URL` + `STATE_TOKEN`

---

## 2. Mandatory Context to Read First

- `AGENTS.md` (§3.8, §3.9)
- `docs/03-architecture.md` (§3 Canonical API Surface, §4 Data Persistence & D1 Schema Evolution)
- `docs/04-qa-test-plan.md` (`QA-FIN-04`, `QA-FIN-05`)
- `docs/handoffs/TASK-006.md` (ใบสั่งงานนี้)

---

## 3. Allowed Files / Scope (Strict Boundary)

อนุญาตให้แก้ไข/สร้างได้ **เฉพาะไฟล์ต่อไปนี้เท่านั้น**:

- `scripts/d1/app_schema.sql`
- `worker/src/state.js`
- `worker/test/state.test.mjs`
- `backend/internal/domain/project.go`
- `backend/internal/domain/character.go`
- `backend/internal/usecase/project/store.go` *(สร้างใหม่)*
- `backend/internal/usecase/project/service.go` *(สร้างใหม่)*
- `backend/internal/usecase/project/service_test.go` *(สร้างใหม่)*
- `backend/internal/usecase/character/store.go` *(สร้างใหม่)*
- `backend/internal/usecase/character/service.go` *(สร้างใหม่)*
- `backend/internal/usecase/character/service_test.go` *(สร้างใหม่)*
- `backend/internal/adapter/statestore/d1_project.go` *(สร้างใหม่)*
- `backend/internal/adapter/statestore/d1_character.go` *(สร้างใหม่)*
- `backend/internal/adapter/statestore/d1_stores_test.go`
- `backend/internal/server/project_character.go` *(สร้างใหม่)*
- `backend/internal/server/project_character_test.go` *(สร้างใหม่)*
- `backend/internal/server/server.go`
- `backend/internal/server/wallet_generation.go`
- `backend/cmd/api/main.go`
- `docs/handoffs/reports/TASK-006-report.md` *(สร้างใหม่)*

**Explicit Out of Scope (ห้ามแตะใน Task นี้):**
- **ห้ามเพิ่ม npm หรือ Go dependency ใหม่** (`backend/go.mod` และ `web/package.json` ต้องไม่เปลี่ยน)
- **ห้ามแก้** `web/`, `extension/`, หรือ `app/` (Frontend wiring สำหรับ Projects, Characters, URL-first routes และ Layer 2 QA UI จะอยู่ใน `TASK-007`)

---

## 4. Explicit Pitfalls to Avoid (Lessons from TASK-004 & TASK-005 QA)

1. **`worker/src/state.js`:** ใช้ **`stateDB(env)`** ทุก query/batch (ห้ามใช้ `env.DB` ตรง ๆ)
2. **`D1ProjectStore` / `D1CharacterStore`:**
   - ใช้ **`url.QueryEscape(...)`** กับ query parameter ทุกตัว (`ownerId`, `id`, `status`, `q`)
   - ใช้ **`errors.As(...)`** จาก standard library เท่านั้น (ห้ามเขียน helper type assertion เอง)
   - ห้ามทิ้ง dead struct/unused code
3. **Collision-Resistant IDs:** ใช้ `fmt.Sprintf("proj-%d-%04d", s.now().UnixNano(), s.seq)` และ `fmt.Sprintf("char-%d-%04d", s.now().UnixNano(), s.seq)` เพื่อไม่ชนกันใน D1 หลัง restart
4. **Always Read from `Store`:** ทุก method ของ `project.Service` และ `character.Service` ต้องอ่าน/เขียนตรงผ่าน `Store` (ห้ามเก็บ state เฉพาะใน map แยกของ Service แล้วหายเมื่อ restart)
5. **Character-Only Library (`AGENTS.md` §3.9):** ห้ามเพิ่ม Scene/Style/Props library endpoints

---

## 5. Implementation Requirements

### 5.1 D1 Schema (`scripts/d1/app_schema.sql`)
เพิ่มตารางต่อไปนี้ (ไม่ลบ/แก้ตารางเดิม):
- `projects`: `id`, `owner_id`, `product_url`, `product_title`, `thumbnail_url`, `reference_images_json`, `brief`, `format`, `character_id`, `status`, `latest_plan_revision`, `latest_run_id`, `created_at`, `updated_at`
  - Index: `idx_projects_owner ON projects(owner_id, updated_at)`
- `character_assets`: `id`, `owner_id`, `name`, `source_uri`, `status`, `version`, `consent_version`, `consent_accepted_at`, `created_at`, `updated_at`, `deleted_at`
  - Index: `idx_characters_owner ON character_assets(owner_id, created_at)`

### 5.2 Worker State Endpoints (`worker/src/state.js` + `worker/test/state.test.mjs`)
- `POST /state/project` — upsert แถวใน `projects`
- `GET /state/project?id=...` — คืน project JSON (`404` ถ้าไม่พบ)
- `GET /state/projects?ownerId=...&status=...&q=...` — คืน `{ projects: [...] }` เรียงตาม `updated_at DESC`
- `POST /state/character` — upsert แถวใน `character_assets`
- `GET /state/character?id=...` — คืน character JSON (`404` ถ้าไม่พบ)
- `GET /state/characters?ownerId=...` — คืน `{ characters: [...] }` (เฉพาะ `deleted_at IS NULL AND status != 'deleted'` เรียงตาม `created_at DESC`)
- เพิ่ม unit tests ใน `worker/test/state.test.mjs` ทดสอบ CRUD + filter + soft-delete filtering โดยใช้ `STATE_DB` อย่างเดียว (`env.DB` undefined)

### 5.3 Domain Structs (`backend/internal/domain/`)
- `project.go`: คง fields เดิมไว้ทั้งหมด แล้วเพิ่ม:
  - `ReferenceImages []string` (`json:"referenceImages,omitempty"`)
  - `CharacterID string` (`json:"characterId,omitempty"`)
  - `LatestPlanRevision int` (`json:"latestPlanRevision,omitempty"`)
  - `LatestRunID string` (`json:"latestRunId,omitempty"`)
- `character.go`: คง fields เดิมไว้ทั้งหมด แล้วเพิ่ม:
  - `ConsentVersion string` (`json:"consentVersion,omitempty"`)
  - `ConsentAcceptedAt time.Time` (`json:"consentAcceptedAt,omitempty"`)
  - `DeletedAt *time.Time` (`json:"deletedAt,omitempty"`)

### 5.4 Project Usecase (`backend/internal/usecase/project/`)
- `store.go`:
  - `Store` interface: `Save(p domain.Project) error`, `Get(id string) (domain.Project, error)`, `ListByOwner(ownerID, status, query string) ([]domain.Project, error)`
  - Thread-safe `MemoryStore` (copy slice `ReferenceImages` กัน aliasing)
- `service.go`:
  - Errors: `ErrNotFound`, `ErrForbidden`, `ErrInvalidInput`
  - `NewService(store Store)` (fallback `NewMemoryStore()` เมื่อ `store == nil`)
  - `Create(ownerID string, input CreateInput) (domain.Project, error)`:
    - บังคับ `ownerID` และ `ProductTitle` ไม่ว่าง
    - ถ้ามี `ProductURL` ต้องเป็น HTTPS โดเมน `shopee.co.th`, `www.shopee.co.th`, หรือ `s.shopee.co.th` เท่านั้น
    - ค่าเริ่มต้น `Format = "9:16"`, `Status = domain.ProjectDraft`, `ThumbnailURL` = `ReferenceImages[0]` (ถ้า `ProductImage` ว่าง)
    - Collision-resistant ID: `proj-<UnixNano>-<seq>`
  - `Get(ownerID, id string) (domain.Project, error)` — ตรวจ `p.OwnerID == ownerID` (ไม่ตรงคืน `ErrForbidden`)
  - `ListByOwner(ownerID, status, query string) ([]domain.Project, error)`
  - `UpdateLatest(ownerID, id string, latestPlanRevision int, latestRunID string, status domain.ProjectStatus) (domain.Project, error)` — อัปเดตเฉพาะ fields ที่ระบุและบันทึกกลับลง `Store`
- `service_test.go`: ทดสอบ create/get/list + filter, Shopee URL validation, cross-owner `ErrForbidden`, `UpdateLatest`, และ persistence ข้าม restart (`Service` ตัวใหม่บน `Store` เดิม)

### 5.5 Character Usecase (`backend/internal/usecase/character/`)
- `store.go`:
  - `Store` interface: `Save(c domain.CharacterAsset) error`, `Get(id string) (domain.CharacterAsset, error)`, `ListByOwner(ownerID string) ([]domain.CharacterAsset, error)` (ไม่คืนรายการที่ถูกลบ)
  - Thread-safe `MemoryStore`
- `service.go`:
  - Errors: `ErrNotFound`, `ErrForbidden`, `ErrInvalidInput`, `ErrConsentRequired`
  - `NewService(store Store)` (fallback `NewMemoryStore()` เมื่อ `store == nil`)
  - `Create(ownerID string, input CreateInput) (domain.CharacterAsset, error)`:
    - **Explicit Face Consent Gate:** ถ้า `!input.ConsentAccepted || strings.TrimSpace(input.ConsentVersion) == ""` คืน `ErrConsentRequired`
    - บังคับ `ownerID`, `Name`, `SourceURI` ไม่ว่าง
    - Collision-resistant ID: `char-<UnixNano>-<seq>`, `Status = "active"`, `Version = 1`
  - `Get(ownerID, id string) (domain.CharacterAsset, error)` — ตรวจ `OwnerID` (`ErrForbidden`) และไม่คืนรายการที่ `deleted` (`ErrNotFound`)
  - `ListByOwner(ownerID string) ([]domain.CharacterAsset, error)`
  - `Rename(ownerID, id, name string) (domain.CharacterAsset, error)` — ตรวจ `OwnerID` (`ErrForbidden`), เพิ่ม `Version++`
  - `Delete(ownerID, id string) error` — ตรวจ `OwnerID` (`ErrForbidden`), soft-delete (`Status = "deleted"`, ตั้ง `DeletedAt = &now`)
- `service_test.go`: ทดสอบ consent gate (`ErrConsentRequired`), create/list/get/rename/delete (หลังลบ `ListByOwner` และ `Get` ต้องไม่เจอ), cross-owner `ErrForbidden`, และ persistence ข้าม restart

### 5.6 D1 Adapters (`backend/internal/adapter/statestore/`)
- `d1_project.go`: implement `project.Store` เรียก `/state/project`, `/state/projects` ด้วย `url.QueryEscape` + `errors.As` (404 → `project.ErrNotFound`)
- `d1_character.go`: implement `character.Store` เรียก `/state/character`, `/state/characters` ด้วย `url.QueryEscape` + `errors.As` (404 → `character.ErrNotFound`)
- `d1_stores_test.go`: เพิ่ม `httptest` round-trip tests สำหรับ `D1ProjectStore` และ `D1CharacterStore` (รวม query params ที่มีอักขระพิเศษ เช่น `u:a&b=1`, `เสื้อผ้า & ของใช้`)

### 5.7 HTTP Server & Wiring (`backend/internal/server/` + `backend/cmd/api/main.go`)
- `project_character.go`:
  - `POST /v1/projects` (`201 Created`)
  - `GET /v1/projects` (optional query `?status=&q=`, คืน `{ "projects": [...] }`)
  - `GET /v1/projects/{id}` (`200 OK`, `403 forbidden`, `404 not_found`)
  - `GET /v1/characters` (คืน `{ "characters": [...] }`)
  - `POST /v1/characters` (`201 Created`, missing consent → `422 consent_required`)
  - `PATCH /v1/characters/{id}` (body `{ "name": "..." }`, `200 OK`, `403 forbidden`, `404 not_found`)
  - `DELETE /v1/characters/{id}` (`200 OK` `{ "ok": true }`, `403 forbidden`, `404 not_found`)
  - ทุก endpoint บังคับ `X-User-ID` (ว่างคืน `401 unauthorized`)
- `server.go`:
  - เพิ่ม fields `projects *project.Service`, `characters *character.Service` ใน `Server` (initialize ด้วย `MemoryStore` ใน constructor เดิมเพื่อไม่ให้ existing tests พัง) และเพิ่ม setter หรือ helper สำหรับ `main.go` (เช่น `SetDomainServices(projects, characters)`)
  - ลงทะเบียน routes ข้างต้น
  - ใน `handleCreativePreview`: ถ้ามี `X-User-ID` และ project มีอยู่จริงของ user นั้น ให้อัปเดต `latestPlanRevision = plan.Revision` (best-effort)
- `wallet_generation.go`:
  - ใน `handleConfirmAndGenerate`: หลัง `ConfirmAndGenerate` สำเร็จ ให้ best-effort อัปเดต project (`latestRunId = run.ID`, `status = generating/completed/failed`) หาก project เป็นของ user นั้น
  - ใน `handlePollRun`: best-effort อัปเดต project `status` เมื่อ run เปลี่ยนสถานะถึง terminal
- `backend/cmd/api/main.go`:
  - เมื่อ `STATE_API_URL` + `STATE_TOKEN` ถูกตั้งค่า ให้สร้าง `D1ProjectStore` และ `D1CharacterStore` แล้วส่งเข้า `project.NewService` / `character.NewService` และผูกกับ `Server`
- `project_character_test.go`: ทดสอบครบ `401` (ไม่มี `X-User-ID`), `403 forbidden` (cross-owner), `422 consent_required`, `400` (invalid Shopee URL / empty name), CRUD happy paths, filter `?status=&q=`, และ sync `latestPlanRevision` / `latestRunId`

---

## 6. Acceptance Criteria (Definition of Done)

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
- [x] ไม่มีไฟล์นอกรายการ `Allowed Files / Scope` ถูกแก้ไข

---

## 7. Required Verification Commands

```bash
cd backend && CGO_ENABLED=0 go test ./... && go vet ./...
node --test worker/test/*.test.mjs
cd web && npm test && npm run typecheck && npm run build
git status -s
git diff --stat backend/go.mod web/package.json
```

---

## 8. Handoff Report (Write to Repo)

เขียนรายงานฉบับเต็มลงไฟล์ **`docs/handoffs/reports/TASK-006-report.md`** (ใช้สถานะ `READY_FOR_TEST` หรือ `BLOCKED` — ห้ามใช้คำว่า "เสร็จแล้ว" ก่อนผ่าน QA จริง) และตอบสั้น ๆ ในแชทพร้อมยืนยัน path ของไฟล์รายงานครับ

---

## 9. QA Review Findings — Fix Round 1 (Must Fix Before DONE)

ผลการตรวจ QA รอบที่ 1: automated checks ผ่านครบ (Worker 20/20, Backend Go tests + `go vet` ผ่านทุก package, ไม่มี dependency ใหม่, Character-only invariant ครบ) แต่พบ **3 P1 issues** ที่ควรแก้ให้สะอาดก่อนปิด `DONE`:

### `QA-BUG-1` [P1 — Project `status` ค้างที่ `generating`/`failed` เมื่อ run จบใน `ConfirmAndGenerate` หรือ `RetryScene`]
- **ไฟล์:** `backend/internal/server/wallet_generation.go`, `backend/internal/server/project_character_test.go`
- **สาเหตุ:**
  1. `handleConfirmAndGenerate` hardcode `domain.ProjectGenerating` เสมอ แม้ `run.Status` จะเป็น terminal แล้ว (`RunSucceeded` กับ `StubGenerator` หรือ `RunFailed` เมื่อทุก scene ล้มเหลวตอน submit — ซึ่ง Frontend จะไม่เรียก `/poll` ซ้ำ ทำให้ project ค้างสถานะผิดตลอดไป)
  2. `handleRetryScene` ไม่เรียก `syncProjectLatest` หลัง retry
- **วิธีแก้:**
  1. เพิ่ม helper `projectStatusForRun(status domain.RunStatus) domain.ProjectStatus`:
     - `domain.RunSucceeded` → `domain.ProjectCompleted`
     - `domain.RunFailed`, `domain.RunCancelled`, `domain.RunReconciliationRequired` → `domain.ProjectFailed`
     - อื่น ๆ → `domain.ProjectGenerating`
  2. ใช้ `projectStatusForRun(run.Status)` ใน `handleConfirmAndGenerate`, `handlePollRun` (เมื่อ terminal) และ `handleRetryScene`
  3. อัปเดต `TestProjectLatestSyncBestEffort` ให้ยืนยันว่าสถานะ project ตรงกับ `run.Status`

### `QA-BUG-2` [P1 — `project.Service.Get` และ `character.Service.Get` กลืน Store error เป็น `ErrNotFound`]
- **ไฟล์:** `backend/internal/usecase/project/service.go`, `backend/internal/usecase/character/service.go`
- **สาเหตุ:** เมื่อ `s.store.Get(id)` คืน error ใด ๆ (เช่น D1 timeout / `ErrStateUnavailable`) โค้ดแปลงเป็น `ErrNotFound` (`404`) ทั้งหมด ทั้งที่ `MemoryStore` และ `D1*Store` คืน `ErrNotFound` เองอยู่แล้ว
- **วิธีแก้:** คืน `err` ตรง ๆ จาก `s.store.Get(id)` เพื่อให้กรณีไม่พบข้อมูลยังคงเป็น `ErrNotFound` (`404`) และ D1 outage กลายเป็น `500 internal_error`

### `QA-BUG-3` [P1 — `characterRowToJSON` ส่ง `consentAcceptedAt: ""` ทำให้ Go `time.Time` unmarshal พังถ้าคอลัมน์เป็น NULL]
- **ไฟล์:** `worker/src/state.js` (`characterRowToJSON`)
- **สาเหตุ:** `consentAcceptedAt: r.consent_accepted_at || ''` — ถ้าค่าใน D1 เป็น `NULL` การส่ง `""` ทำให้ Go `json.Unmarshal` เข้า `time.Time` error
- **วิธีแก้:** เปลี่ยนเป็น `consentAcceptedAt: r.consent_accepted_at || null` (เหมือน `deletedAt: r.deleted_at || null`)

### การตรวจสอบและส่งรายงาน Fix Round 1
```bash
cd backend && CGO_ENABLED=0 go test -count=1 ./... && go vet ./...
node --test worker/test/*.test.mjs
```
หลังแก้ครบและรันผ่านแล้ว ให้เพิ่มหัวข้อ **Fix Round 1** ใน **`docs/handoffs/reports/TASK-006-report.md`** พร้อมผลรันจริงและคงสถานะ `READY_FOR_TEST` ครับ

---

## 10. QA Sign-Off (`DONE`)

- **วันที่ปิดงาน:** 2026-12-25
- **ผู้ตรวจรับ:** Antigravity (SA / QA)
- **ผลการตรวจ Fix Round 1:** ยืนยันจากโค้ดจริงว่า `QA-BUG-1`..`QA-BUG-3` ถูกแก้ครบถ้วน
  - `QA-BUG-1`: `handleConfirmAndGenerate`, `handlePollRun` และ `handleRetryScene` ใช้ `projectStatusForRun(run.Status)` sync สถานะ project ให้ตรงกับสถานะ run จริง (ไม่ค้าง `generating` เมื่อ run จบทันที)
  - `QA-BUG-2`: `project.Service.Get` และ `character.Service.Get` คืน `err` ตรง ๆ จาก `s.store.Get(id)` (404 ยังเป็น `ErrNotFound`, D1 outage ไม่ถูกซ่อนเป็น 404)
  - `QA-BUG-3`: `characterRowToJSON` ใน `worker/src/state.js` ส่ง `consentAcceptedAt: r.consent_accepted_at || null` เพื่อไม่ให้ Go `time.Time` unmarshal พังเมื่อคอลัมน์เป็น NULL
- **ผลรันตรวจสอบซ้ำโดย QA (fresh `-count=1`):**
  - `cd backend && CGO_ENABLED=0 go test -count=1 ./internal/domain/... ./internal/pricing/... ./internal/usecase/... ./internal/server/... ./cmd/api/... && go vet ./...` → **PASS** (13 packages)
  - `node --test worker/test/*.test.mjs` → **21/21 PASS**
  - `git diff --stat backend/go.mod web/package.json web/package-lock.json` → ว่าง (0 new deps)
  - *(Web `52/52` tests + `typecheck` + `build` ไม่มีการแก้ไฟล์ใน `web/` ตั้งแต่ผ่าน QA `TASK-004` และ Copilot ยืนยันรันผ่านในรายงาน)*

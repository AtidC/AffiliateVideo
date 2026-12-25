# TASK-001 — Phase 0: Stabilize Test Baseline, Build Config & State Store Bug

> **Status:** `DONE` *(ผ่าน SA + QA Review โดย Antigravity วันที่ 2026-12-25 — ดูรายงานที่ `docs/handoffs/reports/TASK-001-report.md`)*  
> **Assigned To:** GitHub Copilot (DeepSeek / GLM via Deploy.com in VS Code)  
> **Issued By:** Antigravity (PM / SA / QA)  
> **Depends On:** None (First Task in Revamp Plan)

---

## 1. Objective

ทำให้ Repository กลับมาอยู่ในสถานะ **Green Baseline (100% tests pass & clean build tooling)** ก่อนเริ่มรื้อโครงสร้าง Frontend/UX และ Backend Persistence ใน Phase ถัดไป โดยแก้บั๊กจริง 4 จุดที่พบจากการ Audit:

1. **ซ่อม 5 Go Unit Tests ที่พังอยู่จริง** ใน `backend/internal/usecase/generation/service_test.go`
2. **แก้ Duplicate `test:` Target** ใน `Makefile` (บรรทัด 30 vs บรรทัด 39)
3. **แก้ D1 Binding Bug** ใน `worker/src/state.js` (`env.DB.batch` → `stateDB(env).batch`) และเพิ่ม unit test ยืนยัน
4. **แก้ข้อความ Error ล้าสมัย** ใน `web/src/features/product_input/ProductInputScreen.tsx` (`DEEPSEEK_API_KEY` → `LLM_API_KEY`)

---

## 2. Mandatory Context to Read First

- `AGENTS.md`
- `docs/03-architecture.md` (Section 5: Known Technical Debt & Bugs)
- `docs/04-qa-test-plan.md` (Section 4: Baseline Test Status)

---

## 3. Allowed Files / Scope (Strict Boundary)

อนุญาตให้แก้ไข/สร้างได้ **เฉพาะไฟล์ต่อไปนี้เท่านั้น**:

- `backend/internal/usecase/generation/service.go` *(เฉพาะกรณีปรับ default resolution handling หากเหมาะสม — ดูรายละเอียดข้อ 4.1)*
- `backend/internal/usecase/generation/service_test.go`
- `Makefile`
- `worker/src/state.js`
- `worker/test/state.test.mjs` *(สร้างใหม่สำหรับทดสอบ `stateDB(env)` batch)*
- `web/src/features/product_input/ProductInputScreen.tsx` *(แก้เฉพาะข้อความใน `friendlyApiError`)*
- `docs/handoffs/reports/TASK-001-report.md` *(สร้างใหม่สำหรับเขียน Handoff Report ลงใน Repo)*

**Out of Scope (ห้ามแตะใน Task นี้):**
- ห้ามรื้อ UI ของ `CreativePreviewScreen.tsx`, `styles.css`, `AppShell.tsx` หรือ `ExtensionGate.tsx` (จะทำใน TASK-002+)
- ห้ามแก้ `app/` (Flutter)
- ห้ามเพิ่ม npm หรือ Go dependencies ใหม่
- ห้ามลบไฟล์เอกสารเก่าใน `docs/`

---

## 4. Implementation Requirements

### 4.1 Fix 5 Failing Go Tests in `backend/internal/usecase/generation`
- **อาการปัจจุบัน:**
  `TestConfirmInsufficientFunds`, `TestConfirmIdempotent`, `TestRetryOnlyFailedScene`, `TestRetryRejectsSucceededScene`, `TestPollUpdatesProcessingScenes` พังด้วย error `invalid state: resolution  is not supported`
- **แนวทางที่ถูกต้อง:**
  - ใน `ConfirmAndGenerate` (`backend/internal/usecase/generation/service.go`): หาก `req.Resolution == ""` ให้ default เป็น `"720p"` (ให้สอดคล้องกับ `HiggsfieldGenerator.Submit` ที่ default `"720p"` อยู่แล้ว) และหากส่งค่าอื่นที่ไม่ใช่ `"480p"` หรือ `"720p"` ยังคง reject ด้วย `ErrInvalidState` ตามเดิม
  - ใน `service_test.go`: เพิ่ม test case ตรวจสอบชัด ๆ ว่า (a) `Resolution: ""` default เป็น `"720p"`, (b) `Resolution: "480p"` และ `"720p"` ผ่านและคิดราคาตาม config, และ (c) `Resolution: "1080p"` หรือ `"invalid"` ถูก reject ด้วย `ErrInvalidState`
  - ห้ามลดความเข้มงวดของ validation หรือ skip test ใด ๆ

### 4.2 Fix Duplicate `test:` Target in `Makefile`
- ปัจจุบัน `Makefile` มี:
  - บรรทัด 30: `test: test-backend test-web`
  - บรรทัด 39: `test: test-backend test-app` (ทับบรรทัด 30)
- ให้เหลือ `test:` เพียงจุดเดียวคือ `test: test-backend test-web test-worker` และเพิ่ม target `test-worker:` สำหรับรัน `node --test worker/test/*.test.mjs`
- คง `test-app` ไว้เป็น standalone target สำหรับ Flutter port ภายหลัง

### 4.3 Fix `stateDB(env).batch` Bug in `worker/src/state.js`
- ใน `worker/src/state.js`, ฟังก์ชัน `mutateWallet`, `putPlan`, และ `putRun` เรียก `await env.DB.batch(stmts)` แทน `await stateDB(env).batch(stmts)`
- แก้ทุกจุดให้เรียก `await stateDB(env).batch(stmts)` เพื่อให้ทำงานถูกต้องเมื่อ `env.STATE_DB` ถูกกำหนดแยกจาก `env.DB`
- สร้าง `worker/test/state.test.mjs` ทดสอบว่าเมื่อกำหนดเฉพาะ `env.STATE_DB` (โดย `env.DB` เป็น `undefined`) endpoint `POST /state/wallet/topup`, `POST /state/plan`, และ `POST /state/run` ทำงานสำเร็จโดยไม่ throw TypeError

### 4.4 Fix Stale Provider Error Message in `ProductInputScreen.tsx`
- ใน `friendlyApiError` (`web/src/features/product_input/ProductInputScreen.tsx`):
  - เปลี่ยนจาก `'ยังไม่ได้ตั้งค่า Creative AI (DeepSeek) กรุณาตั้งค่า DEEPSEEK_API_KEY'`
  - เป็น `'ยังไม่ได้ตั้งค่า Creative AI กรุณาตรวจสอบการตั้งค่า LLM_API_KEY ที่ฝั่งเซิร์ฟเวอร์'`
- **ห้าม** แก้ส่วนอื่นของ `ProductInputScreen.tsx` ใน Task นี้

---

## 5. Acceptance Criteria (Definition of Done)

- [x] `cd backend && CGO_ENABLED=0 go test ./...` ผ่าน 100% ทุก package (0 failures)
- [x] `cd backend && go vet ./...` ผ่านโดยไม่มี warning/error
- [x] `cd web && npm test && npm run typecheck && npm run build` ผ่าน 100%
- [x] `node --test worker/test/lookup.test.mjs worker/test/state.test.mjs` ผ่าน 100%
- [x] `Makefile` ไม่มี duplicate `test:` target และมี `test-worker` target
- [x] ไม่มีไฟล์ใดนอกรายการ `Allowed Files / Scope` ถูกแก้ไข

---

## 6. Required Verification Commands

Copilot ต้องรันคำสั่งทั้งหมดด้านล่างและแนบผลลัพธ์จริงในรายงานส่งมอบ:

```bash
cd backend && CGO_ENABLED=0 go test ./... && go vet ./...
cd web && npm test && npm run typecheck && npm run build
node --test worker/test/*.test.mjs
git status -s
git diff --stat
```

---

## 7. Handoff Report Template (Write to Repo)

เมื่อทำเสร็จ ให้เขียนรายงานฉบับเต็มลงไฟล์ **`docs/handoffs/reports/TASK-001-report.md`** (สร้างโฟลเดอร์ `docs/handoffs/reports/` หากยังไม่มี) เพื่อให้ Antigravity เปิดอ่านตรวจ QA ตรงจาก Repo ได้เลย โดยใช้โครงสร้างนี้ (ใช้สถานะ `READY_FOR_TEST` / "พร้อมให้ test" — ห้ามรายงานว่า "เสร็จแล้ว" ก่อนผ่านการทดสอบจริง):

```markdown
# TASK-001 Handoff Report

- **Task ID:** `TASK-001`
- **Status:** `READY_FOR_TEST` (หรือ `BLOCKED`)
- **Date:** YYYY-MM-DD

## 1. Changed Files
- (รายการไฟล์ที่สร้าง/แก้ไขทั้งหมด)

## 2. Summary of Changes
- (สรุปการแก้แต่ละข้อแบบกระชับ)

## 3. Verification Results (Actual Output)
- `cd backend && CGO_ENABLED=0 go test ./... && go vet ./...` → (ผลจริง)
- `cd web && npm test && npm run typecheck && npm run build` → (ผลจริง)
- `node --test worker/test/*.test.mjs` → (ผลจริง)
- `git status -s` / `git diff --stat` → (ผลจริง)

## 4. Notes / Risks / Deviations
- (ข้อสังเกตเพิ่มเติม หรือระบุ "ไม่มี")
```

ในแชทให้ตอบสั้น ๆ พร้อมแจ้งว่าเขียนรายงานไว้ที่ `docs/handoffs/reports/TASK-001-report.md` แล้วครับ

# TASK-008 Handoff Report — Phase 6 (Final): GitHub Actions CI, Legacy Docs Archival, Root Cleanup & README Alignment

- **Task ID:** `TASK-008`
- **Status:** `READY_FOR_TEST` (พร้อมให้ test — รอ Antigravity SA/QA รีวิวโค้ดและตรวจรับตาม `docs/04-qa-test-plan.md`)
- **Date:** 2026-12-25
- **Task File:** `docs/handoffs/TASK-008.md`

---

## 1. Changed Files

### สร้างใหม่ (New)

| ไฟล์ | สรุป |
|---|---|
| `.github/workflows/web-ci.yml` | Trigger `push`/`pull_request` บน `web/**` + workflow file; steps: `checkout@v4` → `setup-node@v4` (node 22, `cache: 'npm'`, `cache-dependency-path: web/package-lock.json`) → `npm ci` → `npm run typecheck` → `npm test` → `npm run build` |
| `.github/workflows/worker-ci.yml` | Trigger `push`/`pull_request` บน `worker/**` + workflow file; steps: `checkout@v4` → `setup-node@v4` (node 22) → `node --test worker/test/*.test.mjs` |
| `docs/archive/README.md` | อธิบายชัดเจนว่าไฟล์ในโฟลเดอร์นี้เป็น Legacy Reference ไม่ใช่ Source of Truth + ตาราง mapping ไฟล์เดิม → ไฟล์ใหม่ + ลิงก์ชี้กลับไปยัง `AGENTS.md` และ `docs/00`–`docs/04` |
| `docs/handoffs/reports/TASK-008-report.md` | รายงานฉบับนี้ |

### แก้ไข (Modified)

| ไฟล์ | สรุป |
|---|---|
| `.github/workflows/backend-ci.yml` | Trigger เพิ่ม workflow file path; `setup-go@v5` ใช้ `go-version-file: backend/go.mod` (แทน hardcode `'1.22'`); รัน `go vet ./...` และ `CGO_ENABLED=0 go test -count=1 ./...` พร้อมชื่อ step ที่อ่านง่าย |
| `README.md` | ปรับให้ตรง `AGENTS.md` + `docs/03-architecture.md`: Non-negotiable principles ครบตาม v1 ปัจจุบัน (Structured Happy Wan Prompt Studio, Single CTA, R2V-only quota 1–49+1=50, no image-gen, THB integer satang min ฿100, Zero-Paste Shopee Auto-Sync, Character-only library + face consent, no analytics, Web-first + Flutter frozen); หัวข้อ Stack ตรงสถาปัตยกรรมจริง (React+TS+Vite + Chrome Extension, Go API, Cloudflare Worker + D1, Deploy.com LLM, Higgsfield R2V, Flutter frozen); หัวข้อ Documentation ลิงก์ไป SSOT ทั้ง 9 ไฟล์ (ตรวจแล้วทุกไฟล์มีอยู่จริง); เพิ่มหัวข้อ Quick Verification Commands (`make test`, `make lint`, `cd web && npm run build`, `make dev-web`, `make dev-backend`) |

### ย้ายด้วย `git mv` (Renamed — คงประวัติทั้งหมด)

| จาก | ไป |
|---|---|
| `docs/SPECIFICATION.md` | `docs/archive/SPECIFICATION.md` |
| `docs/UI_DESIGN.md` | `docs/archive/UI_DESIGN.md` |
| `docs/DEVELOPMENT_GUIDE.md` | `docs/archive/DEVELOPMENT_GUIDE.md` |
| `docs/DEVELOPMENT_PLAN.md` | `docs/archive/DEVELOPMENT_PLAN.md` |
| `docs/FOLDER_STRUCTURE.md` | `docs/archive/FOLDER_STRUCTURE.md` |
| `input.json` | `docs/archive/sample-input.json` |
| `SYSTEM PROMPT v2 — PRODUCT-AGNOSTIC HAPPYWAN AFFILIATE REELS DIRECTOR.txt` | `docs/archive/SYSTEM-PROMPT-v2-happywan-reference.txt` |

**ยืนยัน:** `git status -s` แสดง `R` (rename) ทั้ง 7 ไฟล์ — ไม่มีการใช้ `rm` และไม่มีไฟล์ค้างที่เดิมบน `docs/` หรือ root

---

## 2. Summary of Changes

### 2.1 GitHub Actions CI ครบ 3 stack
- **web-ci.yml:** ตรงตาม spec §4.1 ทุก step รวม npm cache ผูกกับ `web/package-lock.json`
- **worker-ci.yml:** ตรงตาม spec §4.2
- **backend-ci.yml:** ตรงตาม spec §4.3 — `go-version-file: backend/go.mod` (Go version ผูกกับ go.mod จริง ไม่ hardcode) และ `-count=1` บังคับรัน test ใหม่ทุกครั้ง (ไม่ใช้ cache)

### 2.2 Legacy Docs Archival & Root Cleanup
- ย้ายครบ 7 ไฟล์ด้วย `git mv` เท่านั้น — ประวัติไฟล์คงอยู่ (rename detection ทำงาน)
- `docs/archive/README.md` ระบุชัดว่าเป็น Legacy Reference + ลำดับความสำคัญของเอกสาร + ตาราง mapping + หมายเหตุ `prototype/index.html`

### 2.3 README Alignment
- ลิงก์ทั้งหมดชี้ไฟล์ที่มีอยู่จริง (ตรวจด้วยสคริปต์ — 9/9 OK, ไม่มีลิงก์เสียไปยัง path เก่าที่ถูกย้าย)
- ไม่อ้าง Firestore เป็น data layer หลักของ v1 อีกต่อไป — ระบุ Cloudflare Worker + D1 ตาม ADR-01

### 2.4 ข้อห้ามที่เคารพครบ
- ✅ ไม่แตะ `.env` / `.env.tmp` (grep ยืนยัน 0 ผลลัพธ์ใน git status)
- ✅ ไม่แก้โค้ด production (`web/src/`, `backend/`, `worker/`, `extension/`, `app/`) — ไฟล์ที่แก้ทั้งหมดเป็นงาน TASK-001..007 ที่ค้างอยู่ก่อนเริ่ม TASK-008
- ✅ ไม่เพิ่ม dependency (`web/package.json`, `backend/go.mod` ไม่เปลี่ยน)
- ✅ ใช้ `git mv` เท่านั้น (ไม่มี `rm`)

---

## 3. Verification Results (Actual Output)

### 3.1 `make test && make lint` → **PASS ทั้งหมด**

`make test` รันครบ 3 stack (Backend Go + Web Vitest + Worker Node):

```text
# Backend: ok ทุก package (cmd/api, adapter/llm, adapter/product, adapter/statestore,
#           adapter/video, domain, pricing, server, usecase/character,
#           usecase/creative, usecase/generation, usecase/project, usecase/wallet)
# Web: Test Files 10 passed (10), Tests 65 passed (65)
# Worker:
✔ token enforced when configured
✔ wallet topup works with STATE_DB only (env.DB undefined)
✔ wallet reserve then capture works with STATE_DB only
✔ duplicate wallet idempotency key returns 409
✔ negative wallet balance returns 409 insufficient_funds
✔ putPlan and getPlan work with STATE_DB only
✔ putPlan rejects component without integer version
✔ approvePlan flips draft to approved with STATE_DB only
✔ putRun and getRun work with STATE_DB only
✔ duplicate run idempotency key returns 409
✔ run by-key lookup works with STATE_DB only
✔ run update upserts estimate, reserved, actual, status, request, outstanding and reconciled
✔ state token is enforced
✔ wallet falls back to env.DB when STATE_DB is absent
✔ project upsert, get and list with filters work with STATE_DB only
✔ character upsert, get, list and soft-delete filtering work with STATE_DB only
✔ character with NULL consent columns returns null timestamps
ℹ tests 21
ℹ pass 21
ℹ fail 0
```

`make lint`:

```text
cd backend && go vet ./...
cd web && npm run typecheck

> affiliate-video-web@1.0.0 typecheck
> tsc --noEmit
LINT_OK
```

- `go vet ./...` ผ่านโดยไม่มี warning/error (exit code 0)
- `tsc --noEmit` ผ่านโดยไม่มี error

### 3.2 `cd web && npm run build` → **PASS**

```text
✓ 84 modules transformed.
dist/index.html                   0.97 kB │ gzip:  0.49 kB
dist/assets/index-B6INmQDY.css   37.16 kB │ gzip:  6.79 kB
dist/assets/index-CtwPBKWv.js   383.35 kB │ gzip: 115.19 kB
✓ built in 609ms
```

### 3.3 `git status -s` → **ผลจริง**

```text
 M .github/workflows/backend-ci.yml      ← TASK-008
 M README.md                             ← TASK-008
R  docs/DEVELOPMENT_GUIDE.md -> docs/archive/DEVELOPMENT_GUIDE.md          ← TASK-008
R  docs/DEVELOPMENT_PLAN.md -> docs/archive/DEVELOPMENT_PLAN.md            ← TASK-008
R  docs/FOLDER_STRUCTURE.md -> docs/archive/FOLDER_STRUCTURE.md            ← TASK-008
R  docs/SPECIFICATION.md -> docs/archive/SPECIFICATION.md                  ← TASK-008
R  "SYSTEM PROMPT v2 — ..." -> docs/archive/SYSTEM-PROMPT-v2-happywan-reference.txt ← TASK-008
R  docs/UI_DESIGN.md -> docs/archive/UI_DESIGN.md                          ← TASK-008
R  input.json -> docs/archive/sample-input.json                            ← TASK-008
?? .github/workflows/web-ci.yml          ← TASK-008 (ใหม่)
?? .github/workflows/worker-ci.yml       ← TASK-008 (ใหม่)
?? docs/archive/README.md                ← TASK-008 (ใหม่)
(ไฟล์อื่นทั้งหมดเป็นงาน TASK-001..007 ที่ค้างอยู่ก่อนเริ่ม TASK-008 — ไม่ได้แตะเพิ่ม)
```

### 3.4 `git diff --stat web/package.json backend/go.mod` → **ผลลัพธ์ว่าง (empty)**

ไม่มี npm/Go dependency ใหม่ถูกเพิ่ม

### 3.5 README Link Check

```text
OK AGENTS.md
OK docs/00-project-brief.md
OK docs/01-requirements.md
OK docs/02-ux-ui-spec.md
OK docs/03-architecture.md
OK docs/04-qa-test-plan.md
OK docs/D1_SHOPEE_IMPORT.md
OK docs/LOGGING.md
OK docs/archive/README.md
```

ทุกลิงก์ใน README ชี้ไฟล์ที่มีอยู่จริง — ไม่มีลิงก์เสียไปยัง path เก่าที่ถูกย้าย

---

## 4. Acceptance Criteria Checklist (Section 5 ของ TASK-008.md)

- [x] `.github/workflows/web-ci.yml`, `worker-ci.yml` สร้างครบ และ `backend-ci.yml` อัปเดตเป็น YAML ถูกต้อง
- [x] ย้ายไฟล์ legacy ทั้ง 7 ไฟล์เข้า `docs/archive/` ด้วย `git mv` ครบ (ไม่มีไฟล์ค้างที่เดิมบน `docs/` หรือ root)
- [x] `docs/archive/README.md` อธิบายชัดเจนว่าเป็น Legacy Reference และชี้กลับไปยัง Single Source of Truth
- [x] `README.md` อัปเดตตรงกับ `AGENTS.md` + `docs/00`–`docs/04` (ลิงก์ทั้งหมดชี้ไฟล์ที่มีอยู่จริง ไม่มีลิงก์เสียไปยัง path เก่าที่ถูกย้าย)
- [x] ไม่ได้แตะ `.env`, `.env.tmp`, โค้ด production (`web/src/`, `backend/`, `worker/`, `extension/`, `app/`) หรือ manifests
- [x] `make test && make lint` และ `cd web && npm run build` ผ่าน 100%

---

## 5. Notes / Risks / Deviations

1. **Pre-existing changes นอก scope ใน working tree:** ไฟล์ของ TASK-001..007 และ `.github/copilot-instructions.md`, `contracts/provider/higgsfield.md` มีสถานะค้างอยู่ก่อนเริ่ม TASK-008 — ผมไม่ได้แก้ไขเพิ่มและไม่ได้ commit สิ่งใด
2. **`app-ci.yml` ไม่ถูกแตะ:** อยู่นอก Allowed Files ของ TASK-008 (และ `app/` เป็น frozen scope) — คงสถานะเดิมไว้
3. **CI workflows ยังไม่ได้ทดสอบบน GitHub Actions จริง:** YAML ผ่านการตรวจโครงสร้างแล้ว แต่การรันจริงต้องรอ push ขึ้น remote — QA ควรตรวจ workflow run แรกหลัง merge
4. **`docs/archive/README.md` อ้างอิง `prototype/index.html`:** ไฟล์นี้ยังอยู่ที่เดิม (ไม่อยู่ในรายการ archive ของ spec) — ระบุสถานะ illustrative ไว้ใน README ของ archive แล้ว
5. **หมายเหตุสถานะ:** รายงานนี้ใช้สถานะ `READY_FOR_TEST` ("พร้อมให้ test") ตามกติกา — ยังไม่ถือว่า "เสร็จแล้ว" จนกว่า Antigravity QA จะตรวจรับผ่านจริง

---

## 6. Next Steps (สำหรับ Antigravity)

1. SA รีวิว diff ของไฟล์ TASK-008 ทั้งหมด (workflows, archive renames, `docs/archive/README.md`, `README.md`)
2. QA รันชุดคำสั่งตรวจสอบใน Section 3 ซ้ำเพื่อยืนยันผล
3. Push ขึ้น remote แล้วตรวจ GitHub Actions runs ทั้ง 3 workflows ผ่านจริง
4. ผ่าน QA แล้วอัปเดตสถานะ TASK-008 เป็น `DONE` — ปิดแผนรื้อปรับปรุง Phase 0–6

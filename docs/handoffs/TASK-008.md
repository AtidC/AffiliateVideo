# TASK-008 — Phase 6 (Final): GitHub Actions CI, Legacy Docs Archival, Root Cleanup & README Alignment

> **Status:** `DONE` *(QA Passed รอบแรก วันที่ 2026-12-25 — CI workflows 3 stack ครบ, archive 7 ไฟล์ด้วย git mv ครบ, README ตรง SSOT, Web 65/65 + Worker 21/21 + Backend go test -count=1 & vet ผ่านทั้งหมด)*  
> **Assigned To:** GitHub Copilot (DeepSeek / GLM via Deploy.com in VS Code)  
> **Issued By:** Antigravity (PM / SA / UX-UI / QA)  
> **Depends On:** `TASK-007` (`DONE`)

---

## 1. Objective

ปิดงานแผนรื้อปรับปรุง Phase 0–6 ให้ repo พร้อมสำหรับการทำงานต่อเนื่องและการส่งขึ้น CI/CD:

1. **GitHub Actions CI ครบทั้ง 3 stack หลักของ v1:**
   - เพิ่ม `.github/workflows/web-ci.yml` (`npm ci`, `npm run typecheck`, `npm test`, `npm run build`)
   - เพิ่ม `.github/workflows/worker-ci.yml` (`node --test worker/test/*.test.mjs`)
   - ปรับ `.github/workflows/backend-ci.yml` ให้ใช้ `go-version-file: backend/go.mod` และรันทั้ง `go vet ./...` และ `CGO_ENABLED=0 go test -count=1 ./...`
2. **Legacy Docs Archival & Root Cleanup (`git mv` เท่านั้น — ห้ามลบประวัติ):**
   - ย้ายเอกสาร Legacy 5 ไฟล์จาก `docs/` และไฟล์อ้างอิงที่วางค้างบน root 2 ไฟล์ เข้า `docs/archive/` พร้อมสร้าง `docs/archive/README.md` อธิบายชัดเจนว่าเป็นเอกสารประวัติเดิม ไม่ใช่ Single Source of Truth
3. **README Alignment:**
   - ปรับ `README.md` ที่ root ให้ชี้ไปยัง Single Source of Truth (`AGENTS.md`, `docs/00`–`docs/04`, `docs/handoffs/`) และอธิบาย stack ปัจจุบันของ v1 อย่างถูกต้อง (React+TS+Vite Web + Chrome Extension, Go API, Cloudflare Worker + D1, Deploy.com LLM, Higgsfield R2V; ไม่ใช่อ้าง Firestore เป็น data layer หลักของ v1 อีกต่อไป)

---

## 2. Mandatory Context to Read First

- `AGENTS.md`
- `docs/03-architecture.md` (§1 ADR-01, §2.1 Root Layout)
- `docs/04-qa-test-plan.md` (§4 Baseline Test Status)
- `docs/handoffs/TASK-008.md` (ใบสั่งงานนี้)

---

## 3. Allowed Files / Scope (Strict Boundary)

อนุญาตให้แก้ไข/สร้าง/ย้ายได้ **เฉพาะรายการต่อไปนี้เท่านั้น**:

- `.github/workflows/web-ci.yml` *(สร้างใหม่)*
- `.github/workflows/worker-ci.yml` *(สร้างใหม่)*
- `.github/workflows/backend-ci.yml` *(แก้ไข)*
- `docs/archive/README.md` *(สร้างใหม่)*
- `git mv` ย้ายไฟล์เข้า `docs/archive/`:
  - `docs/SPECIFICATION.md` → `docs/archive/SPECIFICATION.md`
  - `docs/UI_DESIGN.md` → `docs/archive/UI_DESIGN.md`
  - `docs/DEVELOPMENT_GUIDE.md` → `docs/archive/DEVELOPMENT_GUIDE.md`
  - `docs/DEVELOPMENT_PLAN.md` → `docs/archive/DEVELOPMENT_PLAN.md`
  - `docs/FOLDER_STRUCTURE.md` → `docs/archive/FOLDER_STRUCTURE.md`
  - `input.json` → `docs/archive/sample-input.json`
  - `SYSTEM PROMPT v2 — PRODUCT-AGNOSTIC HAPPYWAN AFFILIATE REELS DIRECTOR.txt` → `docs/archive/SYSTEM-PROMPT-v2-happywan-reference.txt`
- `README.md` *(แก้ไข)*
- `docs/handoffs/reports/TASK-008-report.md` *(สร้างใหม่)*

**Explicit Out of Scope (ห้ามแตะใน Task นี้):**
- **ห้ามแตะ** `.env`, `.env.tmp` (เป็นไฟล์ secrets/local temp ที่ถูก `.gitignore`)
- **ห้ามแก้** `web/src/`, `backend/`, `worker/`, `extension/`, `app/`, `scripts/`, `Makefile`, `AGENTS.md`, `docs/00`–`04`, `docs/D1_SHOPEE_IMPORT.md`, `docs/LOGGING.md`
- **ห้ามเพิ่ม** npm หรือ Go dependency ใหม่ (`web/package.json`, `backend/go.mod` ต้องไม่เปลี่ยน)
- **ห้ามลบ** ไฟล์ที่ต้อง archive ด้วย `rm` — ต้องใช้ `git mv` เท่านั้น

---

## 4. Implementation Requirements

### 4.1 `.github/workflows/web-ci.yml`
- Trigger: `push` และ `pull_request` เมื่อมีการแก้ `web/**` หรือ `.github/workflows/web-ci.yml`
- Steps:
  1. `actions/checkout@v4`
  2. `actions/setup-node@v4` (`node-version: '22'`, `cache: 'npm'`, `cache-dependency-path: web/package-lock.json`)
  3. `cd web && npm ci`
  4. `cd web && npm run typecheck`
  5. `cd web && npm test`
  6. `cd web && npm run build`

### 4.2 `.github/workflows/worker-ci.yml`
- Trigger: `push` และ `pull_request` เมื่อมีการแก้ `worker/**` หรือ `.github/workflows/worker-ci.yml`
- Steps:
  1. `actions/checkout@v4`
  2. `actions/setup-node@v4` (`node-version: '22'`)
  3. `node --test worker/test/*.test.mjs`

### 4.3 `.github/workflows/backend-ci.yml`
- Trigger: `push` และ `pull_request` เมื่อมีการแก้ `backend/**` หรือ `.github/workflows/backend-ci.yml`
- ใช้ `go-version-file: backend/go.mod` (แทน hardcode `'1.22'`) และรัน:
  - `cd backend && go vet ./...`
  - `cd backend && CGO_ENABLED=0 go test -count=1 ./...`

### 4.4 Archive Legacy Docs & Root Files (`git mv`)
- สร้างโฟลเดอร์ `docs/archive/` แล้วใช้ `git mv` ย้ายครบทั้ง 7 ไฟล์ตาม Section 3
- สร้าง `docs/archive/README.md` ระบุชัดเจนว่าไฟล์ในโฟลเดอร์นี้เป็นเอกสารอ้างอิงประวัติเดิม (Legacy Reference) ไม่ใช่ Source of Truth หลัก พร้อมลิงก์ชี้กลับไปยัง `AGENTS.md` และ `docs/00`–`docs/04`

### 4.5 `README.md` Alignment
ปรับ `README.md` ให้กระชับ ทันสมัย และตรงกับ `AGENTS.md` + `docs/03-architecture.md`:
- คง Non-negotiable product principles และปรับให้ตรง v1 ปัจจุบัน (Web-First + Chrome Extension zero-paste auto-sync, Structured Happy Wan Video Prompt Studio, Single CTA `"ยืนยันและเริ่ม Generate"`, R2V-only quota `1–49` product + `1` character slot = max `50`, no image-gen, THB integer satang backend-authoritative wallet min ฿100, Character-only library + explicit face consent, no analytics/measurement)
- ปรับหัวข้อ Documentation ให้ลิงก์ไปที่:
  - `AGENTS.md`
  - `docs/00-project-brief.md`
  - `docs/01-requirements.md`
  - `docs/02-ux-ui-spec.md`
  - `docs/03-architecture.md`
  - `docs/04-qa-test-plan.md`
  - `docs/D1_SHOPEE_IMPORT.md`
  - `docs/LOGGING.md`
  - `docs/archive/README.md` *(Legacy Reference)*
- ปรับหัวข้อ Stack ให้ตรงกับสถาปัตยกรรมจริงของ v1: React + TypeScript + Vite (`web/`) + Chrome Extension (`extension/`), Go API (`backend/`), Cloudflare Worker + D1 (`worker/`), Deploy.com OpenAI-compatible LLM, Higgsfield `alibaba/happy-wan/reference-to-video`, และ `app/` (Flutter) เป็น future Android port (frozen in v1)
- เพิ่มหัวข้อ Quick Verification Commands (`make test`, `make lint`, `cd web && npm run build`)

---

## 5. Acceptance Criteria (Definition of Done)

- [x] `.github/workflows/web-ci.yml`, `worker-ci.yml` สร้างครบ และ `backend-ci.yml` อัปเดตเป็น YAML ถูกต้อง
- [x] ย้ายไฟล์ legacy ทั้ง 7 ไฟล์เข้า `docs/archive/` ด้วย `git mv` ครบ (ไม่มีไฟล์ค้างที่เดิมบน `docs/` หรือ root)
- [x] `docs/archive/README.md` อธิบายชัดเจนว่าเป็น Legacy Reference และชี้กลับไปยัง Single Source of Truth
- [x] `README.md` อัปเดตตรงกับ `AGENTS.md` + `docs/00`–`docs/04` (ลิงก์ทั้งหมดชี้ไฟล์ที่มีอยู่จริง ไม่มีลิงก์เสียไปยัง path เก่าที่ถูกย้าย)
- [x] ไม่ได้แตะ `.env`, `.env.tmp`, โค้ด production (`web/src/`, `backend/`, `worker/`, `extension/`, `app/`) หรือ manifests
- [x] `make test && make lint` และ `cd web && npm run build` ผ่าน 100%

---

## 6. Required Verification Commands

```bash
make test && make lint
cd web && npm run build
git status -s
git diff --stat web/package.json backend/go.mod
```

---

## 7. Handoff Report (Write to Repo)

เขียนรายงานฉบับเต็มลงไฟล์ **`docs/handoffs/reports/TASK-008-report.md`** (ใช้สถานะ `READY_FOR_TEST` หรือ `BLOCKED` — ห้ามใช้คำว่า "เสร็จแล้ว" ก่อนผ่าน QA จริง) และตอบสั้น ๆ ในแชทพร้อมยืนยัน path ของไฟล์รายงานครับ

---

## 8. QA Sign-Off (`DONE`)

- **วันที่ปิดงาน:** 2026-12-25
- **ผู้ตรวจรับ:** Antigravity (SA / QA)
- **ผลการตรวจรอบแรก:** ผ่านครบทุกข้อ ไม่พบ P0/P1 bugs
  - ตรวจ YAML ทั้ง 3 ไฟล์: `.github/workflows/web-ci.yml`, `worker-ci.yml`, `backend-ci.yml` (`go-version-file: backend/go.mod`, `-count=1`) ถูกต้องครบถ้วน
  - ตรวจ `docs/` และ `docs/archive/`: ย้ายครบทั้ง 7 ไฟล์ด้วย `git mv` และมี `docs/archive/README.md` ชี้กลับ SSOT ชัดเจน
  - ตรวจ `README.md`: ลิงก์ทั้ง 9 รายการชี้ไฟล์ที่มีอยู่จริง และอธิบาย stack v1 ปัจจุบัน (Cloudflare Worker + D1, Zero-Paste Chrome Extension, Structured Happy Wan Prompt Studio, R2V 1–49+1=50)
- **ผลรันตรวจสอบซ้ำโดย QA:**
  - `cd web && npm test` → **65/65 PASS** (10 files)
  - `cd web && npm run typecheck && npm run build` → **PASS** (565ms)
  - `node --test worker/test/*.test.mjs` → **21/21 PASS**
  - `cd backend && CGO_ENABLED=0 go test -count=1 ./internal/domain/... ./internal/pricing/... ./internal/usecase/... ./internal/server/... ./cmd/api/... && go vet ./...` → **PASS**
  - `git diff --stat web/package.json web/package-lock.json backend/go.mod` → ว่าง (0 new deps)
- **สถานะแผนรื้อปรับปรุง Phase 0–6 (`TASK-001`..`TASK-008`):** **`DONE` ครบทั้งหมด**

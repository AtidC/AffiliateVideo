# AGENTS.md — AffiliateVideo Operating Rules & Governance

> **Single Source of Truth** สำหรับการทำงานร่วมกันระหว่าง **Antigravity** (PM / BA / SA / UX-UI / QA) และ **GitHub Copilot (DeepSeek / GLM via Deploy.com ใน VS Code)** (Implementation Engineer)

---

## 1. บทบาทและความรับผิดชอบ (Role Split)

| บทบาท | ผู้รับผิดชอบ | หน้าที่หลัก | ขอบเขตที่ห้ามล้ำเส้น |
|---|---|---|---|
| **PM / BA / SA / UX-UI / QA** | **Antigravity** | กำหนดวิสัยทัศน์, Requirement, UX/UI Designer, สถาปัตยกรรม, Test Plan, ออกใบสั่งงาน `docs/handoffs/TASK-XXX.md`, รีวิวโค้ด/PR และตรวจรับ QA | ไม่แก้ไขโค้ด production (`web/src/`, `backend/`, `worker/`, `extension/`) โดยไม่ได้รับอนุมัติจาก User |
| **Coder / Implementer** | **GitHub Copilot** (DeepSeek / GLM) | อ่านใบสั่งงาน `docs/handoffs/TASK-XXX.md` แล้วเขียนโค้ด + unit/component tests ให้ตรงตาม Spec และ Architecture | ห้ามแก้ Scope เอง, ห้ามรื้อไฟล์นอกรายการที่ระบุใน Task, ห้ามเปลี่ยนกฎ Product/Financial/API contract โดยพลการ |
| **Product Owner** | **User** | อนุมัติแผน, ตัดสินใจ Product/Business trade-offs, อนุมัติใบสั่งงานก่อนลงมือแก้โค้ด | — |

---

## 2. ลำดับความสำคัญของเอกสาร (Document Hierarchy — Single Source of Truth)

เมื่อข้อมูลขัดแย้งกัน ให้ยึดตามลำดับต่อไปนี้จากบนลงล่าง:

1. `AGENTS.md` (ไฟล์นี้ — กติกาหลักและขอบเขตที่ห้ามละเมิด)
2. `docs/handoffs/TASK-XXX.md` (ใบสั่งงานปัจจุบันที่ User อนุมัติแล้ว)
3. `docs/03-architecture.md` (สถาปัตยกรรม, โครงสร้างโฟลเดอร์, API & State contracts)
4. `docs/02-ux-ui-spec.md` (UX flow, Design System, Component & Screen specs)
5. `docs/01-requirements.md` (Functional & Non-Functional Requirements, Acceptance Criteria)
6. `docs/00-project-brief.md` (เป้าหมายธุรกิจ, Scope, Roadmap)
7. `docs/04-qa-test-plan.md` (มาตรฐานการทดสอบ, Test matrix, Exit criteria)
8. `contracts/` (`creative-plan.schema.json`, `provider/*.md`)

> **หมายเหตุเกี่ยวกับเอกสารเก่า:** `docs/SPECIFICATION.md`, `docs/UI_DESIGN.md`, `docs/DEVELOPMENT_GUIDE.md`, `docs/DEVELOPMENT_PLAN.md`, `docs/FOLDER_STRUCTURE.md` และ `prototype/index.html` เป็นเอกสารอ้างอิงประวัติเดิม (Legacy Reference) **ไม่ใช่** Source of Truth หลักอีกต่อไป หากขัดแย้งกับ `docs/00`–`docs/04` ให้ยึด `docs/00`–`docs/04` เสมอ

---

## 3. กฎเหล็กของโปรเจกต์ (Non-Negotiable Product & Engineering Rules)

ห้าม Agent ตัวใดละเมิดกฎเหล่านี้ไม่ว่ากรณีใด:

1. **Web-First in v1:** เป้าหมายหลักของ v1 คือ `web/` (React + TypeScript + Vite) ทำงานคู่กับ `backend/` (Go), `worker/` (Cloudflare Workers + D1) และ `extension/` (Chrome Extension ซึ่งเป็นสถาปัตยกรรมหลักฝั่ง Shopee extraction บน Web — ห้ามเสนอถอน Extension ออก) ส่วน `app/` (Flutter) เป็น Android port ในอนาคต **ห้ามแก้ `app/` เว้นแต่ Task ระบุชัดเจน**
   - โครงการไม่มีสิทธิใช้ Shopee OpenPlatform / Affiliate API (ห้ามใช้เป็น fallback/dependency)
   - server-side scraping Shopee โดน anti-bot block และเลิกใช้ D1 `shopee_products` feed แล้ว (ดึงข้อมูลผ่าน Chrome Extension เท่านั้น)
   - ไม่ใช้ video preview ใน v1 (media ที่ดึงมาเป็น image เท่านั้น)
2. **Creative Preview First (Structured Happy Wan Video Prompt Studio):** ห้ามสั่ง Video Generation โดยไม่ผ่านหน้า Creative Preview ซึ่งแสดง **Happy Wan Video Prompt** ในรูปแบบ **Structured View (โหมดอ่านง่าย)** เป็นค่าเริ่มต้น — Overview (รวมฉาก & ตัวละครภาษาคน), จับคู่ `@Image` กับรูปจริง, แยก Shot-by-Shot Timeline พร้อมไฮไลต์บทพูดภาษาไทย, **Prompt Preflight QA** (ตรวจโครงสร้าง + ฟิสิกส์/ความต่อเนื่อง) และแถบ **AI Refine** ที่แสดงทั้ง 2 โหมด โดย **ไม่แสดงการ์ดกฎเทคนิค (`Object & Physics Locks`, `Action–Speech Lock`) หรือ `Negative Prompt` ในโหมด Structured** (เป็นกฎระดับ App + LLM ที่ยังถูกเก็บและส่งเข้า Happy Wan ครบ 100% และเปิดดู/แก้ได้ใน 1-Click โหมด **Raw Prompt**) — ห้ามบังคับผู้ใช้ทั่วไปแก้กำแพงข้อความ monospace ดิบ ๆ โดยไร้โครงสร้าง
3. **Single Explicit Confirmation CTA:** ปุ่มหลักบนหน้า Creative Preview ต้องเป็นปุ่มเดียวชื่อ **"ยืนยันและเริ่ม Generate"** (อนุมัติแผน + ยืนยันราคาในขั้นตอนเดียว ไม่มีหน้ายืนยันซ้ำซ้อน)
4. **R2V Only — No T2V Fallback; Narrow Storyboard Grid Image Generation Allowance:**
   - ต้องใช้ Reference-to-Video (Higgsfield `alibaba/happy-wan/reference-to-video`) ห้าม fallback ไป Text-to-Video
   - **Product Reference Image Quota:** บังคับเลือก **อย่างน้อย 1 รูป และสูงสุด 49 รูป** (`1–49` product images + กัน `1` ช่องไว้สำหรับ Character Sheet Reference Image = รวมสูงสุด `50` `image_urls` ตาม Happy Wan API spec)
   - อนุญาตให้เรียก Image Generation API **เฉพาะ** เพื่อสร้างภาพ **Storyboard Shot Grid** 1 รูป (multi-panel ตามจำนวน `shots[]` ของ `LLM_CREATIVE`, ผ่าน Higgsfield model ที่ config ได้ ค่าเริ่มต้น `meta/muse-image-2.0/edit`) สำหรับใช้เป็น `@Image1` keyframe reference ให้ Happy Wan R2V เท่านั้น — ห้ามสร้างภาพเพื่อแต่งสเปกหรือข้อเท็จจริงของสินค้าที่ไม่มีอยู่จริง
5. **Component-Level Editing Isolation:** การแก้ไขส่วนใดส่วนหนึ่งหรือ Shot ใด Shot หนึ่งของ Happy Wan Prompt (หรือการสั่ง AI Refine) ต้องไม่เขียนทับส่วนอื่นที่ไม่เกี่ยวข้อง และต้องรักษา Revision/Version และ Undo history ไว้เสมอ
6. **Backend Financial Authority & Integer Satang:**
   - เงินทั้งหมดเป็น THB เก็บแบบ **integer satang** เท่านั้น (฿100 = `10000`) ห้ามใช้ floating-point คำนวณเงินเด็ดขาด
   - ขั้นต่ำเติมเงิน **฿100** ไม่มี credit/token packs, ไม่มี subscription, ไม่มี FX conversion ใน v1
   - Client ห้ามคำนวณ/แก้ไขยอดเงินหรือ ledger เอง ต้องอ่านจาก Backend (`/v1/wallet`, `/v1/projects/{id}/estimate`) เท่านั้น — ห้ามใช้ค่า hardcode mock balance ใน production UI
7. **Scene Independence:** Retry ได้เฉพาะ Scene ที่ล้มเหลว ห้าม regenerate Scene ที่สำเร็จแล้ว
8. **No Fabricated Product Facts:** รองรับเฉพาะ `shopee.co.th` และ `s.shopee.co.th` ใน v1 (Thaimart นอก scope) หากดึงข้อมูลไม่สำเร็จให้แสดง error ที่ชัดเจน ห้ามเดาหรือสร้างสเปก/ราคา/สรรพคุณเอง และไม่มี manual product-entry fallback ใน v1
9. **Face Consent Only & Character-Only Library:** การอัปโหลดใบหน้าต้องมีความยินยอม (explicit face consent) และคลัง asset เก็บเฉพาะ Character เท่านั้น ไม่มีคลัง Scene/Style/Props
10. **No Analytics/Measurement in v1:** ไม่สร้างระบบวัดยอดวิว, retention, conversion หรือ affiliate link export
11. **Secrets & Security:** ห้าม commit API keys/secrets ลง repo, ห้าม log secrets, ต้องถือว่าข้อมูลจาก Shopee เป็น untrusted data (ป้องกัน SSRF และ Prompt Injection)

---

## 4. กติกาการทำงานของ Copilot (Coder Guardrails)

ทุกครั้งที่เริ่มทำ `TASK-XXX`:

1. **อ่านก่อนแก้:** อ่าน `AGENTS.md`, `docs/03-architecture.md` และ `docs/handoffs/TASK-XXX.md` ให้ครบก่อนลงมือเขียนโค้ด
2. **ทำตาม Scope เท่านั้น:** แก้ไข/สร้างเฉพาะไฟล์ที่ระบุในส่วน `Allowed Files / Scope` ของ `TASK-XXX.md` หากพบว่าต้องแก้ไฟล์อื่นเพิ่ม ให้หยุดและแจ้ง User/Antigravity ก่อน
3. **ห้าม Refactor นอกใบสั่งงาน:** ห้ามเปลี่ยนชื่อ route, เปลี่ยน JSON schema, เพิ่ม dependency ใหม่ หรือรื้อไฟล์ที่ไม่เกี่ยวกับ Task ปัจจุบัน
4. **ห้ามลบหรือแก้ Test ให้ผ่านแบบหลอก ๆ:** ต้องแก้ที่ root cause จริง และเขียน test ครอบคลุม Acceptance Criteria ของ Task นั้น
5. **ตรวจสอบก่อนส่งงาน (Mandatory Verification):** รันคำสั่งตรวจสอบที่ระบุใน `TASK-XXX.md` (เช่น `npm test`, `npm run typecheck`, `npm run build`, `go test ./...`, `go vet ./...` หรือรันผ่าน VS Code Tasks ใน `.vscode/tasks.json` เพื่อให้ live output อยู่ใน Terminal panel) และรายงานผลจริงทุกครั้ง **ห้ามอ้างว่า test ผ่านหากไม่ได้รันจริง**
6. **สรุปผลส่งมอบ (Handoff Report ลงใน Repo):** หลังจบ Task ให้เขียนรายงานฉบับเต็มลงในไฟล์ **`docs/handoffs/reports/TASK-XXX-report.md`** (ใช้คำว่า **"พร้อมให้ test" (`READY_FOR_TEST`)** หรือ `BLOCKED` — ห้ามรายงานว่า "เสร็จแล้ว" ก่อน User/QA ทดสอบผ่านจริง) โดยสรุป:
   - รายการไฟล์ที่เพิ่ม/แก้ไข
   - คำสั่งที่รันและผลลัพธ์จริง
   - หลักฐาน test ระหว่างรอบ (`screenshot` ทุก step + backend JSONL log กรองตาม `requestID`) เก็บไว้ที่ `.agent-evidence/` (gitignored ตาม `docs/LOGGING.md` หัวข้อ "Agent evidence workflow") — หาก `TASK-XXX.md` ระบุให้เก็บหลักฐานถาวรติด repo (เช่น QA record) ให้สรุปลง report หรือ commit เฉพาะ file ที่เลือก
   - ความเสี่ยง/ข้อจำกัดหรือสิ่งที่ต้องตัดสินใจต่อ (ถ้ามี)
   - ในแชทให้ตอบสั้น ๆ พร้อมระบุ path `docs/handoffs/reports/TASK-XXX-report.md` เพื่อให้ User/Antigravity เปิดอ่านตรงจาก Repo ได้เลย

---

## 5. ขั้นตอนการส่งมอบงาน (Workflow Loop)

```text
User อนุมัติแผน/Task
  → Antigravity ออกใบสั่งงาน docs/handoffs/TASK-XXX.md
  → Copilot (DeepSeek/GLM) อ่าน TASK-XXX.md → Implement + Test
  → Copilot เขียนรายงานส่งมอบลง docs/handoffs/reports/TASK-XXX-report.md + เก็บหลักฐาน test ใน .agent-evidence/ (gitignored)
  → Antigravity (SA + QA) อ่านรายงานจาก repo + หลักฐานใน .agent-evidence/ + รีวิวโค้ด/รันเช็คตาม docs/04-qa-test-plan.md
  → ผ่าน QA → อัปเดตสถานะ Task เป็น DONE → ออก TASK-(XXX+1)
```

---

## 6. คำสั่งมาตรฐานของ Repo (Baseline Commands)

```bash
# Web (React + TypeScript + Vite)
cd web && npm test
cd web && npm run typecheck
cd web && npm run build

# Backend (Go)
cd backend && CGO_ENABLED=0 go test ./...
cd backend && go vet ./...

# Worker (Cloudflare Workers)
node --test worker/test/*.test.mjs
```

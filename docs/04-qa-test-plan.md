# 04 — QA Strategy & Test Plan (QA)

> **Owner:** QA Lead (Antigravity)  
> **Version:** 2.0  
> **Last Updated:** 2026-12-25

---

## 1. QA Philosophy & Release Gate

ไม่มี Task ใดถือว่า `DONE` จนกว่าจะผ่าน **Verification Gate** ครบทุกข้อตามประเภทงาน:
- **Zero Regression:** Test suite เดิมทั้งหมดต้องผ่าน 100% (ปัจจุบันมี 5 Go tests แตกอยู่ ต้องซ่อมใน `TASK-001` ก่อนทำอย่างอื่น)
- **Evidence-Based Sign-off:** Copilot รัน command ทดสอบจริง (รองรับผ่าน VS Code Tasks ใน `.vscode/tasks.json` เพื่อให้ live output อยู่ใน Terminal panel), แนบผลจริงลง `TASK-XXX-report.md`, และเก็บหลักฐาน test ชั่วคราว (`screenshot` ทุก step + backend JSONL log ตาม `requestID`) ไว้ที่ `.agent-evidence/` (gitignored ตาม `docs/LOGGING.md` หัวข้อ "Agent evidence workflow") — Antigravity (QA) จะรีวิว `TASK-XXX-report.md`, `.agent-evidence/`, และ `git diff` พร้อมตรวจ Acceptance Criteria ทีละข้อ; หากต้องเก็บหลักฐาน QA ติด repo ถาวรให้ระบุไว้ใน `TASK-XXX.md` เพื่อสรุปลง report หรือ commit เฉพาะ file ที่เลือก
- **Financial & Product Invariants First:** เงินบาท integer satang, R2V-only, no image-gen, component edit isolation, single CTA, และ face consent ต้องมี Automated Test คุ้มครองเสมอ

---

## 2. Test Pyramid & Tooling

| ระดับการทดสอบ | Layer | เครื่องมือ | ขอบเขตที่ต้องครอบคลุม |
|---|---|---|---|
| **Unit Tests** | Backend (Go) | `CGO_ENABLED=0 go test ./...` | Money/Satang math, Pricing (480p/720p), CreativePlan v1.4 validation, Component edit isolation, Ledger reserve/capture/release/refund, Idempotency |
| **Adapter/Contract Tests** | Backend (Go) | `httptest.NewServer` mocks | OpenAI-Compat (Deploy.com), Higgsfield R2V submit/poll/upload, D1 State Store |
| **Worker Tests** | Cloudflare Worker | `node --test worker/test/*.test.mjs` | `/state/*` (wallet, plans, runs, projects, characters), `/provider-config` auth & error handling |
| **Unit & Component Tests** | Web (React/TS) | `vitest` (+ React Testing Library เมื่อเพิ่มใน Phase 1) | URL validators, Money formatter, CreativePlan mapper, CreativePreview single CTA & real wallet balance, Insufficient balance banner, ProductInput validation & Face Consent gate |
| **Static Analysis & Build** | All | `npm run typecheck`, `npm run build`, `go vet ./...` | Type safety, Zero unused/broken imports, Production bundle builds cleanly |
| **Manual / E2E QA** | Browser (Desktop + Mobile viewport) | Chrome/Brave + DevTools Mobile (`375×812`, `768×1024`, `1440×900`) | End-to-end journey: Open Shopee product page & switch to app (Auto-Sync) → Select Images → Create Preview → Edit Shot/Prompt → Refine → Confirm & Generate → Poll → Retry Failed Scene → Video Result + Receipt → Wallet Top-up |

---

## 3. Critical Test Matrix (Must Pass Before Launch)

### A. Product Input & Extraction
| ID | Test Case | Expected Result |
|---|---|---|
| **QA-PI-01** | ผู้ใช้เปิดหน้าสินค้า `shopee.co.th` ค้างไว้แล้วสลับกลับมาที่แอป | แอปดึงชื่อและรูปสินค้าเข้ามาแสดงอัตโนมัติโดยไม่ต้องวางลิงก์ และไม่มี raw hash ทับรูป |
| **QA-PI-02** | ยังไม่ได้เปิดหน้าสินค้า Shopee หรือเปิดโดเมนอื่น (เช่น `thaimart.com`) | หน้า Product Input แสดง Waiting State พร้อมคำแนะนำ 2 ขั้นตอน ไม่ดึงข้อมูลจากโดเมนที่ไม่รองรับ |
| **QA-PI-03** | เปิดแอปโดยไม่ได้ติดตั้ง Chrome Extension | เข้าหน้า `/wallet`, `/projects`, `/characters` ได้ปกติ; หน้า `/create` แสดง non-blocking helper banner แทนการล็อกทั้งแอป |
| **QA-PI-04** | เลือกโหมด "ใช้รูปใบหน้าของฉัน" แต่ไม่ติ๊ก Face Consent | กด "สร้าง Creative Preview" ไม่ได้ และแสดงข้อความเตือนชัดเจน |
| **QA-PI-05** | อัปโหลดรูปสินค้าเพิ่มเติมผ่าน Presigned URL | เรียก `POST /v1/uploads/image` → PUT รูปสำเร็จ → รูปปรากฏใน Reference Grid และส่งต่อไปยัง Creative Preview |
| **QA-PI-06** | ตรวจโควตา Product Reference Image (`min 1 / max 49`) | เมื่อเลือก `0` รูป → แสดงคำเตือนและ disable ปุ่มสร้าง Prompt; เมื่อเลือกครบ `49` รูป → ล็อกไม่ให้เลือก/อัปโหลดรูปสินค้าเพิ่ม (กัน 1 ช่องให้ Character Sheet จากลิมิต API 50 รูป) |

### B. Creative Preview (Structured Happy Wan Video Prompt Studio) & Single CTA
| ID | Test Case | Expected Result |
|---|---|---|
| **QA-CP-00** | กด `"สร้าง Video Prompt"` หรือสั่ง AI Refine (จำลอง latency 30–90s / timeout) | เปลี่ยนเข้า `AiThinkingView` (หรือ inline refine thinking banner) ทันที พร้อม elapsed timer ที่เดินสด, 4-stage stepper, ปุ่ม `"ยกเลิก"` ที่ abort request และคืนหน้าจอเดิมสะอาด, และหาก timeout แสดงปุ่ม Retry โดยคงรูป/brief เดิมครบ |
| **QA-CP-01** | โหลด Happy Wan Prompt มาตรฐานใน `/projects/:id/preview` | Parser แยก Overview (รวมฉาก & ตัวละคร), `@Image` Reference Mapping, และ `Shot 1..N` (พร้อมบทพูดภาษาไทย); **ไม่แสดงการ์ดกฎเทคนิคหรือ `Negative Prompt` ใน Structured View** แต่ยังคงอยู่ในโหมด Raw Prompt ครบ 100% และทนต่อการ Refresh หน้าเว็บ |
| **QA-CP-02** | Prompt จาก AI มีรูปแบบหัวข้อไม่ตรงมาตรฐาน | ระบบ fallback ไปแสดง **Raw Prompt** อย่างปลอดภัยโดยไม่ crash หรือทำให้ข้อมูลหาย |
| **QA-CP-03** | แก้ไขบทพูดภาษาไทยเฉพาะ Shot 1 ใน Structured View แล้วสลับไป Raw Prompt | ข้อความ Shot 1 ใน Raw Prompt อัปเดตตรงกัน 100%, Shot อื่นและ Guardrails ไม่ถูกเขียนทับ, Revision เพิ่ม +1 |
| **QA-CP-04** | แก้ไข `@Image` หรือตรวจสอบ Reference Mapping Strip | แสดง Thumbnail รูปสินค้าจริงคู่กับ `@Image1`, `@Image2`, ... พร้อมคำอธิบาย Retain / Ignore อย่างถูกต้อง |
| **QA-CP-05** | กด Undo หลังแก้ไข Shot หรือหลัง AI Refine | ย้อนกลับข้อความและ Revision ก่อนหน้าได้อย่างถูกต้อง |
| **QA-CP-06** | กด AI Feedback Refine (หรือ Quick Chip) **ทั้งในโหมด Structured และ Raw Prompt** | การ์ด AI Refine แสดงและทำงานได้ทั้ง 2 โหมด, เรียก `POST /v1/projects/:id/refine`, ได้ Prompt revision ใหม่ที่ยัง valid และกด Undo กลับได้ |
| **QA-CP-07** | เปลี่ยน Resolution (`480p` ↔ `720p`) หรือ Duration (`2–45s`) และตรวจ Wallet | ยิง `GET /v1/projects/:id/estimate` และแสดง **ยอดเงินจริงจาก `/v1/wallet`** (ห้าม hardcode ฿250); ถ้ายอดไม่พอแสดง Alert ขาดอีกกี่บาท + ปุ่ม `"เติมเงินแล้วกลับมาหน้านี้"` และ disable ปุ่ม Generate |
| **QA-CP-08** | ยอดเงินเพียงพอ กด **"ยืนยันและเริ่ม Generate"** | มีปุ่มยืนยัน **ปุ่มเดียว** กดครั้งเดียว backend approve (ถ้ายัง draft) + reserve + submit R2V และนำทางไป `/projects/:id/runs/:runId` |
| **QA-CP-09** | ตรวจ **2-Layer Prompt Preflight QA** (ทั้งใน Structured และ Raw Prompt) | Layer 1 instant lint จับความยาว >25,000 ตัวอักษร, `@ImageN` ที่ไม่มีรูปจริง, หรือ timestamp ขาดช่วงทันที; Layer 2 async Critic QA (`POST /v1/projects/:id/qa-check`) แสดงสถานะ Traffic Light ชี้เป้าถึง Shot พร้อมปุ่ม 1-Click Auto-Fix และ cache ตาม `(projectId, revision)` |

### C. R2V Generation, Retry & Result
| ID | Test Case | Expected Result |
|---|---|---|
| **QA-GEN-01** | ส่ง Generate โดยไม่มี Product Reference Image, เกิน `49` รูปสินค้า, หรือรวม `image_urls` เกิน `50` รูป | Backend ปฏิเสธด้วย error ก่อนเรียก Higgsfield (ห้าม fallback ไป Text-to-Video) |
| **QA-GEN-02** | ตรวจสอบ Network Calls ทั้งหมดใน v1 | ไม่มี call ไปยัง Image Generation endpoint ใด ๆ |
| **QA-GEN-03** | Generation อยู่ในสถานะ `submitted` / `processing` | หน้า Progress poll อัตโนมัติเป็นระยะจนทุก Scene เป็น terminal state และทนต่อการ Refresh หน้าเว็บ |
| **QA-GEN-04** | Scene 1 สำเร็จ, Scene 2 ล้มเหลว → กด Retry Scene 2 | แจ้งค่าใช้จ่ายเพิ่มก่อนกด, Retry เฉพาะ Scene 2, Scene 1 ยังใช้ output เดิมไม่ถูกสร้างซ้ำ |
| **QA-GEN-05** | งานเสร็จสมบูรณ์ → เปิดหน้า `/projects/:id/result` | แสดง `<video>` player เล่นวิดีโอจริง, ปุ่มดาวน์โหลด, และ Receipt ตัวเลขจริงจาก Run/Ledger (Estimate, Actual, Refunded) |

### D. Financial & Security Invariants
| ID | Test Case | Expected Result |
|---|---|---|
| **QA-FIN-01** | Top-up ต่ำกว่า ฿100 (`9999` satang) | Backend คืน `422 invalid_amount` |
| **QA-FIN-02** | ยิง `confirm-and-generate` พร้อมกัน 2 requests แย่งยอดเงินเดียวกัน | มีเพียง 1 request ที่จองสำเร็จ อีก request คืน `402 insufficient_funds` ไม่มี overspend |
| **QA-FIN-03** | ส่ง `idempotencyKey` ซ้ำสำหรับ Top-up หรือ Confirm-and-Generate | ไม่เติมเงินซ้ำ และไม่สร้าง Run/ตัดเงินซ้ำ |
| **QA-FIN-04** | User B พยายามเข้าถึง/แก้ Project, Plan, Run หรือ Character ของ User A | Backend ปฏิเสธ (`403` / `404`) |
| **QA-FIN-05** | Restart Go API แล้วเปิดดู Wallet, Projects, Plans, Runs | ข้อมูลทั้งหมดยังอยู่ครบ (โหลดจาก D1 State API) |

---

## 4. Baseline Test Status (Updated After TASK-015 — 2026-12-26)

| Suite | Command | Status ล่าสุด | หมายเหตุ |
|---|---|---|---|
| Web Unit Tests | `cd web && npm test` | **PASS** (87/87, 10 files) | เพิ่ม tests สำหรับ schema v2.0, duration/character params, HappyWan assembler parser, และ character-slot lint (`TASK-015`) |
| Web Typecheck & Build | `cd web && npm run typecheck && npm run build` | **PASS** | Vite production build clean |
| Backend Go Tests | `cd backend && CGO_ENABLED=0 go test ./... && go vet ./...` | **PASS** | ลบ dead `adapter/product` และ `cmd/poc` แล้ว (`TASK-012`); `go test -count=1 ./...` และ `go vet ./...` ผ่าน |
| Worker Tests | `node --test worker/test/*.test.mjs` | **PASS** (16/16) | เพิ่ม test `GET /provider-config` สำหรับ LLM tuning vars ใหม่ และ token auth (`TASK-014`) |
| CI Workflows | `.github/workflows/` | **READY** | `web-ci.yml`, `worker-ci.yml`, `backend-ci.yml` configured; verify first run on GitHub Actions after push |

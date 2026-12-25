# AffiliateVideo

AI Affiliate Creative Studio — แปลงหน้าสินค้า Shopee ให้เป็น Creative Plan ที่ผ่านการรีวิว และวิดีโอ Affiliate Reels สั้น ๆ ด้วย Reference-to-Video

> ชื่อโปรเจกต์นี้เป็นชื่อชั่วคราวเพื่อการทำงานเท่านั้น ยังไม่ได้เลือกชื่อแบรนด์จริง

## Non-negotiable product principles (v1)

- **AI เป็น Creative Director:** AI วิเคราะห์สินค้าและตัดสินใจว่าจะขายสินค้าอย่างไรและสร้างวิดีโออย่างไร
- **Creative Preview First (Structured Happy Wan Video Prompt Studio):** ห้ามสั่ง Video Generation โดยไม่ผ่านหน้า Creative Preview ซึ่งแสดง Happy Wan Video Prompt ในรูปแบบ Structured View (โหมดอ่านง่าย) เป็นค่าเริ่มต้น — กฎเทคนิค (`Object & Physics Locks`, `Action–Speech Lock`) และ `Negative Prompt` ถูกเก็บและส่งเข้า Happy Wan ครบ 100% แต่แสดงเฉพาะในโหมด Raw Prompt
- **Single Explicit Confirmation CTA:** ปุ่มหลักบนหน้า Creative Preview มีปุ่มเดียวชื่อ **"ยืนยันและเริ่ม Generate"** (อนุมัติแผน + ยืนยันราคาในขั้นตอนเดียว)
- **R2V Only — No T2V Fallback, No Image Generation in v1:** ใช้ Reference-to-Video (Higgsfield `alibaba/happy-wan/reference-to-video`) เท่านั้น บังคับโควตารูปอ้างอิง **1–49 รูปสินค้า + 1 ช่อง Character Sheet = สูงสุด 50 `image_urls`** ตาม Happy Wan API spec
- **Component-Level Editing Isolation:** การแก้ส่วนใดส่วนหนึ่งของ Prompt ต้องไม่เขียนทับส่วนอื่น และรักษา Revision/Undo history เสมอ
- **Backend Financial Authority & Integer Satang:** เงินทั้งหมดเป็น THB เก็บแบบ integer satang (฿100 = `10000`) ห้ามใช้ floating-point คำนวณเงิน — Client อ่านยอดจาก Backend (`/v1/wallet`, `/v1/projects/{id}/estimate`) เท่านั้น ขั้นต่ำเติมเงิน **฿100** ไม่มี credit/token packs หรือ subscription
- **Zero-Paste Shopee Auto-Sync:** ดึงข้อมูลสินค้าผ่าน Chrome Extension จากหน้า Shopee ที่เปิดค้างไว้ (รองรับเฉพาะ `shopee.co.th` และ `s.shopee.co.th` ใน v1) — ห้ามเดาหรือสร้างสเปก/ราคา/สรรพคุณเอง
- **Face Consent Only & Character-Only Library:** การอัปโหลดใบหน้าต้องมีความยินยอมแบบ explicit และคลัง asset เก็บเฉพาะ Character เท่านั้น (ไม่มี Scene/Style/Props)
- **No Analytics/Measurement in v1:** ไม่สร้างระบบวัดยอดวิว, retention, conversion หรือ affiliate link export
- **Responsive Web is the primary v1 target:** Android/Flutter (`app/`) เป็น port ในอนาคต (frozen in v1)

## Stack (v1)

| ส่วน | เทคโนโลยี |
|---|---|
| Web client | React 19 + TypeScript + Vite (`web/`) |
| Shopee extraction | Chrome Extension (`extension/`) — zero-paste auto-sync |
| API & Orchestration | Go (`backend/`) |
| Data & Secrets layer | Cloudflare Worker + D1 (`worker/`) — ADR-01 |
| Creative LLM | Deploy.com OpenAI-compatible (DeepSeek / GLM) |
| Video generation | Higgsfield `alibaba/happy-wan/reference-to-video` (R2V) |
| Future Android port | Flutter (`app/`) — frozen in v1 |

## Documentation (Single Source of Truth)

- [AGENTS.md](AGENTS.md) — กติกาการทำงานร่วมกันและขอบเขตที่ห้ามละเมิด
- [00 — Project Brief](docs/00-project-brief.md) — เป้าหมายธุรกิจ, Scope, Roadmap
- [01 — Requirements](docs/01-requirements.md) — Functional & Non-Functional Requirements
- [02 — UX/UI Spec](docs/02-ux-ui-spec.md) — UX flow, Design System, Screen specs
- [03 — Architecture](docs/03-architecture.md) — สถาปัตยกรรม, ADR, API & State contracts
- [04 — QA Test Plan](docs/04-qa-test-plan.md) — มาตรฐานการทดสอบ, Test matrix, Exit criteria
- [Logging](docs/LOGGING.md)
- [Legacy Reference Archive](docs/archive/README.md) — เอกสารประวัติเดิม (ไม่ใช่ Source of Truth)

## Quick Verification Commands

```bash
# รัน test ทั้ง 3 stack (Backend Go + Web Vitest + Worker Node)
make test

# Lint / typecheck ทั้งหมด
make lint

# Build เว็บสำหรับ production
cd web && npm run build

# รัน dev server (Brave + Extension) และ Go API
make dev-web
make dev-backend
```

## Prototype

`prototype/index.html` เป็นตัวอย่าง UX/UI เชิงอธิบายเท่านั้น ไม่ใช่ production app — mock data, ราคา และ interaction ในไฟล์นี้ไม่ใช่ acceptance criteria

## Status

แผนรื้อปรับปรุง Phase 0–6 เสร็จสมบูรณ์: test baseline เขียว, Design System + Unified App Shell, Structured Happy Wan Prompt Studio, Zero-Paste Product Input + Auto-Poll + Real Video Result, D1 Persistence + Quota Invariant + Layer 2 Critic QA, Projects & Characters APIs, และ Frontend Integration แบบ URL-first ตรวจสอบ API และราคาของ provider ปัจจุบันก่อนใช้งาน production เสมอ

# 00 — Project Brief (PM)

> **Owner:** PM (Antigravity)  
> **Project:** `AffiliateVideo` (Working Name)  
> **Version:** 2.0 (Revamp Baseline)  
> **Last Updated:** 2026-12-25

---

## 1. Executive Summary

**AffiliateVideo** คือ **AI Affiliate Creative Studio** แบบ Responsive Web-First (มือถือ + เดสก์ท็อป) สำหรับผู้ใช้ทั่วไปและ Affiliate Creator ที่ไม่จำเป็นต้องรู้ Prompt Engineering

ผู้ใช้เพียงเปิดหน้าสินค้า Shopee Thailand ค้างไว้ แล้วสลับกลับมาที่แอป ระบบจะดึงข้อมูลและรูปสินค้าเข้ามาให้อัตโนมัติ (ไม่ต้องก๊อปปี้หรือวางลิงก์) → AI ทำหน้าที่เป็น **Creative Director & Prompt Engineer** สร้าง **Happy Wan Video Prompt** ฉบับพร้อมถ่ายทำให้ตรวจสอบในหน้า **Creative Preview (Structured Happy Wan Video Prompt Studio)** → ผู้ใช้ดูภาพอ้างอิงจับคู่ `@Image`, ตรวจ Shot Timeline และแก้บทพูดภาษาไทยเฉพาะจุดได้ง่าย (หรือสลับเป็น Raw Prompt ได้ 1-Click) → เห็นราคาชัดเจนเป็นบาท (THB) → กด **"ยืนยันและเริ่ม Generate"** ครั้งเดียว → ระบบหัก/จองเงินจาก Prepaid THB Wallet และสร้างวิดีโอด้วย **Reference-to-Video (R2V)** → ส่งมอบวิดีโอพร้อมใบเสร็จ (Receipt)

**ขอบเขตของแอปจบที่การส่งมอบวิดีโอ** การนำวิดีโอไปโพสต์หรือวัดผล Conversion/Views อยู่นอกขอบเขต v1

---

## 2. Target Users & Core Value Proposition

- **Primary Persona:** แม่ค้าออนไลน์ / Affiliate Creator / ผู้ใช้ทั่วไปที่ขายของ Shopee บนมือถือหรือคอมพิวเตอร์ ต้องการคลิปสั้นแนวตั้ง `9:16` ที่ดูเป็นธรรมชาติ ไม่ขายตรงแข็ง ๆ และไม่อยากเขียน Prompt ยาว ๆ เอง
- **Core Value:**
  1. **Zero Prompt Engineering Required:** AI คิด Creative Plan เป็นภาษาคนเข้าใจง่ายก่อนสร้างวิดีโอจริง (มีโหมด Advanced สำหรับคนที่อยากดู/แก้ Prompt ตรง ๆ)
  2. **Predictable Cost in THB:** เติมเงินกระเป๋าเงินบาท (ขั้นต่ำ ฿100) เห็นค่าใช้จ่ายประมาณการก่อนกดสร้าง จองเงิน-ตัดตามจริง-คืนส่วนต่างอัตโนมัติ
  3. **Product & Character Fidelity:** ใช้ภาพสินค้าจริงจาก Shopee และ (ถ้าเลือก) รูปใบหน้าตัวละครของผู้ใช้เข้า R2V โดยตรง ไม่ใช้ T2V ลอย ๆ

---

## 3. Product Scope (v1 MVP)

### In-Scope (ต้องทำให้ครบและใช้งานได้จริงใน v1)
- **Web App (Primary Target):** React + TypeScript + Vite รองรับทั้ง Mobile Browser และ Desktop Browser
- **Product Input:** Auto-Sync จากหน้าสินค้า Shopee ที่เปิดค้างไว้ (Web ผ่าน Chrome Extension, Android ผ่าน native bridge) — ไม่ต้องมีช่องวางลิงก์ในหน้า UI (ระบบยังคงตรวจสอบโดเมน `shopee.co.th` / `s.shopee.co.th` ภายใน snapshot เพื่อความปลอดภัย) → เลือกรูป Reference (รองรับเพิ่มรูปผ่าน Presigned Upload) → ระบุ Brief (ไม่บังคับ) → เลือก Character (AI / Upload + Face Consent / Saved Character)
- **Creative Preview (Structured Happy Wan Video Prompt Studio):** แสดง **Happy Wan Video Prompt** แบบจัดระเบียบอ่านง่ายเป็นค่าเริ่มต้น (Overview รวมฉาก & ตัวละคร, Visual `@Image` Reference Mapping คู่กับรูปจริง, Shot-by-Shot Timeline พร้อมไฮไลต์บทพูดภาษาไทยและแก้เฉพาะช็อตได้ — ไม่แสดงการ์ดกฎเทคนิคหรือ `Negative Prompt` ในโหมด Structured เพราะเป็นกฎระดับ App+LLM ที่ยังเก็บไว้ครบและดู/แก้ได้ใน Raw Prompt) + ปุ่มสลับ **Structured View ↔ Raw Prompt** แบบ sync กัน 100% + **2-Layer Prompt Preflight QA** + **AI Feedback Refine** (แสดงทั้ง 2 โหมด) + ตั้งค่า 480p/720p และความยาว 2–45 วินาที + Cost Estimate & ยอด Wallet จริง + ปุ่มเดียว **"ยืนยันและเริ่ม Generate"**
- **R2V Generation & Result:** เชื่อม Higgsfield (`alibaba/happy-wan/reference-to-video`) ผ่าน Backend, ติดตามสถานะราย Scene แบบ real-time polling, Retry เฉพาะ Scene ที่พัง, หน้า Result เล่นวิดีโอจริง + ดาวน์โหลด + แสดง Receipt จริงจาก Ledger
- **Prepaid THB Wallet:** ยอดเงินจริงจาก Backend (integer satang), ขั้นต่ำเติมเงิน ฿100, Atomic Reserve/Capture/Release, ประวัติธุรกรรม
- **Secondary Destinations (Functional):** Projects List (ดูประวัติ/เปิดทำต่อ), Character Library (อัปโหลด/ดู/เปลี่ยนชื่อ/ลบ พร้อม Face Consent), Wallet

### Out-of-Scope (ห้ามทำใน v1)
- Image Generation APIs หรือสร้างภาพ Reference/Storyboard ด้วย AI *(หมายเหตุ v2 Roadmap: Paid AI Image Cleanse / Missing-Angle Generation แบบหักจาก THB Wallet บวก Margin เก็บไว้ทำใน v2 หลัง v1 นิ่ง — ใน v1 ใช้ **Client-Side Canvas Cropper (฿0)** + **Vision LLM Image Readiness & Missing Angle Suggestions** เท่านั้น)*
- Thaimart หรือ Marketplace อื่นนอกเหนือจาก Shopee TH
- Manual product-entry fallback
- Home/Dashboard, หน้า Product Analysis แยก, หน้า References แยก, หน้า Confirm แยก
- คลัง Asset อื่นนอกเหนือจาก Character (ไม่มีคลัง Scene/Style/Props/Product)
- Analytics, Views/Retention/Conversion Tracking, Auto-publish, Caption/Affiliate-link package
- Credit/Token packs, Subscriptions, FX conversion
- Flutter Android/iOS Port (`app/`) — เก็บไว้ทำหลัง Web v1 นิ่ง

---

## 4. สถานะปัจจุบันและเหตุผลที่ต้องรื้อปรับปรุง (Why Revamp Now?)

จากการตรวจสอบ Repo ณ วันที่ 2026-12-25 พบว่าโปรเจกต์มีการพัฒนาแบบผสมหลายรอบจนเกิดความคลาดเคลื่อนสำคัญ:
1. **Architecture & Persistence ครึ่ง ๆ กลาง ๆ:** Backend ใช้ D1 เฉพาะ Wallet แต่ Creative Plans & Generation Runs ยังเป็น In-Memory (รีสตาร์ทแล้วหาย), ไม่มี API สำหรับ Projects/Characters และมี Unit Tests พัง 5 ตัวใน `generation`
2. **UX/UI หลุดจากประสบการณ์ใช้งานจริง:** หน้า `CreativePreviewScreen` โยน Happy Wan Prompt ยาวหลายพันคำใส่ `<textarea>` monospace เปล่า ๆ โดยไม่มีการจัดโครงสร้างหรือจับคู่ `@Image` กับรูปจริง, ปุ่มยืนยันแตกเป็น 2–3 จังหวะขัดหลัก Single CTA, ยอดเงิน Wallet ใน Preview ถูก hardcode เป็น `฿250`, และ `ExtensionGate` บล็อกการเข้าใช้งานทั้งแอปแม้จะเข้าไปดู Wallet/Projects
3. **หน้าจอสำคัญยังเป็น Mock/Stub:** `VideoResultScreen` ฮาร์ดโค้ดใบเสร็จและไม่มี `<video>` player, `ProjectsScreen` และ `CharacterLibraryScreen` ว่างเปล่า, `ProductInputScreen` เลือกอัปโหลด/ใช้ตัวละครที่บันทึกไว้ไม่ได้จริง
4. **Frontend Codebase & CSS ขาดโครงสร้าง:** `styles.css` ยาว 1,010 บรรทัดรวมทุกอย่าง, ไม่มี Design System/UI primitives, ไม่มี route params (`/projects/:id/...`) ทำให้รีเฟรชหน้าแล้วข้อมูลหาย

---

## 5. แผนการรื้อปรับปรุงแบบเป็นลำดับขั้น (Revamp Roadmap — UX/UI-First After Phase 0)

| Phase | ชื่อ Phase | เป้าหมายหลัก | Outcome ที่วัดผลได้ |
|---|---|---|---|
| **Phase 0** | **Baseline Stabilization & Cleanup (`TASK-001`)** | ซ่อม 5 Go tests ที่พังใน `generation`, แก้ duplicate `test:` ใน `Makefile`, แก้ `stateDB(env).batch` ใน `worker/src/state.js` + test, แก้ข้อความ error เก่า `DEEPSEEK_API_KEY` → `LLM_API_KEY` | `go test`, `npm test`, `typecheck`, `worker test` เขียว 100% |
| **Phase 1** | **Visual Design System & Unified App Shell (`TASK-002`)** | วาง Design Tokens (`Warm Editorial Studio`), โหลด `Noto Sans Thai`, สร้าง UI Primitives (`web/src/shared/ui/`), SVG Icons, 4-Step Creation Stepper, Unified Desktop Sidebar + Wallet Pill, เปลี่ยน Global `ExtensionGate` เป็น non-blocking contextual banner | โครงสร้าง Frontend แยกชั้นชัดเจน, Responsive สวยทั้ง Mobile & Desktop |
| **Phase 2** | **Structured Happy Wan Video Prompt Studio (`TASK-003`)** | สร้าง bidirectional parser/serializer (`happyWanPromptParser.ts`), Overview รวมฉาก/ตัวละคร, Visual `@Image` Mapping, Shot-by-Shot Timeline พร้อมแก้บทพูดภาษาไทยเฉพาะช็อต, **Layer 1 Prompt Preflight Lint + โครงการ์ด QA**, 1-Click Raw Prompt Toggle, **AI Feedback Refine Chips (แสดงทั้ง 2 โหมด)**, Real Wallet Balance และปุ่มเดียว `"ยืนยันและเริ่ม Generate"` | รีวิวและแก้ Happy Wan Prompt ยาว ๆ ได้ง่ายใน 10 วินาที ไม่มีค่า mock balance |
| **Phase 3** | **Product Input, Progress & Video Result UX Revamp (`TASK-004`)** | คลีนหน้า Product Input (เอา hash overlay ออก, เพิ่มปุ่มอัปโหลดรูปผ่าน `/v1/uploads/image`, Character Upload + Face Consent, Loading Stepper), เพิ่ม auto-poll loop ใน Generation Progress และสร้างหน้า Result เล่น `<video>` จริง + Receipt จริง | E2E Creation Flow สวยงามและทำงานครบทุกสถานะ |
| **Phase 4** | **Backend D1 Persistence & Missing Core APIs (`TASK-005`)** | เชื่อม Creative Plans และ Generation Runs เข้า D1 State API; เพิ่ม **Layer 2 Critic LLM QA (`POST /v1/projects/{id}/qa-check`) + 1-Click Auto-Fix**; เพิ่มตาราง & API สำหรับ Projects และ Characters CRUD + Face Consent; ใส่ Auth/Ownership middleware; ปรับ `confirm-and-generate` รองรับ auto-approve draft | รีสตาร์ท Backend หรือรีเฟรชหน้าเว็บแล้วข้อมูลไม่หาย และตรวจ QA ฟิสิกส์ได้จริง |
| **Phase 5** | **Secondary Screens Polish (`TASK-006`)** | เติมหน้า Projects List (ค้นหา/กรอง/เปิดทำต่อ), Character Library (อัปโหลด/ดู/เปลี่ยนชื่อ/ลบ) และ Wallet Top-up UX (`returnTo` flow) ให้ใช้งานได้จริงครบวงจร | ทุกแท็บใน Navigation ใช้งานได้จริง ไม่มี stub/empty placeholder |
| **Phase 6** | **QA Hardening, CI Workflows & Production Readiness (`TASK-007`)** | เพิ่ม GitHub Actions CI, Component & Concurrency/Idempotency tests, Archive เอกสารเก่าลง `docs/archive/`, Smoke test กับ Deploy.com + Higgsfield | ผ่านเกณฑ์ QA Release Gate ใน `docs/04-qa-test-plan.md` |

---

## 6. Success Metrics (v1 Launch Readiness)

- **Reliability:** Test suite (Web + Backend + Worker) ผ่าน 100% บนทุก PR/Task; ไม่มีข้อมูลหายเมื่อ reload หน้าเว็บหรือ restart API
- **UX Clarity:** ผู้ใช้ทั่วไปสามารถเปิดหน้าสินค้า Shopee แล้วสลับกลับมาที่แอป → ตรวจ Creative Preview → กด Generate ได้ภายใน ≤ 3 นาที โดยไม่ต้องเข้าใจคำศัพท์เทคนิคของ R2V
- **Financial Safety:** 0 floating-point errors, 0 double-charge/overspend ภายใต้ concurrent requests, ยอดเงินทุกหน้าตรงกับ Backend Ledger 100%

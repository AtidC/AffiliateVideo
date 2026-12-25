# 01 — Business & Functional Requirements (BA)

> **Owner:** BA (Antigravity)  
> **Version:** 2.0  
> **Last Updated:** 2026-12-25

---

## 1. Business Rules (กฎธุรกิจหลัก)

| ID | กฎธุรกิจ | เงื่อนไขบังคับ |
|---|---|---|
| **BR-01** | Supported Product Sources | v1 ยอมรับ snapshot/URL เฉพาะจาก `https://shopee.co.th/...`, `https://www.shopee.co.th/...` และ `https://s.shopee.co.th/...` เท่านั้น (ตรวจสอบภายใน product snapshot เพื่อความปลอดภัย; โดเมนอื่นรวมถึง `thaimart.com` ต้องละเว้น/ปฏิเสธอย่างชัดเจน) |
| **BR-02** | No Fabricated Facts | ห้ามแต่งข้อมูลสินค้า (ราคา, ส่วนลด, ส่วนผสม, ใบรับรอง, สรรพคุณ) เมื่อดึงข้อมูลไม่ได้ให้แสดง Error State ที่ชัดเจน และไม่มีหน้ากรอกข้อมูลสินค้าด้วยมือ (manual entry) ใน v1 |
| **BR-03** | Creative Preview Gate | การดึงข้อมูลสินค้าและสร้าง Creative Preview ห้ามเริ่ม Video Generation อัตโนมัติ ต้องให้ผู้ใช้ตรวจแผนและเห็นราคาประมาณการก่อนเสมอ |
| **BR-04** | Single Confirmation CTA | การอนุมัติแผนครีเอทีฟและการยืนยันราคาเกิดขึ้นพร้อมกันผ่านปุ่มหลักปุ่มเดียวชื่อ **"ยืนยันและเริ่ม Generate"** |
| **BR-05** | R2V Only / No Image Gen | ห้ามเรียก Image Generation API ใน v1 และห้าม fallback ไป Text-to-Video ต้องมี **Product Reference Image อย่างน้อย 1 รูป และสูงสุด 49 รูป** (`1–49` รูปสินค้า + กัน `1` ช่องไว้สำหรับ Character Sheet Reference Image = รวมสูงสุด `50` `image_urls` ตาม Happy Wan API spec) |
| **BR-06** | Component Edit Isolation | การแก้ Component หนึ่งต้องสร้าง Revision ใหม่โดยไม่เขียนทับค่าหรือ version ของ Component อื่น; Revision ที่อนุมัติแล้วต้อง Immutable (แก้ไขไม่ได้ ต้องสร้าง Draft ใหม่) |
| **BR-07** | Cash Wallet (THB Satang) | ใช้เงินบาท (THB) เก็บแบบ integer satang เท่านั้น ขั้นต่ำเติมเงิน ฿100 (`10000` satang) ไม่หมดอายุ ไม่มีแพ็กเกจเครดิต/เหรียญ ไม่มี Subscription ไม่แปลง FX ใน v1 |
| **BR-08** | Reserve / Capture / Release | เมื่อยืนยัน Generate: Backend ตรวจยอด → จองเงินแบบ Atomic → สั่งสร้างวิดีโอ → เมื่อจบงาน ตัดเงินตามจริงเฉพาะ Scene ที่สำเร็จ → คืนส่วนต่างกลับสู่ Available Balance |
| **BR-09** | Scene Retry Isolation | หากมีบาง Scene ล้มเหลว ต้องเก็บผลลัพธ์ของ Scene ที่สำเร็จไว้ และให้ Retry เฉพาะ Scene ที่ล้มเหลว โดยแจ้งค่าใช้จ่ายเพิ่มก่อนกด Retry |
| **BR-10** | Face Consent & Privacy | การอัปโหลดรูปใบหน้าต้องบังคับติ๊กยินยอม (Explicit Face Consent) พร้อมคำอธิบายการประมวลผล/ส่งต่อ Provider/การเก็บรักษาและการลบ; คลัง Asset เก็บเฉพาะ Character เท่านั้น |
| **BR-11** | Video Format & Model Limits | v1 ล็อกอัตราส่วน `9:16` แนวตั้ง; รองรับความละเอียด `480p` และ `720p`; ความยาว `2–45` วินาที; เปิด native audio เป็นค่าเริ่มต้น; **`image_urls` สูงสุด 50 รูป** (App จำกัด **Product Reference Image 1–49 รูป** + กัน **1 ช่องสำหรับ Character Sheet**) อ้างอิงสเปก: `https://docs.higgsfield.ai/docs/models/happy-wan/reference-to-video` และ `https://www.alibabacloud.com/help/en/model-studio/happywan-video-generation-prompt-guide` |
| **BR-12** | No Analytics in v1 | ห้ามสร้างระบบติดตามยอดวิว, retention, conversion หรือแพ็กเกจลิงก์ Affiliate |

---

## 2. Functional Requirements (FR)

### FR-01: Product Input & Reference Selection
- **FR-01.1 Auto-Sync from Active Shopee Page (Zero-Paste UX):**
  - ผู้ใช้เปิดหน้าสินค้า Shopee ค้างไว้ แล้วสลับกลับมาที่ AffiliateVideo — แอปจะดึง product snapshot (`title`, `description`, `images`, `shopId`, `itemId`, `url`) เข้ามาอัตโนมัติ (Web ผ่าน Chrome Extension, Android ผ่าน native bridge) **โดยไม่ต้องมีช่องวางลิงก์ในหน้า UI**
  - แสดงสถานะชัดเจน 2 แบบ: **Waiting / Listening State** (คำแนะนำ 2 ขั้นตอน: เปิดหน้าสินค้า Shopee ค้างไว้ → สลับกลับมาที่แอป) และ **Synced Product State** (แถบสถานะสีเขียวพร้อมข้อมูลและรูปสินค้า + คำแนะนำว่าหากต้องการเปลี่ยนสินค้าให้เปิดหน้าสินค้าใหม่บน Shopee แล้วสลับกลับมา)
  - ระบบยังคงตรวจสอบโดเมนของ snapshot URL ภายใน (`shopee.co.th` / `s.shopee.co.th`) และมี sequence guard กัน race condition เมื่อสลับสินค้าเร็ว ๆ
- **FR-01.2 Extraction Bridge & Non-Blocking Extension:**
  - บน Desktop Browser ที่มี Chrome Extension สามารถรับ snapshot จากแท็บ Shopee หรือดึงผ่าน Extension ได้
  - **ห้ามบล็อกการเข้าถึงหน้า Wallet, Projects, Characters** หากยังไม่มี Extension ให้แสดง Banner/Guide เฉพาะจุดในหน้า Product Input แทน Full-Screen Blocking Gate
- **FR-01.3 Reference Image Selection & Extra Upload:**
  - แสดงรูปสินค้าที่ดึงได้ใน Grid ที่สะอาดตา (ไม่แสดงชื่อไฟล์ hash ทับรูป) แตะดูรูปขยายได้ (Gallery/Zoom) และเลือก/ยกเลิกเป็น Reference Image ได้
  - แสดงตัวนับจำนวนรูปที่เลือกชัดเจน: `"เลือกแล้ว X / 49 รูป (บังคับอย่างน้อย 1 รูป · กัน 1 ช่องสำหรับ Character Sheet)"` และป้องกันการเลือกหรืออัปโหลดรูปสินค้าเกิน **49 รูป** (ตาม API spec สูงสุด 50 `image_urls` โดยกัน 1 ช่องให้ Character Sheet)
  - รองรับการอัปโหลดรูปสินค้าเพิ่มเติมจากเครื่องผ่าน Presigned URL (`POST /v1/uploads/image` → PUT ไป provider storage โดยตรง) และมีเครื่องมือ **Client-Side Canvas Cropper (`✂️ ครอปเฉพาะสินค้า`)** ฟรีใน Browser (ต้นทุน API = ฿0) เพื่อช่วยตัดกรอบโปรโมชัน/ป้ายราคาออกก่อนอัปโหลด
- **FR-01.4 Optional Brief & Fixed Format:** ช่องข้อความ "อยากบอกอะไรกับ AI เพิ่มเติมไหม? (ไม่บังคับ)" และแสดงป้าย `9:16 · แนวตั้ง` (ไม่ให้เลือก format อื่น)
- **FR-01.5 Character Face Source:**
  - **AI ออกแบบให้ (Default):** ไม่ต้องอัปโหลดรูป
  - **อัปโหลดรูปใบหน้า:** เลือกไฟล์รูป → แสดง Preview → แสดงข้อความชี้แจงการประมวลผล/Provider/การลบ → บังคับติ๊ก Explicit Face Consent → อัปโหลดและบันทึกเป็น Character (หรือใช้ครั้งเดียวตามสิทธิ์)
  - **เลือกจากตัวละครที่บันทึกไว้:** แสดงรายการ Character จาก `GET /v1/characters` ให้เลือกพร้อมรูปตัวอย่าง
- **FR-01.6 Create Preview Action:** ปุ่ม **"สร้าง Creative Preview"** ตรวจ validation (มีสินค้าที่ซิงก์เข้ามาแล้ว, เลือก Product Reference Image **`1 <= count <= 49`**, ผ่าน Face Consent ถ้าเลือก Upload) → สร้าง/บันทึก Project → นำทางไป `/projects/:projectId/preview` พร้อมแสดง Loading Progress state ระหว่างรอ LLM

### FR-02: Creative Preview (Structured Happy Wan Video Prompt Studio)
- **FR-02.0 AI LLM Thinking & Progress Feedback (30–90s Wait UX):**
  - ทันทีที่ผู้ใช้กด **"สร้าง Video Prompt"** ระบบต้องเปลี่ยนเข้าสู่หน้า **AI Thinking View** (ไม่ค้างอยู่แค่ spinner เล็ก ๆ บนปุ่ม) พร้อมองค์ประกอบต่อไปนี้:
    - **Elapsed Timer:** นาฬิกาจับเวลาสดแบบ `tabular-nums` (`ผ่านไปแล้ว 00:XX`) ให้ผู้ใช้เห็นว่าแอปไม่ได้ค้าง
    - **Honest Wait Time:** ข้อความบอกเวลาโดยประมาณอย่างตรงไปตรงมา (`ปกติใช้เวลาประมาณ 30–90 วินาที`)
    - **4-Stage Thinking Stepper:** `1. เตรียมข้อมูลสินค้าและรูปอ้างอิง` → `2. วิเคราะห์จุดขายและวางโครงเรื่อง Reels` → `3. เขียนบทพูดภาษาไทยและไทม์ไลน์แต่ละช็อต` → `4. ตรวจเช็กกฎฟิสิกส์และความสมจริง`
    - **Context Anchor:** แสดงรูปสินค้า `@Image` ที่เลือกและชื่อสินค้า เพื่อให้ผู้ใช้มั่นใจว่า AI กำลังวิเคราะห์สินค้าที่ถูกต้อง
    - **Long-Wait Reassurance (> 45 วินาที):** แสดงแถบข้อความปลอบใจอย่างสุภาพเมื่อรอเกิน 45 วินาทีว่า AI กำลังขัดเกลาจังหวะบทพูดและกฎฟิสิกส์อยู่
    - **Cancelable Request (`AbortController`):** ปุ่ม **"ยกเลิกและกลับไปแก้ข้อมูล"** เพื่อให้ผู้ใช้ไม่ติดค้างอยู่ในหน้ารอ และเมื่อเกิด timeout (90 วินาที) หรือ output ไม่สมบูรณ์ต้องคงข้อมูลที่ผู้ใช้เลือกไว้ทั้งหมดพร้อมปุ่ม Retry
- **FR-02.1 Structured Prompt Presentation (Default View):** Parse และจัดระเบียบ **Happy Wan Video Prompt** ยาว ๆ ให้อ่านง่ายโดยอัตโนมัติ:
  - Header: ชื่อสินค้า, เลข Revision, สถานะ (`draft` / `approved`), ปุ่ม Undo (เมื่อมีการแก้ไข), และ Mode Toggle (`โหมดอ่านง่าย` ↔ `Raw Prompt`)
  - Overview & Creative Summary (สรุปเนื้อเรื่อง กลุ่มเป้าหมาย โทนคลิป รวมถึง **ฉาก & ตัวละคร (`Scene & Subject`)** ในภาษาคนอ่านง่าย)
  - **Visual Reference Mapping Bar (พร้อม Zero-Cost Image Readiness & Missing Angles):** จับคู่ `@Image1`, `@Image2`, ... กับรูป Thumbnail จริง พร้อมแท็กสิ่งที่ **Retain / Adjust / Ignore** และติดป้ายสถานะจาก Vision LLM (`🟢 คลีนพร้อมใช้` / `🟡 มีป้าย/ข้อความ/วัตถุอื่นปน`) + แถบแนะนำมุมสินค้าที่ขาด (`+ เพิ่มรูปมุมนี้จากเครื่อง`) โดยรูปที่ติดป้าย 🟡 มี 3 ทางเลือกฟรี (Soft Gate): `✂️ ครอปตัดป้ายออก (ฟรี)`, `🔄 เปลี่ยน/อัปโหลดรูปใหม่ (ฟรี)`, หรือ `✓ ใช้รูปนี้ต่อ (ให้ AI ละเว้นข้อความ/พื้นหลัง)`
  - **Shot-by-Shot Timeline:** การ์ดแยกแต่ละช็อต (`Shot N · start–end s`) พร้อม **ไฮไลต์บทพูดภาษาไทย (Dialogue)** เด่นที่สุด และแถว Framing / Action / Camera / Audio
  - **ไม่แสดงการ์ดกฎเทคนิค (`Object & Physics Locks`, `Action–Speech Lock`) และ `Negative Prompt` ในโหมด Structured:** เป็นกฎวิศวกรรมระดับ App + LLM ที่ยังคงถูกสร้างและส่งเข้า Happy Wan ครบ 100% อยู่เบื้องหลัง (เปิดดู/แก้ได้ในโหมด **Raw Prompt**)
- **FR-02.2 Dual-Mode Sync & Graceful Fallback (`Structured View` ↔ `Raw Prompt`):**
  - การแก้ไขใน Structured View ต้อง sync กลับเข้าข้อความ Raw Prompt ทันที และการแก้ใน Raw Prompt ต้อง re-parse กลับมาแสดงใน Structured View ได้
  - แสดงตัวนับตัวอักษรเทียบขีดจำกัด `25,000` ตัวอักษร และปุ่มคัดลอก 1-Click
  - หาก LLM ส่ง Prompt รูปแบบที่ parser ไม่ตรงหัวข้อมาตรฐาน ต้อง **fallback ไปแสดง Raw Prompt อย่างปลอดภัย** โดยไม่ทำให้หน้าจอล่มหรือข้อมูลสูญหาย
- **FR-02.3 Per-Section / Per-Shot Editing & Undo/Revision History:**
  - ผู้ใช้สามารถกด **"แก้ไขช็อตนี้"** (หรือแก้บทพูดภาษาไทย/section อื่น) โดยบันทึกเฉพาะ `video_prompt` (`PATCH /v1/projects/{id}/creative-components/video_prompt`) พร้อม `expectedVersion` (ตรวจ version conflict 409)
  - การแก้ไขต้องรักษาส่วน/Shot อื่นที่ไม่เกี่ยวข้องไว้ครบถ้วน, เพิ่ม revision, และเก็บ history สำหรับปุ่ม Undo
- **FR-02.4 AI Feedback Refine + Quick Chips (Visible in Both Modes):**
  - **แสดงทั้งในโหมด Structured และโหมด Raw Prompt** เพื่อให้ผู้ใช้สั่งปรับ Prompt ด้วยภาษาไทยได้ไม่ว่าจะกำลังดูโหมดไหน
  - แถบให้ผู้ใช้พิมพ์ข้อเสนอแนะภาษาคน (พร้อมปุ่มลัด Quick Chips เช่น `"ปรับบทพูดให้เป็นธรรมชาติขึ้น"`, `"ลดการจับสินค้า"`, `"กระชับช็อต"`) ส่ง `POST /v1/projects/{id}/refine` ให้ AI ปรับ Prompt เป็น Revision ใหม่ พร้อมแสดง Before/After diff และ Undo
  - ระหว่างรอผลลัพธ์ Refine ต้องแสดง **Inline AI Thinking Banner** พร้อมตัวจับเวลาสดและปุ่ม **"ยกเลิก"** (`AbortController`)
- **FR-02.6 Two-Layer Prompt Preflight QA (Visible in Both Modes):**
  - **Layer 1 — Instant Rule-Based Lint (0ms ฝั่ง Web, ฟรี ฿0):** ตรวจสอบทันทีเมื่อโหลดหรือแก้ไข Prompt — ความยาว ≤ `25,000` ตัวอักษร, ทุกรหัส `@ImageN` มีรูปที่ผู้ใช้เลือกไว้จริง, Timestamp ช็อตต่อเนื่องและสอดคล้อง Duration, อัตราการพูดภาษาไทย (~4.5 พยางค์/วินาที), และมี System Negative Prompt อยู่เบื้องหลัง
  - **Layer 2 — Async Critic LLM Physics & Continuity QA (`POST /v1/projects/{id}/qa-check`, cache ตาม `(projectId, revision)`):** รันเบื้องหลังไม่บล็อกการอ่าน Prompt โดยแยกบทบาทตรวจ 5 หมวด:
    1. **Object Conservation:** ตรวจ object งอกเพิ่มเอง ซ้ำซ้อน หรือหายกลางทาง
    2. **State & Wardrobe Continuity:** เช่น Shot 1 เสื้อเปียกน้ำ / ฝาเปิด / แก้วมีไอน้ำ → Shot 2–N ต้องระบุสภาพต่อเนื่อง
    3. **Physical Plausibility:** เช่น การทำอาหารสดลงกระทะต้องมีลำดับความสุกตามจริง และของเหลวไหลลงตามแรงโน้มถ่วง
    4. **Action–Speech Separation:** ไม่พูดขณะดื่ม/เคี้ยว/มีวัตถุบังปาก
    5. **Label & Reference Fidelity:** ไม่สั่งให้ AI สร้างข้อความไทยบนฉลากใหม่และไม่ขัดกับรูป `@Image`
  - **UX & Soft Gate:** แสดงการ์ดแบบ Traffic Light (🟢 ผ่าน / 🟡 ข้อควรระวัง / 🔴 จุดเสี่ยงสูง) ชี้เป้าถึง Shot พร้อมปุ่ม **"ให้ AI แก้จุดนี้ให้อัตโนมัติ"** และปุ่มตรวจซ้ำหลังแก้เอง; เป็น Soft Gate ที่เตือนชัดเจนแต่ไม่ขังผู้ใช้ (ล็อกเฉพาะ Hard API Limits เช่น > `25,000` ตัวอักษร หรือไม่มี Reference Image)
  - เลือกความละเอียด (`480p` / `720p`) และความยาว (`2–45` วินาที) โดยอัปเดตประมาณการราคาจาก Backend (`GET /v1/projects/{id}/estimate`) แบบ real-time
  - แสดง **ยอดเงิน Wallet จริงจาก `GET /v1/wallet`** (ห้าม hardcode ค่า mock) และยอดคงเหลือโดยประมาณหลัง Generate
  - **กรณีเงินไม่พอ:** แสดง Alert ชัดเจนว่าขาดอีกกี่บาท พร้อมปุ่ม **"เติมเงินแล้วกลับมาหน้านี้"** (`/wallet?returnTo=/projects/:projectId/preview`)
  - **Single Sticky CTA:** ปุ่มเดียวชื่อ **"ยืนยันและเริ่ม Generate"** (Backend ดำเนินการ approve draft ถ้าจำเป็น + reserve + submit generation run ในขั้นตอนเดียว)

### FR-03: R2V Video Generation Progress
- **FR-03.1 Persistent Run Route:** ใช้ URL `/projects/:projectId/runs/:runId` เพื่อรองรับการ refresh หรือกลับมาดูจากหน้า Projects
- **FR-03.2 Real-Time Status Polling:** Poll `POST /v1/generation-runs/{id}/poll` เป็นระยะ (เช่น ทุก 4–5 วินาที พร้อม backoff และหยุดเมื่อทุก Scene ถึง terminal state)
- **FR-03.3 Per-Scene Status & Partial Retry:**
  - แสดงสถานะรวม + การ์ดราย Scene (`queued` / `submitted` / `processing` / `succeeded` / `failed`)
  - หาก Scene ใด `failed` ให้แสดงปุ่ม **"ลองใหม่เฉพาะ Scene นี้"** พร้อมแจ้งค่าใช้จ่ายเพิ่มเติมก่อนกดยืนยัน; Scene ที่ `succeeded` ต้องไม่ถูกสร้างใหม่
- **FR-03.4 Financial Reconciliation Display:** แสดงยอดประมาณการ (Estimate) และยอดใช้จริง (Actual) จาก Backend

### FR-04: Video Result & Receipt
- **FR-04.1 Video Playback & Download:** แสดง `<video controls playsInline>` เล่นวิดีโอจริงจาก `outputUri` ของ Run/Scenes พร้อมปุ่มดาวน์โหลด
- **FR-04.2 Real Usage Receipt:** แสดงใบเสร็จจริงจากข้อมูล Run/Ledger (Estimate, Actual Charge, Refunded/Released Amount, Pricing Version, Run ID, Timestamp) — **ห้ามใช้ตัวเลข Mock**
- **FR-04.3 Next Actions:** ปุ่ม "สร้างเวอร์ชันใหม่" (เปิด Draft ใหม่ไม่ทับงานเดิม), "กลับไปโปรเจกต์", "สร้างวิดีโอใหม่"

### FR-05: Wallet & Transactions
- **FR-05.1 Balance Overview:** แสดง `availableSatang` และ `reservedSatang` จาก `GET /v1/wallet`
- **FR-05.2 Top-Up Flow:**
  - Quick amounts: `฿100`, `฿200`, `฿500`, `฿1,000` + ช่องกรอกจำนวนเอง (ขั้นต่ำ `฿100`)
  - เลือกช่องทางชำระเงิน (`PromptPay QR`, `Credit / Debit Card`) พร้อมแสดงสถานะ (`pending` / `succeeded` / `failed`) และชัดเจนหากอยู่ในโหมด Dev Sandbox
  - รองรับ `returnTo` query parameter เพื่อให้หลังเติมเงินสำเร็จสามารถกดกลับไปหน้า Creative Preview เดิมได้ทันที
- **FR-05.3 Transaction Ledger:** แสดงรายการธุรกรรม (`topup`, `reserve`, `capture`, `release`, `refund`, `adjustment`) พร้อมวันที่, คำอธิบาย, จำนวนเงิน (+/- THB) และ reference ID

### FR-06: Projects Management
- **FR-06.1 Project List:** ดึงรายการโปรเจกต์ของผู้ใช้จาก `GET /v1/projects` แสดงรูปปกสินค้า, ชื่อสินค้า, สถานะ (`draft`, `approved`, `generating`, `completed`, `failed`), วันที่อัปเดตล่าสุด
- **FR-06.2 Search & Filter:** ค้นหาตามชื่อสินค้าและกรองตามสถานะ
- **FR-06.3 Resume Action:** กดเปิดโปรเจกต์เพื่อกลับไปยังหน้าล่าสุดของโปรเจกต์นั้น (Creative Preview / Generation Progress / Video Result)

### FR-07: Character Library (Character-Only)
- **FR-07.1 Character List:** แสดง Character ที่ผู้ใช้เคยอัปโหลดจาก `GET /v1/characters` (รูปตัวอย่าง, ชื่อ, วันที่สร้าง, จำนวนโปรเจกต์ที่ใช้)
- **FR-07.2 Upload with Face Consent:** อัปโหลดรูปใบหน้าใหม่พร้อมชื่อ + คำชี้แจงความเป็นส่วนตัว + บังคับติ๊ก Explicit Face Consent → `POST /v1/characters`
- **FR-07.3 Manage Characters:** ดูภาพขยาย, เปลี่ยนชื่อ (`PATCH /v1/characters/{id}`), นำไปใช้สร้างวิดีโอ, และลบ (`DELETE /v1/characters/{id}`) พร้อมยืนยันการลบ

---

## 3. Non-Functional Requirements (NFR)

- **NFR-01 Mobile-First & Responsive:** ใช้งานได้ลื่นไหลตั้งแต่ความกว้าง `360px` (Mobile) ถึง `1440px+` (Desktop) Touch targets ขั้นต่ำ `44×44px`
- **NFR-02 Thai-First Typography:** โหลดฟอนต์ภาษาไทยที่อ่านง่าย (เช่น `Noto Sans Thai` + `Inter`) ชัดเจนทั้งหัวข้อ เนื้อหา และตัวเลขเงิน (`tabular-nums`)
- **NFR-03 Persistence & Reload Safety:** รีเฟรชหน้าเว็บหรือรีสตาร์ท Backend ต้องไม่ทำข้อมูล Creative Plan, Wallet, Projects หรือ Generation Run หาย
- **NFR-04 Security & Privacy:**
  - ตรวจสอบสิทธิ์ Owner ในทุก API endpoint
  - SSRF protection สำหรับ URL fetch ฝั่ง server
  - Prompt-injection boundary: แยก product data เป็น untrusted input เสมอ
  - ห้ามส่ง API keys ไปยัง client หรือ log ลงไฟล์
- **NFR-05 Idempotency & Concurrency:** Top-up, Confirm-and-Generate, Scene Submission และ Capture ต้องมี Idempotency Key ป้องกันการตัดเงินหรือเติมเงินซ้ำ
- **NFR-06 Graceful Degradation:** ทุกหน้าต้องมี Loading, Empty, Error (พร้อม Retry), Insufficient Balance และ Offline/Network-error state ที่ชัดเจนเป็นภาษาไทย

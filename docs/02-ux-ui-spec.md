# 02 — UX / UI Design Specification (UX/UI)

> **Owner:** UX/UI Designer (Antigravity)  
> **Target Platform:** Responsive Web First (`web/` — React + TypeScript + Vite)  
> **Version:** 2.0 (Revamp Specification)  
> **Last Updated:** 2026-12-25

---

## 1. UX Philosophy & Core Diagnosis

### หลักการออกแบบ
1. **Creator-Friendly, Zero Jargon:** ผู้ใช้คือพ่อค้าแม่ค้าออนไลน์ / Affiliate Creator ที่ใช้มือถือและคอมพิวเตอร์ ภาษาบนหน้าจอต้องเป็นภาษาไทยที่เป็นธรรมชาติ ไม่ยัดเยียดคำศัพท์เทคนิคอย่าง "R2V JSON", "Happy Wan prompt", หรือ "hash" ใส่หน้าแรก
2. **Guided 4-Step Flow:** ผู้ใช้ต้องเห็นเสมอว่าอยู่ขั้นตอนไหนใน 4 ขั้นตอนหลัก:
   `1. สินค้า` → `2. Creative Preview` → `3. สร้างวิดีโอ` → `4. ผลลัพธ์`
3. **Progressive Disclosure:** แสดงเนื้อหาที่คนทั่วไปต้องตัดสินใจก่อน (Concept, Script, Storyboard, Cost) และซ่อนรายละเอียดเทคนิค (Raw Video Prompt) ไว้ในส่วน Advanced แบบพับเก็บได้
4. **Trust Through Financial Transparency:** แสดงยอดเงิน Wallet จริงทุกจุดที่เกี่ยวข้องกับการจ่ายเงิน (Header shortcut + Cost Card) พร้อมบอกราคาประมาณการและเงินคงเหลือก่อนกดยืนยัน
5. **Non-Blocking Onboarding:** ห้ามใช้ Modal ขวางทั้งแอป (เลิกใช้ Global `ExtensionGate`) — การติดตั้ง Extension ต้องเป็น contextual helper เฉพาะบนหน้า Product Input เมื่อจำเป็นต้องดึงข้อมูลจาก Shopee

---

## 2. Visual Design System & Tokens

> แยก CSS ออกจาก `styles.css` (1,010 บรรทัด) เป็นโครงสร้าง Modular Tokens + UI Primitives (`web/src/styles/tokens.css`, `base.css`, `layout.css` + Component CSS หรือ CSS Modules)

### 2.1 Color Palette (Warm Editorial Studio — Clean, Trustworthy, Thai-Friendly)
คงเอกลักษณ์โทนเขียวธรรมชาติ (Forest Green) + พื้นหลังครีมอุ่น (Warm Cream) ที่โปรเจกต์เริ่มไว้ แต่ปรับ contrast, elevation และ semantic states ให้คมชัดและเป็นระบบ:

| Token | Value | การใช้งาน |
|---|---|---|
| `--color-bg` | `#F6F5F0` | พื้นหลังหลักของแอป (Warm Paper) |
| `--color-surface` | `#FFFFFF` | พื้นผิว Card, Modal, Sidebar, Bottom Bar |
| `--color-surface-subtle` | `#F0F4EC` | พื้นหลังเน้นเบา ๆ (Summary box, Info banner) |
| `--color-primary` | `#245734` | ปุ่มหลัก (Primary CTA), Active nav, Key highlight (AA contrast ≥ 7:1 กับสีขาว) |
| `--color-primary-hover` | `#1B4328` | Hover state ของปุ่มหลัก |
| `--color-primary-soft` | `#E7F2EA` | Active chip, Stepper active tint, Badge |
| `--color-text` | `#18221B` | ข้อความหลัก |
| `--color-text-secondary` | `#526056` | คำอธิบายรอง, Meta labels |
| `--color-border` | `#DCE2DA` | เส้นขอบ Card, Input, Divider |
| `--color-success` | `#1F7A45` | สถานะสำเร็จ, เติมเงิน, ผ่านเงื่อนไข |
| `--color-warning` | `#B26A00` | แจ้งเตือน (เช่น ยังไม่เลือกรูป, เงินไม่พอ, ข้อมูลไม่ครบ) |
| `--color-warning-soft` | `#FFF6E5` | พื้นหลัง Warning Banner |
| `--color-danger` | `#B3261E` | ข้อผิดพลาด, Scene ล้มเหลว, ปุ่มลบ |
| `--color-danger-soft` | `#FDECEC` | พื้นหลัง Error Banner |

### 2.2 Typography
- **Font Family:** โหลด `Noto Sans Thai` (400, 500, 600, 700) + `Inter` ใน `web/index.html` (Google Fonts หรือ self-hosted woff2) พร้อม fallback `system-ui, sans-serif`
- **Type Scale:**
  - Page Title (`H1`): `22px` / `700` / line-height `1.3`
  - Section Title (`H2`): `17px` / `700` / line-height `1.35`
  - Card Title (`H3`): `15px` / `600` / line-height `1.4`
  - Body: `15px` / `400` / line-height `1.6`
  - Small / Caption: `13px` / `500` / line-height `1.45`
  - Currency / Numbers: ใช้ `font-variant-numeric: tabular-nums` เสมอ

### 2.3 Spacing, Radius & Elevation
- Spacing scale (4px base): `4, 8, 12, 16, 20, 24, 32, 40`
- Radius: `--radius-sm: 8px` (input/badge), `--radius-md: 12px` (button/inner box), `--radius-lg: 16px` (card), `--radius-xl: 20px` (sheet/modal), `--radius-pill: 999px`
- Elevation: `--shadow-card: 0 1px 3px rgba(24, 34, 27, 0.06), 0 1px 2px rgba(24, 34, 27, 0.04)`, `--shadow-sheet: 0 12px 32px rgba(24, 34, 27, 0.16)`
- Touch targets: ปุ่มและไอคอนที่กดได้ทุกตัวต้องมีพื้นที่อย่างน้อย `44×44px`

### 2.4 Icons
- เลิกใช้ Unicode glyphs (`＋`, `▤`, `◈`, `☺`, `🧩`) เปลี่ยนเป็น **SVG Icon Set ที่คมชัดและสม่ำเสมอ** (เช่น `lucide-react` หรือ inline SVG primitives ชุดมาตรฐานใน `shared/ui/Icon.tsx`)

---

## 3. Navigation & App Shell Architecture

### โครงสร้าง Shell ใหม่ (Unified Shell — ไม่ซ่อน Sidebar บน Desktop)
- **Desktop (`≥ 1024px`):**
  - Left Sidebar (`240px` fixed): Logo `AffiliateVideo`, Primary Nav 4 รายการ (`สร้างวิดีโอ`, `โปรเจกต์`, `กระเป๋าเงิน`, `ตัวละคร`), และ Wallet Quick Balance Pill ด้านล่าง Sidebar (แสดงยอดเงินจริงจาก `/v1/wallet` กดไปเติมเงินได้ทันที)
  - Top Contextual Bar: ชื่อหน้า + Creation Stepper (เฉพาะเมื่ออยู่ใน flow สร้างวิดีโอ 4 ขั้นตอน)
- **Mobile / Tablet (`< 1024px`):**
  - Top App Bar: ชื่อหน้า + Wallet Balance Pill มุมขวาบน (กดไปหน้ากระเป๋าเงินได้)
  - Bottom Navigation Bar (4 แท็บ: `สร้าง`, `โปรเจกต์`, `กระเป๋าเงิน`, `ตัวละคร`) — แสดงในหน้าหลักทั้ง 4 หน้า; เมื่อเข้าหน้าย่อยใน Creation Flow (`/projects/:id/prompt`, `/projects/:id/runs/:runId`, `/projects/:id/result`) ซ่อน Bottom Nav เพื่อให้พื้นที่แก่ Sticky Primary CTA เต็มที่และไม่ซ้อนกัน

### Routing Map (URL-First, Reload-Safe)
| Path | หน้าจอ | Shell Mode |
|---|---|---|
| `/create` | Product Input (Default Entry) | Full Shell (Sidebar + Bottom Nav) |
| `/projects/:projectId/prompt` | Video Prompt Studio | Desktop: Sidebar + Stepper / Mobile: Back + Stepper |
| `/projects/:projectId/runs/:runId` | Generation Progress | Desktop: Sidebar + Stepper / Mobile: Back + Stepper |
| `/projects/:projectId/result` | Video Result & Receipt | Desktop: Sidebar + Stepper / Mobile: Back + Stepper |
| `/projects` | Projects List | Full Shell |
| `/wallet` | Wallet & Top-up (รองรับ `?returnTo=...`) | Full Shell |
| `/characters` | Character Library | Full Shell |

---

## 4. Screen-by-Screen Specifications

### 4.1 Product Input (`/create`)
**เป้าหมาย:** พาผู้ใช้จากหน้าสินค้า Shopee ที่เปิดค้างไว้ ไปสู่ Video Prompt Studio โดยไม่ต้องก๊อปปี้หรือวางลิงก์

**Layout (Desktop: 2-Column 60/40 หรือ Max-width `960px` Balanced Grid / Mobile: Single Column):**
1. **Creation Stepper:** ขั้นตอน `1. สินค้า` (Active) → `2. Creative Preview` → `3. สร้างวิดีโอ` → `4. ผลลัพธ์`
2. **Contextual Extension Helper Banner (Non-Blocking):**
   - แสดงเฉพาะเมื่อตรวจไม่พบ Chrome Extension บน Desktop และสามารถกดพับหรือดูวิธีติดตั้งเป็น Drawer ได้ (ไม่ขวางหน้าจอและไม่บล็อกหน้าอื่น)
3. **Card 1 — ดึงข้อมูลสินค้าอัตโนมัติจาก Shopee (Auto-Sync Card — ไม่มีช่องวางลิงก์):**
   - **State A (Waiting / Listening — ยังไม่พบหน้าสินค้า Shopee):**
     - แสดงสถานะรอตรวจจับ (animated pulse dot) `"กำลังรอตรวจจับหน้าสินค้าจาก Shopee..."`
     - คำแนะนำ 2 ขั้นตอนสั้น ๆ: `1. เปิดหน้าสินค้าที่ต้องการบน Shopee ค้างไว้` → `2. สลับกลับมาที่ AffiliateVideo ระบบจะดึงข้อมูลเข้ามาให้อัตโนมัติ`
     - ปุ่ม `ตรวจสอบแท็บ Shopee อีกครั้ง`
   - **State B (Synced — ดึงข้อมูลสำเร็จอัตโนมัติ):**
     - แสดงแถบสถานะสีเขียว `● ซิงก์อัตโนมัติจากหน้าสินค้า Shopee` พร้อมข้อความแนะนำ `"หากต้องการเปลี่ยนสินค้า ให้เปิดหน้าสินค้าใหม่บน Shopee แล้วสลับกลับมา"`
     - แสดงชื่อสินค้า + คำอธิบายย่อ (พับได้)
     - **Reference Image Selector Grid:**
       - แสดงภาพสะอาดตา **ไม่มี overlay ชื่อ hash ด้านล่างรูป**
       - Badge เลือกมุมขวาบนชัดเจน (`✓` พื้นเขียวเมื่อเลือก), **คลิกที่รูปสินค้าเพื่อเปิดดูเต็มจอ (Lightbox Gallery: Zoom + Next/Prev + Select toggle) โดยตรง ไม่มีปุ่มดูรูปเต็มจอแยก**
       - Header แสดงสถานะชัดเจน: `"เลือกรูปสินค้าอ้างอิง (เลือกแล้ว X / 49 รูป · บังคับอย่างน้อย 1 รูป · กัน 1 ช่องสำหรับ Character Sheet)"`
       - **เมื่อเลือก 0 รูป:** แสดงคำเตือนชัดเจน `"กรุณาเลือกรูปสินค้าอย่างน้อย 1 รูป"` และปิดการใช้งานปุ่ม `"สร้าง Video Prompt"`
       - **เมื่อเลือกครบ 49 รูป:** ล็อกไม่ให้เลือกหรืออัปโหลดรูปสินค้าเพิ่ม พร้อมข้อความชี้แจงว่า `"ครบโควตา 49 รูปแล้ว (กันอีก 1 ช่องสำหรับ Character Sheet ตามลิมิต 50 รูปของ API)"`
       - Micro-tip 1 บรรทัดเหนือกริด: แนะนำให้เลือกรูปที่เห็นตัวสินค้าชัด ไม่มีกรอบส้ม/ป้ายลดราคาบัง และแตะที่รูปเพื่อดูเต็มจอ *(เอา feature crop ภาพออกจากหน้า `/create` ชั่วคราว)*
       - ปุ่ม **"+ เพิ่มรูปจากเครื่อง"**: เลือกไฟล์แล้ว **แสดงตัวอย่างไฟล์ใน UI ทันทีโดยยังไม่ upload ขึ้น server จริง** — จะอัปโหลดจริงผ่าน `POST /v1/uploads/image` เฉพาะไฟล์ที่ถูกเลือกเมื่อผู้ใช้กด `"สร้าง Video Prompt"` (Submit) เท่านั้น
4. **Card 2 — ตัวละครในวิดีโอ (Character) *(วางเหนือ Card คำแนะนำเพิ่มเติมให้ AI)*:**
   - Segmented Cards 3 ตัวเลือกที่กดง่าย:
     1. **ให้ AI ออกแบบให้** (Default)
     2. **ใช้รูปใบหน้าของฉัน / ผู้ที่ได้รับอนุญาต** → แสดง Dropzone/File picker + ตัวอย่างรูปที่เลือกในเครื่อง (**ยังไม่ upload จนกว่าจะกด Submit**) + กล่องอธิบายการประมวลผล/การส่งให้ผู้ให้บริการวิดีโอ/ระยะเวลาเก็บรักษาและการลบ + **Checkbox Explicit Face Consent** (บังคับติ๊กก่อนส่ง)
     3. **เลือกจากตัวละครที่บันทึกไว้** → แสดง Horizontal/Grid Picker ของ Character จาก `GET /v1/characters` (ถ้ายังไม่มี แสดงปุ่มลัดไปสร้างในหน้าตัวละครหรืออัปโหลดตรงนี้)
5. **Card 3 — คำแนะนำเพิ่มเติมให้ AI (Optional):**
   - Textarea: `"อยากบอกอะไรกับ AI เพิ่มเติมไหม? (ไม่บังคับ)"` + Quick suggestion chips แบบกดเติมข้อความ (เช่น `"รีวิวจริงใจ ไม่ขายตรง"`, `"เน้นโชว์จุดเด่นสินค้า"`, `"สไตล์เล่าเรื่องชีวิตประจำวัน"`)
   - *(เป้าหมายของ App คือวิดีโอสั้นแนวตั้งอย่างเดียว — บังคับ `9:16` ไว้ภายในระบบ ไม่ต้องแสดงป้ายหรือแถว `รูปแบบวิดีโอ 9:16` บน UI หน้า `/create`)*
6. **Sticky Bottom Action Bar / Summary Card:**
   - ปุ่มหลัก: **"สร้าง Video Prompt"** (แสดงสรุปสั้น ๆ โดยไม่แสดงแถว `รูปแบบวิดีโอ 9:16`)
   - เมื่อกด: อัปโหลดเฉพาะรูปเพิ่มเติมที่ถูกเลือกและรูปใบหน้าที่ยังเป็นไฟล์ local (ถ้ามี) ผ่าน Presigned URL ให้สำเร็จก่อน → สร้าง project → เปลี่ยนเข้าหน้า `/projects/:projectId/prompt` ทันทีในสถานะ **AI Thinking / Generating Prompt State**

---

### 4.1.5 AI Thinking / Generating Prompt State (ระหว่างรอ LLM 30–90 วินาที)
**เป้าหมาย:** ทำให้การรอ AI เขียน Happy Wan Video Prompt (ซึ่งใช้เวลาจริง 30–90 วินาที) รู้สึกโปร่งใส สบายใจ และชัดเจนว่าแอปกำลังทำงานอยู่ ไม่ใช่ค้าง

**องค์ประกอบสำคัญ:**
- **Animated Thinking Emblem + Heading:** สัญลักษณ์ pulse วงแหวนสีเขียว Forest Green คู่หัวข้อ `"AI Creative Director กำลังคิดและเขียน Video Prompt..."`
- **Live Elapsed Timer Pill (`tabular-nums`):** เช่น `ผ่านไปแล้ว 00:24` พร้อมข้อความตรงไปตรงมา `"ปกติใช้เวลาประมาณ 30–90 วินาที"`
- **4-Stage Thinking Stepper:** แสดงความคืบหน้าทีละขั้น (✓ เสร็จแล้ว / ↻ กำลังทำ / ○ รอคิว):
  1. `เตรียมข้อมูลสินค้าและรูปอ้างอิง`
  2. `วิเคราะห์จุดขายและวางโครงเรื่อง Reels`
  3. `เขียนบทพูดภาษาไทยและไทม์ไลน์แต่ละช็อต`
  4. `ตรวจเช็กกฎฟิสิกส์และความสมจริง`
- **Long-Wait Reassurance Banner (แสดงเมื่อรอเกิน 45 วินาที):** ข้อความโทนอุ่น `"AI กำลังขัดเกลาจังหวะบทพูดภาษาไทยและตรวจความต่อเนื่องของวัตถุ — อีกไม่นานจะพร้อมให้ตรวจสอบ"`
- **Context Anchor Card:** แสดงรูปสินค้า `@Image` ที่ผู้ใช้เลือก + ชื่อสินค้า + Brief ย่อ
- **Non-Trapping Controls:** ปุ่ม **"ยกเลิกและกลับไปแก้ข้อมูล"** (ยกเลิก request ด้วย `AbortController` และกลับหน้า `/create` โดยไม่ทำข้อมูลหาย) และหาก timeout (90 วินาที) แสดงปุ่ม `"ลองสร้างใหม่อีกครั้ง"`

---

### 4.2 Video Prompt Studio — Structured Happy Wan Video Prompt Studio (`/projects/:projectId/prompt`)
**เป้าหมาย:** จัดระเบียบ Happy Wan Video Prompt ที่ละเอียดและยาวมาก ให้ผู้ใช้ทั่วไปอ่านเข้าใจได้ใน 10 วินาที แก้บทพูด/ช็อตเฉพาะจุดได้ปลอดภัย และเห็นราคาจริงก่อนกด Generate ครั้งเดียว

**Layout (Desktop `≥ 1024px`: 2-Column — ซ้าย `65%` Prompt Studio / ขวา `35%` Sticky Settings & Cost Panel; Mobile: Single Column โดย Cost Card อยู่ล่างสุดก่อน Sticky CTA):**

1. **Header & Mode Bar:**
   - ปุ่มย้อนกลับ + Creation Stepper (`2. รีวิว Prompt` Active)
   - ชื่อสินค้า, Badge `Revision X`, สถานะ (`แบบร่าง` / `อนุมัติแล้ว`), และปุ่ม `ย้อนกลับ (Undo)`
   - **Segmented Mode Switch:** `โหมดอ่านง่าย (Structured)` ↔ `โหมดข้อความเต็ม (Raw Prompt)` พร้อมตัวนับตัวอักษร `X / 25,000` และปุ่ม `คัดลอก`
2. **Shared Persistent Card — Prompt Preflight QA (แสดงทั้ง 2 โหมด):**
   - การ์ด **Traffic Light** สรุปผลการตรวจ 2 ชั้น: `Layer 1 Instant Lint` (โครงสร้าง, `@Image`, ความยาว, จังหวะพูด) + `Layer 2 AI Physics & Continuity QA` (จำนวนวัตถุ, ความต่อเนื่องข้ามช็อต, ฟิสิกส์)
   - เมื่อพบจุดเสี่ยง (🟡 / 🔴): ชี้เป้าชัดเจนถึง Shot พร้อมปุ่ม **"✨ ให้ AI แก้จุดนี้ให้อัตโนมัติ"** และปุ่ม `"ตรวจ QA อีกรอบ"` (Soft Gate: เตือนชัดก่อนกด Generate แต่ไม่ขังผู้ใช้)
3. **Structured View (Default — `โหมดอ่านง่าย`, คลีน 3 ส่วนหลัก):**
   - **Overview, Scene & Subject Card:** สรุปเนื้อเรื่อง โทนคลิป ฉากและตัวละครในภาษาคนอ่านง่าย
   - **Visual Reference Mapping Strip (พร้อม Image Readiness & Missing Angles):** แสดง `@Image1`, `@Image2`, ... คู่กับ **Thumbnail รูปจริง** พร้อมแท็ก `Retain` / `Ignore`, ป้ายสถานะ **`🟢 คลีน`** / **`🟡 มีป้ายบัง`**, แถบแนะนำมุมสินค้าที่ขาด (`+ เพิ่มรูปมุมนี้`), และ 3 ทางเลือกฟรีสำหรับรูป 🟡 (Soft Gate): **`ครอปตัดป้ายออก (ฟรี)`**, **`เปลี่ยน/อัปโหลดรูปใหม่ (ฟรี)`**, หรือ **`ใช้รูปนี้ต่อ (ให้ AI ละเว้นข้อความ/พื้นหลัง)`**
   - **Shot-by-Shot Timeline Cards (Simplified Chronological Event List — `direction` + `line`):** แยกแต่ละ `shot` ตามช่วงเวลา (`Shot 1 · 0.0–5.0s`) โดยแสดง `beats[]` เป็น **list เหตุการณ์เรียงบนลงล่าง 1 บรรทัดต่อ 1 จังหวะ** พร้อมจุด timeline เล็ก ๆ ด้านซ้าย (ไม่แยกกล่อง `action` / `camera` / `dialogue` / `audio` และไม่ใส่ `bubble` เทอะทะหรือ emoji/label เทคนิค):
     - **Thumbnail header:** แสดงเฉพาะช่วงเวลา (`0.0–5.0s`) ไม่แสดง `camera pill` ทับรูป (มุมกล้องเริ่มต้นให้อยู่ใน `beats[0]`)
     - **`direction` beat:** ภาษาคนอ่านง่ายเรียงทีละเหตุการณ์ (ถ้ามี `\n` จะแยกเป็นคนละบรรทัดให้อัตโนมัติ), แสดง `@ImageN` เป็น `chip` เล็ก ๆ; ใน Stage 1 ภาษาไทยเขียน SFX แบบธรรมชาติ **ไม่มีปีกกา `{ }`** (เช่น `เสียงผ้าเสียดสีเบา ๆ ตอนชายกระโปรงขยับ` แสดงจุดสีฟ้าให้โดยอัตโนมัติ และถ้าเป็น `{SFX}` จาก plan เก่าจะซ่อน `{}` บน UI ให้) โดย Stage 2 English compiler จะใส่ `{...}` ครอบให้อัตโนมัติตอน compile ส่ง HappyWan
     - **`line` beat:** แสดงเป็นประโยคภาษาไทยธรรมชาติใน flow เดียวกัน:
       - `synced`: `<Speaker> พูดด้วยน้ำเสียง <delivery> "<text>"`
       - `offscreen`: `<Speaker> (พูดนอกเฟรม) น้ำเสียง <delivery> "<text>"`
       - `vo`: `<Speaker> (เสียงบรรยายคลอภาพ) น้ำเสียง <delivery> "<text>"`
       - `inner_monologue`: `<Speaker> (คิดในใจ) น้ำเสียง <delivery> "<text>"`
     - **Silent shot (0 `line` beats):** แสดงบรรทัดรอง `ไม่มีเสียงพูด · เน้นภาพและเสียงประกอบ`
     - **Shot Edit Sheet (`แก้ Shot N`):** ใช้ inline chronological timeline-row editor หน้าตาเดียวกับ `Shot` card (ไม่มีกล่อง `card` ซ้อนหรือ header `#1 เหตุการณ์`) แต่ละบรรทัดเป็น auto-grow input 1 บรรทัดคู่กับจุดสี + เส้น timeline และปุ่ม `↑` / `↓` / `×` ขนาดเล็กด้านขวา; `line` beat แสดง `speaker` / `mode` / `delivery` เป็นแถบ pill กะทัดรัดเหนือช่องคำพูดที่มีเครื่องหมายคำพูดกรอบให้; ปุ่ม `+ เหตุการณ์` / `+ บทพูด` (ซ่อนเมื่อ `noSpeech`) อยู่ใต้ timeline และตรึงปุ่ม `บันทึกช็อต` ไว้ท้าย sheet ตลอดเวลา
   - **ไม่แสดง** การ์ด `กฎเทคนิคและ Physics Guardrails` และ `Negative Prompt` ในโหมด Structured — ทั้งคู่เป็นกฎระดับ App + LLM ที่ยังคงถูกสร้างและส่งเข้า Happy Wan ครบ 100% อยู่เบื้องหลัง (ดู/แก้ได้ในโหมด `Raw Prompt`)
4. **Raw Prompt View (`โหมดข้อความเต็ม`):**
   - Monospace Editor แสดง Prompt ฉบับเต็ม (รวม `OVERALL SETUP`, `OBJECT & PHYSICS LOCKS`, `ACTION-SPEECH LOCK`, `SHOTS`, และ `NEGATIVE PROMPT`) ที่ **sync สองทางกับ Structured View** พร้อมปุ่มลัดกระโดดไปยังหัวข้อ (`Overview`, `@Images`, `Shots`, `Negative`) และตัวนับตัวอักษรเทียบขีดจำกัด `25,000`
   - หาก Prompt ที่ได้จาก AI ไม่ตรงรูปแบบมาตรฐาน ระบบ fallback มาเปิดโหมดนี้อย่างปลอดภัยพร้อมแจ้งผู้ใช้
5. **Shared Persistent Card — AI Feedback Refine (แสดงทั้ง 2 โหมด):**
   - ช่องพิมพ์คำสั่งปรับ Prompt ภาษาคน + **Quick Chips** (เช่น `"ปรับบทพูดให้เป็นธรรมชาติขึ้น"`, `"ลดการจับสินค้า"`, `"กระชับช็อตให้ไม่แน่นเกินไป"`, `"เพิ่มความน่าเชื่อถือ"`) + ปุ่ม **"ให้ AI ปรับ Prompt"** (ระหว่างรอแสดง **Inline AI Refining Banner** พร้อม elapsed timer และปุ่มยกเลิก) พร้อม Before/After diff และ Undo
6. **Sticky Right Panel (Desktop) / Bottom Summary Card (Mobile):**
   - **ความละเอียด (Resolution):** Segmented toggle `480p (ประหยัด)` / `720p (คมชัด)`
   - **ความยาว (Duration):** Slider + ตัวเลข `2–45 วินาที` (อัปเดตประมาณการจาก `GET /v1/projects/:id/estimate` แบบ debounced)
   - **ตารางสรุปค่าใช้จ่าย (THB, `tabular-nums`):**
     - `สร้างวิดีโอ R2V (720p · 28 วินาที)` — `฿XXX.XX` (ไม่มีรายการสร้างภาพ)
     - `ยอดเงินในกระเป๋า (จริงจาก Backend)` — `฿XXX.XX`
     - `ยอดคงเหลือโดยประมาณหลัง Generate` — `฿XXX.XX` (สีแดงถ้าติดลบ)
   - **Insufficient Balance Banner (ถ้าเงินไม่พอ):**
     - กล่องเตือนสีส้ม/แดง: `"ยอดเงินไม่พอ ขาดอีก ฿XX.XX"` + ปุ่ม **"เติมเงินแล้วกลับมาหน้านี้"** → พาไป `/wallet?returnTo=/projects/:projectId/prompt`
   - **Sticky Primary CTA (Single Confirmation):**
     - ปุ่มหลัก **ปุ่มเดียว** ชื่อ **"ยืนยันและเริ่ม Generate"** (disabled เฉพาะตอนกำลังโหลด, estimate ยังไม่พร้อม, ไม่มี reference image, หรือยอดเงินไม่พอ)
     - **ยกเลิก** ปุ่ม 2 ขั้นตอน ("ยืนยัน Prompt นี้" → "ยืนยันและเริ่ม Generate") ออกทั้งหมด

---

### 4.3 Generation Progress (`/projects/:projectId/runs/:runId`)
- Creation Stepper (`3. สร้างวิดีโอ` Active)
- **Overall Progress Card:** แสดงสถานะรวม (`รอคิว` / `กำลังสร้าง` / `เสร็จสมบูรณ์` / `บาง Scene ล้มเหลว`), Progress Bar, Resolution & Aspect Ratio, และยอดเงิน (`จองไว้ ฿X · ใช้จริง ฿Y`)
- **Auto-Polling Indicator:** แสดงสถานะว่ากำลังอัปเดตอัตโนมัติ (poll ทุก 4–5 วินาทีจนจบ) และปลอดภัยเมื่อรีเฟรชหน้าเว็บ
- **Per-Scene Status Cards:** แสดงสถานะราย Scene ด้วย Icon + Text + Color (ไม่พึ่งสีอย่างเดียว)
  - หาก Scene ใด `failed`: แสดงเหตุผล + ปุ่ม **"ลองใหม่เฉพาะ Scene นี้"** → เปิด Confirm Dialog แจ้งค่าใช้จ่ายเพิ่มก่อนกด Retry; Scene ที่ `succeeded` แสดง Badge "เสร็จแล้ว (ไม่ต้องสร้างซ้ำ)"
- **Sticky Bottom Action:** เมื่อ `run.status === 'succeeded'` ปุ่ม **"ดูวิดีโอและใบเสร็จ"** พาไป `/projects/:projectId/result`

---

### 4.4 Video Result & Receipt (`/projects/:projectId/result`)
- Creation Stepper (`4. ผลลัพธ์` Active)
- **Desktop 2-Column / Mobile Single Column:**
  - **Video Player Card:** `<video controls playsInline poster=...>` กรอบ `9:16` เล่นวิดีโอจริงจาก `outputUri` + ปุ่ม **"ดาวน์โหลดวิดีโอ (.mp4)"** (หากมีหลาย Scene แสดงรายการคลิปแยกแต่ละ Scene ด้วย)
  - **Usage Receipt Card (Real Data Only):**
    - รหัสงาน (`Run ID`), วันที่/เวลา, Pricing Version
    - ประมาณการเดิม (Estimate)
    - ค่าใช้จ่ายจริง (Actual Charge)
    - คืนเงินเข้ากระเป๋า (Released / Refunded = Estimate − Actual)
    - เลขที่อ้างอิง Ledger
- **Bottom Actions:** `"สร้างเวอร์ชันใหม่จากโปรเจกต์นี้"` (Outline), `"กลับไปโปรเจกต์"`, `"สร้างวิดีโอใหม่"` (Primary)

---

### 4.5 Wallet (`/wallet`)
- **Balance Card:** ยอดที่ใช้ได้ (`availableSatang`) ตัวใหญ่ชัด + ยอดที่ถูกจองไว้ (`reservedSatang`) ถ้า > 0
- **Return Banner (เมื่อมี `?returnTo=`):** แถบด้านบน `"เติมเงินเสร็จแล้ว กลับไปหน้า Creative Preview ได้ทันที"` พร้อมปุ่มกลับ
- **Top-Up Card:**
  - Quick amount pills: `฿100`, `฿200`, `฿500`, `฿1,000` (ระบุชัดว่าเป็นจำนวนยอดนิยม ไม่ใช่แพ็กเกจ)
  - Custom input (THB, ขั้นต่ำ `฿100`)
  - Payment Method Selector: `PromptPay QR` / `บัตรเครดิต / เดบิต` (แสดง Badge ชัดเจนหากยังอยู่ในโหมด Dev Sandbox)
  - ปุ่ม **"ดำเนินการเติมเงิน"** + สถานะ `pending` / `succeeded` / `failed`
- **Transaction History:** รายการแบบเรียงล่าสุดขึ้นก่อน แสดง Icon ประเภทธุรกรรม, คำอธิบาย, วันที่/เวลา, Reference ID และยอดเงิน (+/- THB สีเขียว/เทา/แดง)

---

### 4.6 Projects (`/projects`)
- Search input + Filter chips (`ทั้งหมด`, `แบบร่าง`, `กำลังสร้าง`, `เสร็จแล้ว`, `ล้มเหลว`)
- Project Cards (Grid 2–3 คอลัมน์บน Desktop, 1 คอลัมน์บน Mobile):
  - Thumbnail รูปสินค้า, ชื่อสินค้า, Badge สถานะ, วันที่อัปเดต, ปุ่ม **"ทำต่อ"** / **"ดูผลลัพธ์"**
- Empty state พร้อมปุ่ม CTA **"สร้างวิดีโอแรกของคุณ"**

---

### 4.7 Character Library (`/characters`)
- Header + ปุ่ม **"+ เพิ่มตัวละครใหม่"**
- Character Grid: รูปใบหน้า, ชื่อตัวละคร, วันที่สร้าง, ปุ่ม `เปลี่ยนชื่อ`, `ใช้สร้างวิดีโอ`, `ลบ` (พร้อม Confirm Dialog แจ้งว่าจะลบไฟล์ต้นฉบับออกถาวร)
- Upload Modal/Drawer: เลือกรูป → แสดงตัวอย่าง → กรอกชื่อ → คำชี้แจงความเป็นส่วนตัว (การประมวลผล/ส่งต่อ provider/การลบ) → **Checkbox Explicit Face Consent** → บันทึก

---

## 5. Required UI States Checklist (ทุกหน้าต้องมี)

- [ ] Loading / Skeleton state (ไม่ปล่อยหน้าขาวหรือปุ่มค้างเฉย ๆ)
- [ ] AI LLM Thinking state (elapsed timer + 4-stage stepper + cancelable `AbortController` + long-wait >45s reassurance + inline refine thinking banner)
- [ ] Empty state ที่แนะนำขั้นต่อไปชัดเจน
- [ ] Validation error inline เป็นภาษาไทย
- [ ] Network / Backend down error พร้อมปุ่ม Retry
- [ ] Provider not configured error (แสดงข้อความเป็นมิตร ไม่อ้างชื่อ env var เก่า)
- [ ] Insufficient wallet balance state พร้อมทางลัดไปเติมเงินและกลับมาหน้าเดิม
- [ ] Reload / Deep-link state (โหลดข้อมูลจาก API ตาม URL parameter ได้)

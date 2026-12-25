# TASK-002 — Phase 1: Visual Design System, Unified App Shell, Real Wallet Context & Non-Blocking Extension Banner

> **Status:** `DONE` *(ผ่าน SA + QA Review โดย Antigravity วันที่ 2026-12-25 — ดูรายงานที่ `docs/handoffs/reports/TASK-002-report.md`)*  
> **Assigned To:** GitHub Copilot (DeepSeek / GLM via Deploy.com in VS Code)  
> **Issued By:** Antigravity (PM / SA / UX-UI / QA)  
> **Depends On:** `TASK-001` (`DONE`)

---

## 1. Objective

วางรากฐาน **Warm Editorial Studio Design System** และโครงสร้าง **Unified App Shell** ให้กับ `web/` พร้อมเชื่อมต่อยอดเงินจริงจาก `/v1/wallet` ผ่าน `WalletContext` และถอด Full-Screen Blocking `<ExtensionGate>` ออกเป็น **Non-Blocking Contextual `<ExtensionBanner>`** บนหน้า Product Input — โดย **ไม่เพิ่ม npm package ใหม่** และ **ไม่ทำให้ flow ของหน้าจอเดิมเสียหาย**

---

## 2. Mandatory Context to Read First

- `AGENTS.md`
- `docs/02-ux-ui-spec.md` (Section 2: Visual Design System, Section 3: Navigation & App Shell, Section 4.1: Product Input)
- `docs/03-architecture.md` (Section 2.2: Target Web Frontend Structure)
- `docs/handoffs/TASK-002.md` (ใบสั่งงานนี้)

---

## 3. Allowed Files / Scope (Strict Boundary)

อนุญาตให้แก้ไข/สร้าง/ลบได้ **เฉพาะไฟล์ต่อไปนี้เท่านั้น**:

- `web/index.html`
- `web/src/main.tsx`
- `web/src/styles/tokens.css` *(สร้างใหม่)*
- `web/src/styles/base.css` *(สร้างใหม่)*
- `web/src/styles/layout.css` *(สร้างใหม่)*
- `web/src/shared/ui/Icon.tsx` *(สร้างใหม่)*
- `web/src/shared/ui/Button.tsx` *(สร้างใหม่)*
- `web/src/shared/ui/Card.tsx` *(สร้างใหม่)*
- `web/src/shared/ui/Badge.tsx` *(สร้างใหม่)*
- `web/src/shared/ui/Banner.tsx` *(สร้างใหม่)*
- `web/src/shared/ui/Stepper.tsx` *(สร้างใหม่)*
- `web/src/shared/ui/StateViews.tsx` *(สร้างใหม่)*
- `web/src/shared/ui/index.ts` *(สร้างใหม่)*
- `web/src/shared/ui/stepper.test.ts` *(สร้างใหม่)*
- `web/src/features/wallet/WalletContext.tsx` *(สร้างใหม่)*
- `web/src/features/wallet/walletContext.test.ts` *(สร้างใหม่)*
- `web/src/features/wallet/WalletScreen.tsx` *(แก้เฉพาะส่วนเรียก `refresh()` จาก `useWallet()` หลังเติมเงินสำเร็จ)*
- `web/src/shared/AppShell.tsx`
- `web/src/App.tsx`
- `web/src/features/product_input/ExtensionBanner.tsx` *(สร้างใหม่)*
- `web/src/features/product_input/ExtensionGate.tsx` *(ลบออกหลังแทนที่ด้วย `ExtensionBanner.tsx`)*
- `web/src/features/product_input/ProductInputScreen.tsx` *(แก้แบบ surgical: วาง `<ExtensionBanner />` ไว้ด้านบนของ content เท่านั้น)*
- `docs/handoffs/reports/TASK-002-report.md` *(สร้างใหม่สำหรับเขียน Handoff Report ลงใน Repo)*

**Explicit Out of Scope (ห้ามแตะใน Task นี้):**
- **ห้ามเพิ่ม npm dependencies ใหม่** (ห้ามลง Tailwind, lucide-react, jsdom, หรือ library อื่น) — ใช้ Pure CSS + inline SVG + Node Vitest
- **ห้ามรื้อ** `CreativePreviewScreen.tsx`, `CreativePreviewContext.tsx` (จะทำใน `TASK-003`)
- **ห้ามรื้อ** ฟอร์ม/กริดรูป/Character picker/Canvas Cropper ใน `ProductInputScreen.tsx` หรือ `VideoResultScreen.tsx` (จะทำใน `TASK-004`)
- **ห้ามแก้** `web/src/styles.css` (เก็บไว้เป็น legacy stylesheet ต่อท้ายชั่วคราวเพื่อให้หน้าเดิมไม่พัง)
- **ห้ามแก้** `backend/`, `worker/`, `extension/`, หรือ `app/` (Flutter)

---

## 4. Implementation Requirements

### 4.1 Fonts & Modular CSS Design Tokens
- **`web/index.html`:**
  - เปลี่ยน `<meta name="theme-color" content="#245734" />`
  - โหลดฟอนต์ `Noto Sans Thai` (400, 500, 600, 700) และ `Inter` (400, 500, 600, 700) ผ่าน Google Fonts `<link>` พร้อม `preconnect`
- **`web/src/styles/tokens.css`:**
  - กำหนด Design Tokens ชุด **Warm Editorial Studio** ตาม `docs/02-ux-ui-spec.md` §2:
    - Colors: `--color-bg: #F6F5F0`, `--color-surface: #FFFFFF`, `--color-surface-subtle: #F0F4EC`, `--color-primary: #245734`, `--color-primary-hover: #1B4328`, `--color-primary-soft: #E7F2EA`, `--color-text: #18221B`, `--color-text-secondary: #526056`, `--color-border: #DCE2DA`, `--color-success: #1F7A45`, `--color-warning: #B26A00`, `--color-warning-soft: #FFF6E5`, `--color-danger: #B3261E`, `--color-danger-soft: #FDECEC`
    - Spacing scale (`4, 8, 12, 16, 20, 24, 32, 40`), Radii (`8, 12, 16, 20, 999`), Shadows (`--shadow-card`, `--shadow-sheet`), Layout (`--sidebar-w: 240px`, `--bottom-nav-h: 64px`, `--touch-min: 44px`)
    - **Alias legacy variables** (`--primary`, `--primary-soft`, `--background`, `--surface`, `--text`, `--muted`, `--border`, `--warning`, `--danger`, `--shadow`) ให้ชี้ไปที่ tokens ใหม่ เพื่อให้หน้าที่ยังไม่รื้อ (`CreativePreviewScreen`, `WalletScreen`, `ProductInputScreen`) ได้สีธีมใหม่อัตโนมัติโดยไม่พัง
- **`web/src/styles/base.css`:**
  - Typography defaults (`Noto Sans Thai`, `Inter`), `.tabular-nums`, `:focus-visible` outline สี `--color-primary`, touch target ขั้นต่ำ 44px สำหรับปุ่ม/ไอคอน UI primitives และ class สไตล์สำหรับ `ui-btn`, `ui-card`, `ui-badge`, `ui-banner`, `ui-stepper`, `ui-state`
- **`web/src/styles/layout.css`:**
  - Layout styles สำหรับ Unified AppShell (`.shell`, `.shell-sidebar`, `.shell-wallet-card`, `.shell-main`, `.shell-topbar`, `.shell-bottom-nav`, `.shell-wallet-pill`) รองรับ Responsive ตั้งแต่ `360px` ถึง `1440px+`
- **`web/src/main.tsx`:**
  - Import CSS ตามลำดับ: `tokens.css` → `base.css` → `layout.css` → `styles.css` (ให้ `styles.css` ยังทำงานกับหน้าที่ยังไม่รื้อได้ครบ)

### 4.2 Reusable UI Primitives (`web/src/shared/ui/`)
เขียน TypeScript strict (ห้ามใช้ `any`), Pure CSS class names และ accessible semantics (`aria-*`, `role`):
- **`Icon.tsx`:** Crisp inline SVG icons (stroke-based `24x24`, `currentColor`) ชุดจำเป็น: `plusCircle`, `projects`, `wallet`, `character`, `check`, `alertTriangle`, `x`, `puzzle`, `chevronLeft`, `sparkles`, `refresh`
- **`Button.tsx`:** Variants `primary | outline | ghost | danger`, sizes `sm | md | lg`, `loading` spinner state, `fullWidth`
- **`Card.tsx`:** Variants `default | subtle | flat`, padding `sm | md | lg`
- **`Badge.tsx`:** Tones `neutral | primary | success | warning | danger`
- **`Banner.tsx`:** Tones `info | success | warning | danger`, optional `icon`, `action`, `onDismiss`
- **`Stepper.tsx`:** 4-Step Creation Stepper (`1. สินค้า` → `2. รีวิว Prompt` → `3. สร้างวิดีโอ` → `4. ผลลัพธ์`) + export pure helper `getCreationStep(pathname: string): number | null` และ `getStepStatuses(activeStep: number)` เพื่อให้ทดสอบ unit test ใน Node ได้
- **`StateViews.tsx`:** `LoadingState`, `EmptyState`, `ErrorState` (พร้อมปุ่ม Retry)
- **`index.ts`:** Barrel export ทั้งหมด

### 4.3 Shared Real `WalletContext` (`web/src/features/wallet/WalletContext.tsx`)
- ใช้ `getWallet()` จาก `./walletRepository` เพื่อโหลดยอดเงินจริงจาก Backend `/v1/wallet` (**ห้าม hardcode mock balance เช่น `25000` เด็ดขาด**)
- State shape: `{ wallet: WalletSummary | null; loading: boolean; error: string | null; refresh: () => Promise<void> }`
- Export pure helper `formatWalletPill(wallet: WalletSummary | null, loading: boolean, error: string | null): string`:
  - `loading && !wallet` → `'กำลังโหลด...'`
  - `error && !wallet` → `'เชื่อมต่อไม่ได้'`
  - `wallet !== null` → `formatSatang(wallet.availableSatang)`
  - อื่น ๆ → `'—'`
- **`WalletScreen.tsx`:** เรียก `void refresh()` จาก `useWallet()` หลัง `handleTopup()` สำเร็จ เพื่อให้ยอดใน Sidebar / Mobile Wallet Pill อัปเดตตรงกันทันที

### 4.4 Unified `AppShell` & `App.tsx` Routing
- **`web/src/shared/AppShell.tsx`:**
  - **Desktop (`≥ 1024px`):** แสดง Left Sidebar (`240px`) **ถาวรทุก route** (รวมถึง `/creative`, `/progress`, `/result` — ไม่ซ่อนหายเหมือนเดิม), Brand Logo `AffiliateVideo`, Nav 4 รายการด้วย SVG `<Icon />` (`สร้างวิดีโอ`, `โปรเจกต์`, `กระเป๋าเงิน`, `ตัวละครของฉัน`), และ **Wallet Quick Balance Card** ด้านล่าง Sidebar แสดงยอดจริงจาก `useWallet()` กดไป `/wallet` ได้
  - **Mobile / Tablet (`< 1024px`):**
    - แสดง Bottom Navigation Bar 4 แท็บ **เฉพาะหน้าหลัก** (`/create`, `/projects`, `/wallet`, `/characters`) และ **ซ่อนอัตโนมัติ** เมื่ออยู่ใน Creation Sub-routes (`/creative`, `/progress`, `/result`, `/projects/:projectId/*`) เพื่อไม่ให้ซ้อนกับ Sticky Primary CTA
    - แสดง Compact Wallet Pill มุมขวาบนเมื่ออยู่ใน Creation Sub-routes หรือหน้าหลักตามที่เหมาะสม
  - Export pure helper `shouldShowBottomNav(pathname: string): boolean` สำหรับ unit test
  - **Creation Stepper:** แสดง 4-Step `<Stepper />` ใน top bar อัตโนมัติเมื่อ `getCreationStep(pathname) !== null`
- **`web/src/App.tsx`:**
  - **ถอด `<ExtensionGate>` ออกจาก root** เพื่อไม่ให้บล็อกการเข้าหน้า `/wallet`, `/projects`, `/characters`
  - ครอบ `<Routes>` ด้วย `<WalletProvider>` และ `<CreativePreviewProvider>`
  - Route ทุกหน้าผ่าน `<AppShell />` (คง path เดิมครบทั้ง `/create`, `/creative`, `/progress`, `/result`, `/projects`, `/wallet`, `/characters` และ fallback `* → /create`)

### 4.5 Non-Blocking `ExtensionBanner` (`web/src/features/product_input/ExtensionBanner.tsx`)
- แทนที่ `ExtensionGate.tsx` (ลบไฟล์ `ExtensionGate.tsx` ทิ้งหลังย้ายเสร็จ)
- ตรวจการติดตั้งด้วย `createShopeeExtensionBridge().isInstalled()` (poll ทุก 3 วินาทีเฉพาะเมื่อยังไม่พบ และหยุดทันทีเมื่อพบหรือ unmount)
- **เมื่อพบ Extension แล้ว** หรือผู้ใช้กดปุ่มปิด (`×` dismiss): **ไม่แสดง banner**
- **เมื่อยังไม่พบ:** แสดง `<Banner tone="warning">` แบบ non-blocking ด้านบนหน้า Product Input:
  - หัวข้อ: `"ยังไม่ได้เชื่อมต่อ Chrome Extension (ไม่บล็อกการใช้งานหน้าอื่น)"`
  - คำอธิบาย: `"คุณยังเข้าหน้ากระเป๋าเงิน, โปรเจกต์ และตัวละครได้ปกติ ติดตั้ง Extension เพื่อดึงรูปจากแท็บ Shopee อัตโนมัติ"`
  - ปุ่ม **`ดูวิธีติดตั้ง`** (เปิด Modal/Sheet อธิบาย 4 ขั้นตอนเหมือนเดิม + ปุ่ม `"ตรวจสอบอีกครั้ง"`) และปุ่ม **`×`** ซ่อน banner ได้
- **`ProductInputScreen.tsx`:** แทรก `<ExtensionBanner />` ไว้บนสุดภายใน `<div className="app-content">` เท่านั้น **ห้ามแก้ส่วนอื่นของ `ProductInputScreen.tsx`**

### 4.6 Pure Unit Tests (Node Vitest)
- **`web/src/shared/ui/stepper.test.ts`:** ทดสอบ `getCreationStep` (ครบทุก route: `/create`, `/creative`, `/progress`, `/result`, `/projects/p1/preview`, `/projects/p1/runs/r1`, `/projects/p1/result`, `/wallet`, `/projects`, `/characters`), `getStepStatuses` (`done`/`active`/`pending`), และ `shouldShowBottomNav`
- **`web/src/features/wallet/walletContext.test.ts`:** ทดสอบ `formatWalletPill` ครบทุกสถานะ (loading, error, real satang value `0`, `10000`, `32550`)

---

## 5. Acceptance Criteria (Definition of Done)

- [x] ไม่มี npm/Go dependency ใหม่ถูกเพิ่ม (`package.json`, `package-lock.json`, `go.mod` ไม่เปลี่ยน)
- [x] ไม่มี `<ExtensionGate>` เหลืออยู่ใน repo; เข้า `/wallet`, `/projects`, `/characters` ได้โดยไม่ถูกบล็อก
- [x] `WalletContext` อ่านยอดจริงจาก `/v1/wallet` เท่านั้น (ไม่มี hardcoded mock balance) และอัปเดตเมื่อเติมเงินใน `WalletScreen`
- [x] Unified `AppShell` แสดง Desktop Sidebar ถาวรทุก route, SVG Icons แทน Unicode glyphs, Wallet Balance card/pill, 4-Step Stepper ใน Creation Flow, และซ่อน Mobile Bottom Nav ใน sub-routes
- [x] Fonts `Noto Sans Thai` + `Inter` และ Modular CSS (`tokens.css`, `base.css`, `layout.css`) โหลดถูกต้องโดยไม่ทำหน้าเดิมพัง
- [x] `cd web && npm test && npm run typecheck && npm run build` ผ่าน 100% (รวม test ใหม่ทั้ง 2 ไฟล์)
- [x] `cd backend && CGO_ENABLED=0 go test ./... && go vet ./...` และ `node --test worker/test/*.test.mjs` ยังผ่าน 100%
- [x] ไม่มีไฟล์ใดนอกรายการ `Allowed Files / Scope` ถูกแก้ไข

---

## 6. Required Verification Commands

Copilot ต้องรันคำสั่งทั้งหมดด้านล่างและแนบผลลัพธ์จริงลงใน Handoff Report:

```bash
cd web && npm test && npm run typecheck && npm run build
cd backend && CGO_ENABLED=0 go test ./... && go vet ./...
node --test worker/test/*.test.mjs
git status -s
git diff --stat
```

---

## 7. Handoff Report Template (Write to Repo)

เมื่อทำเสร็จ ให้เขียนรายงานฉบับเต็มลงไฟล์ **`docs/handoffs/reports/TASK-002-report.md`** เพื่อให้ Antigravity เปิดอ่านตรวจ QA ตรงจาก Repo (ใช้สถานะ `READY_FOR_TEST` / "พร้อมให้ test" — ห้ามรายงานว่า "เสร็จแล้ว" ก่อนผ่านการทดสอบจริง):

```markdown
# TASK-002 Handoff Report — Phase 1: Design System & Unified App Shell

- **Task ID:** `TASK-002`
- **Status:** `READY_FOR_TEST` (หรือ `BLOCKED`)
- **Date:** YYYY-MM-DD

## 1. Changed Files
- (รายการไฟล์ที่สร้าง/แก้ไข/ลบทั้งหมด)

## 2. Summary of Changes
- (สรุปการแก้แต่ละข้อแบบกระชับ)

## 3. Verification Results (Actual Output)
- `cd web && npm test && npm run typecheck && npm run build` → (ผลจริง)
- `cd backend && CGO_ENABLED=0 go test ./... && go vet ./...` → (ผลจริง)
- `node --test worker/test/*.test.mjs` → (ผลจริง)
- `git status -s` / `git diff --stat` → (ผลจริง)

## 4. Notes / Risks / Deviations
- (ข้อสังเกตเพิ่มเติม หรือระบุ "ไม่มี")
```

ในแชทให้ตอบสั้น ๆ พร้อมยืนยัน path `docs/handoffs/reports/TASK-002-report.md` ครับ

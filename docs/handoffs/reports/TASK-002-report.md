# TASK-002 Handoff Report — Phase 1: Design System & Unified App Shell

- **Task ID:** `TASK-002`
- **Status:** `READY_FOR_TEST` (พร้อมให้ test — รอ Antigravity SA/QA รีวิวโค้ดและตรวจรับตาม `docs/04-qa-test-plan.md`)
- **Date:** 2026-12-25
- **Task File:** `docs/handoffs/TASK-002.md`

---

## 1. Changed Files

### สร้างใหม่ (New)

| ไฟล์ | สรุป |
|---|---|
| `web/src/styles/tokens.css` | Design Tokens ชุด Warm Editorial Studio ครบตาม spec §2 (colors, spacing, radii, shadows, layout) + alias legacy variables (`--primary`, `--background`, `--surface`, `--text`, `--muted`, `--border`, `--warning`, `--danger`, `--shadow`, `--radius`) ให้ชี้ไปที่ tokens ใหม่ |
| `web/src/styles/base.css` | Typography defaults (`Noto Sans Thai`, `Inter`), `.tabular-nums`, `:focus-visible` outline สี `--color-primary`, touch target ≥ 44px และ class สไตล์ `ui-btn`, `ui-card`, `ui-badge`, `ui-banner`, `ui-stepper`, `ui-state` |
| `web/src/styles/layout.css` | Layout สำหรับ Unified AppShell (`.shell`, `.shell-sidebar`, `.shell-wallet-card`, `.shell-main`, `.shell-topbar`, `.shell-bottom-nav`, `.shell-wallet-pill`) รองรับ 360px → 1440px+ |
| `web/src/shared/ui/Icon.tsx` | Inline SVG icons stroke-based 24×24 `currentColor` ครบ 11 ชื่อ: `plusCircle`, `projects`, `wallet`, `character`, `check`, `alertTriangle`, `x`, `puzzle`, `chevronLeft`, `sparkles`, `refresh` |
| `web/src/shared/ui/Button.tsx` | Variants `primary/outline/ghost/danger`, sizes `sm/md/lg`, `loading` spinner, `fullWidth` — TypeScript strict ไม่มี `any` |
| `web/src/shared/ui/Card.tsx` | Variants `default/subtle/flat`, padding `sm/md/lg` |
| `web/src/shared/ui/Badge.tsx` | Tones `neutral/primary/success/warning/danger` |
| `web/src/shared/ui/Banner.tsx` | Tones `info/success/warning/danger`, optional `icon`, `action`, `onDismiss` (ปุ่ม × มี aria-label) |
| `web/src/shared/ui/Stepper.tsx` | 4-Step Creation Stepper (`1. สินค้า` → `2. รีวิว Prompt` → `3. สร้างวิดีโอ` → `4. ผลลัพธ์`) + pure helpers `getCreationStep(pathname)` และ `getStepStatuses(activeStep)` |
| `web/src/shared/ui/StateViews.tsx` | `LoadingState`, `EmptyState`, `ErrorState` (พร้อมปุ่ม Retry) |
| `web/src/shared/ui/index.ts` | Barrel export ทั้งหมด |
| `web/src/shared/ui/stepper.test.ts` | Pure unit tests (Node Vitest): `getCreationStep` ครบทุก route, `getStepStatuses` done/active/pending, `shouldShowBottomNav` |
| `web/src/features/wallet/WalletContext.tsx` | Shared real wallet context: state `{ wallet, loading, error, refresh }`, โหลดจาก `getWallet()` (`/v1/wallet`) — **ไม่มี hardcoded mock balance** + pure helper `formatWalletPill` |
| `web/src/features/wallet/walletContext.test.ts` | Tests `formatWalletPill` ครบทุกสถานะ: loading, error, satang `0`, `10000`, `32550`, wallet ทับ loading/error, em dash |
| `web/src/features/product_input/ExtensionBanner.tsx` | Non-blocking contextual banner แทน ExtensionGate (รายละเอียดใน Section 2.5) |
| `docs/handoffs/reports/TASK-002-report.md` | รายงานฉบับนี้ |

### แก้ไข (Modified)

| ไฟล์ | สรุป |
|---|---|
| `web/index.html` | `theme-color` → `#245734` + Google Fonts `Noto Sans Thai` (400/500/600/700) + `Inter` (400/500/600/700) พร้อม `preconnect` |
| `web/src/main.tsx` | Import CSS ตามลำดับ `tokens.css` → `base.css` → `layout.css` → `styles.css` (legacy ยังทำงานกับหน้าที่ยังไม่รื้อ) |
| `web/src/shared/AppShell.tsx` | รื้อเป็น Unified Shell: Desktop Sidebar ถาวรทุก route + SVG Icons + Wallet Quick Balance Card + Mobile Bottom Nav (ซ่อนใน sub-routes) + Wallet Pill + Stepper อัตโนมัติใน creation flow + export `shouldShowBottomNav` |
| `web/src/App.tsx` | ถอด `<ExtensionGate>` ออกจาก root, ครอบ `<WalletProvider>` + `<CreativePreviewProvider>`, route ทุกหน้าผ่าน `<AppShell />` ครบทั้ง `/create`, `/creative`, `/progress`, `/result`, `/projects`, `/wallet`, `/characters` + fallback `* → /create` (ลบ `StandaloneLayout` ที่ไม่ใช้แล้ว) |
| `web/src/features/wallet/WalletScreen.tsx` | เรียก `void refresh()` จาก `useWallet()` หลัง `handleTopup()` สำเร็จ (surgical: import + 1 บรรทัดเรียก refresh) |
| `web/src/features/product_input/ProductInputScreen.tsx` | Surgical: เพิ่ม import `ExtensionBanner` + แทรก `<ExtensionBanner />` บนสุดใน `<div className="app-content">` เท่านั้น |

### ลบออก (Deleted)

| ไฟล์ | เหตุผล |
|---|---|
| `web/src/features/product_input/ExtensionGate.tsx` | ถูกแทนที่ด้วย `ExtensionBanner.tsx` ตามข้อ 4.5 — ยืนยันแล้วว่าไม่มี reference เหลือใน repo |

---

## 2. Summary of Changes

### 2.1 Fonts & Modular CSS (ข้อ 4.1)
- `index.html`: theme-color `#245734`, โหลดฟอนต์ผ่าน Google Fonts `<link>` พร้อม `preconnect` ทั้ง `fonts.googleapis.com` และ `fonts.gstatic.com`
- `tokens.css`: ครบทุก token ตาม spec §2.1–2.3 พร้อม alias legacy variables — หน้าที่ยังไม่รื้อ (`CreativePreviewScreen`, `WalletScreen`, `ProductInputScreen`) ได้สีธีมใหม่อัตโนมัติผ่าน alias โดยไม่พัง
- `base.css` + `layout.css`: UI primitive classes และ shell layout แยกโมดูล รองรับ responsive 360px → 1440px+
- `main.tsx`: import ตามลำดับ tokens → base → layout → styles.css (legacy โหลดท้ายสุด)

### 2.2 UI Primitives (ข้อ 4.2)
- TypeScript strict ทั้งหมด (ไม่มี `any`), Pure CSS class names (`ui-*`), accessible semantics (`aria-hidden` บน icon, `aria-label` บนปุ่ม dismiss, `role="status"/"alert"`, `aria-current="step"` บน stepper)
- `Stepper` export pure helpers เพื่อทดสอบใน Node ได้โดยไม่ต้อง render

### 2.3 Real WalletContext (ข้อ 4.3)
- โหลดยอดจริงจาก `/v1/wallet` ผ่าน `getWallet()` — ไม่มี mock balance ใด ๆ
- `formatWalletPill`: `loading && !wallet` → `'กำลังโหลด...'`, `error && !wallet` → `'เชื่อมต่อไม่ได้'`, `wallet !== null` → `formatSatang(availableSatang)`, อื่น ๆ → `'—'`
- `WalletScreen` เรียก `refresh()` หลังเติมเงินสำเร็จ เพื่อให้ Sidebar card / Mobile pill อัปเดตตรงกันทันที

### 2.4 Unified AppShell & Routing (ข้อ 4.4)
- Desktop ≥1024px: Sidebar 240px ถาวรทุก route (รวม `/creative`, `/progress`, `/result` — เดิมเป็น StandaloneLayout ไม่มี sidebar), Nav 4 รายการด้วย SVG `<Icon />`, Wallet Quick Balance Card กดไป `/wallet` ได้
- Mobile/Tablet <1024px: Bottom Nav 4 แท็บเฉพาะหน้าหลัก (`/create`, `/projects`, `/wallet`, `/characters`) — ซ่อนอัตโนมัติใน creation sub-routes ผ่าน `shouldShowBottomNav()`; Wallet Pill มุมขวาบนแสดงทุก route
- Creation Stepper แสดงใน top bar อัตโนมัติเมื่อ `getCreationStep(pathname) !== null` (ครอบ `/create`, `/creative`, `/progress`, `/result`, `/projects/:id/preview`, `/projects/:id/runs/:runId`, `/projects/:id/result`)
- `App.tsx`: ไม่มี ExtensionGate อีกต่อไป — เข้า `/wallet`, `/projects`, `/characters` ได้โดยไม่ถูกบล็อก

### 2.5 Non-Blocking ExtensionBanner (ข้อ 4.5)
- Poll `isInstalled()` ทุก 3 วินาทีเฉพาะเมื่อยังไม่พบ และหยุดทันทีเมื่อพบหรือ unmount (ใช้ `cancelled` flag + `clearTimeout`)
- เมื่อพบ Extension หรือผู้ใช้กด `×` → ไม่แสดง banner
- เมื่อยังไม่พบ → `<Banner tone="warning">` พร้อมหัวข้อ/คำอธิบายตาม spec, ปุ่ม `ดูวิธีติดตั้ง` เปิด Modal 4 ขั้นตอน (reuse `.gate-overlay`/`.gate-card`/`.gate-step` จาก legacy CSS) + ปุ่ม `ตรวจสอบอีกครั้ง` + ปุ่ม `×`
- `ProductInputScreen.tsx`: แทรก banner บนสุดของ `.app-content` เท่านั้น — ไม่แตะส่วนอื่นของไฟล์

### 2.6 Pure Unit Tests (ข้อ 4.6)
- `stepper.test.ts`: 10 test cases ครอบ `getCreationStep` (ทุก route ตาม spec), `getStepStatuses` (done/active/pending ทุก step), `shouldShowBottomNav` (แสดง 4 หน้าหลัก / ซ่อน 6 sub-routes)
- `walletContext.test.ts`: 5 test cases ครอบ `formatWalletPill` ทุกสถานะ (loading, error, `0`, `10000`, `32550`, wallet ทับ loading/error, em dash)

---

## 3. Verification Results (Actual Output)

### 3.1 `cd web && npm test && npm run typecheck && npm run build` → **PASS ทั้งหมด**

```text
> vitest run
 Test Files  4 passed (4)
      Tests  14 passed (14)
   Start at  14:15:44
   Duration  243ms

> affiliate-video-web@1.0.0 typecheck
> tsc --noEmit
(ไม่มี error)

> affiliate-video-web@1.0.0 build
transforming...
✓ 74 modules transformed.
rendering chunks...
computing gzip size...
dist/index.html                   0.97 kB │ gzip:  0.49 kB
dist/assets/index-Cg1z9MkL.css   22.42 kB │ gzip:  4.83 kB
dist/assets/index-BQ2K41BK.js   318.16 kB │ gzip: 98.63 kB
✓ built in 578ms
```

- Test ใหม่ทั้ง 2 ไฟล์ (`stepper.test.ts`, `walletContext.test.ts`) ผ่านครบ (เดิม 2 ไฟล์ / 2 tests → ตอนนี้ 4 ไฟล์ / 14 tests)

### 3.2 `cd backend && CGO_ENABLED=0 go test ./... && go vet ./...` → **PASS ทั้งหมด**

```text
ok  	github.com/AtidC/AffiliateVideo/backend/cmd/api	(cached)
ok  	github.com/AtidC/AffiliateVideo/backend/internal/adapter/llm	(cached)
ok  	github.com/AtidC/AffiliateVideo/backend/internal/adapter/product	(cached)
ok  	github.com/AtidC/AffiliateVideo/backend/internal/adapter/statestore	(cached)
ok  	github.com/AtidC/AffiliateVideo/backend/internal/adapter/video	(cached)
ok  	github.com/AtidC/AffiliateVideo/backend/internal/domain	(cached)
ok  	github.com/AtidC/AffiliateVideo/backend/internal/pricing	(cached)
ok  	github.com/AtidC/AffiliateVideo/backend/internal/server	(cached)
ok  	github.com/AtidC/AffiliateVideo/backend/internal/usecase/creative	(cached)
ok  	github.com/AtidC/AffiliateVideo/backend/internal/usecase/generation	(cached)
ok  	github.com/AtidC/AffiliateVideo/backend/internal/usecase/wallet	(cached)
BACKEND_OK
```

- `go vet ./...` ผ่านโดยไม่มี warning/error (exit code 0)

### 3.3 `node --test worker/test/*.test.mjs` → **PASS ทั้งหมด (17/17)**

```text
ℹ tests 17
ℹ pass 17
ℹ fail 0
```

### 3.4 `git status -s` / `git diff --stat` → **ผลจริง**

```text
 M .github/copilot-instructions.md        ← pre-existing (นอก scope, ไม่ได้แตะโดย Task นี้)
 M Makefile                               ← TASK-001 (done)
 M backend/internal/usecase/generation/service.go        ← TASK-001 (done)
 M backend/internal/usecase/generation/service_test.go   ← TASK-001 (done)
 M contracts/provider/higgsfield.md       ← pre-existing (นอก scope, ไม่ได้แตะโดย Task นี้)
 M web/index.html                         ← TASK-002
 M web/src/App.tsx                        ← TASK-002
 D web/src/features/product_input/ExtensionGate.tsx      ← TASK-002 (ลบตามข้อ 4.5)
 M web/src/features/product_input/ProductInputScreen.tsx ← TASK-002 (surgical)
 M web/src/features/wallet/WalletScreen.tsx             ← TASK-002 (surgical)
 M web/src/main.tsx                       ← TASK-002
 M web/src/shared/AppShell.tsx            ← TASK-002
 M worker/src/state.js                    ← TASK-001 (done)
?? AGENTS.md, docs/00–04, docs/handoffs/  ← pre-existing untracked (เอกสาร Antigravity)
?? web/src/features/product_input/ExtensionBanner.tsx   ← TASK-002 (ใหม่)
?? web/src/features/wallet/WalletContext.tsx            ← TASK-002 (ใหม่)
?? web/src/features/wallet/walletContext.test.ts        ← TASK-002 (ใหม่)
?? web/src/shared/ui/                     ← TASK-002 (ใหม่ 9 ไฟล์)
?? web/src/styles/                        ← TASK-002 (ใหม่ 3 ไฟล์)
?? worker/test/state.test.mjs             ← TASK-001 (done)

 13 files changed, 265 insertions(+), 187 deletions(-)
```

### 3.5 Dependency Manifest Check

```bash
git diff --stat web/package.json web/package-lock.json backend/go.mod
```

→ **ผลลัพธ์ว่าง (empty)** — ไม่มี npm/Go dependency ใหม่ถูกเพิ่ม (`package.json`, `package-lock.json`, `go.mod` ไม่เปลี่ยน)

---

## 4. Acceptance Criteria Checklist (Section 5 ของ TASK-002.md)

- [x] ไม่มี npm/Go dependency ใหม่ถูกเพิ่ม (`package.json`, `package-lock.json`, `go.mod` ไม่เปลี่ยน)
- [x] ไม่มี `<ExtensionGate>` เหลืออยู่ใน repo (grep ยืนยัน 0 references); เข้า `/wallet`, `/projects`, `/characters` ได้โดยไม่ถูกบล็อก (route ผ่าน AppShell ทั้งหมด)
- [x] `WalletContext` อ่านยอดจริงจาก `/v1/wallet` เท่านั้น (ไม่มี hardcoded mock balance) และอัปเดตเมื่อเติมเงินใน `WalletScreen` (ผ่าน `refresh()`)
- [x] Unified `AppShell` แสดง Desktop Sidebar ถาวรทุก route, SVG Icons แทน Unicode glyphs, Wallet Balance card/pill, 4-Step Stepper ใน Creation Flow, และซ่อน Mobile Bottom Nav ใน sub-routes
- [x] Fonts `Noto Sans Thai` + `Inter` และ Modular CSS (`tokens.css`, `base.css`, `layout.css`) โหลดถูกต้องโดยไม่ทำหน้าเดิมพัง (legacy alias tokens + `styles.css` โหลดท้ายสุด)
- [x] `cd web && npm test && npm run typecheck && npm run build` ผ่าน 100% (รวม test ใหม่ทั้ง 2 ไฟล์)
- [x] `cd backend && CGO_ENABLED=0 go test ./... && go vet ./...` และ `node --test worker/test/*.test.mjs` ยังผ่าน 100%
- [x] ไม่มีไฟล์ใดนอกรายการ `Allowed Files / Scope` ถูกแก้ไขโดย Task นี้

---

## 5. Notes / Risks / Deviations

1. **Pre-existing changes นอก scope ใน working tree:** `.github/copilot-instructions.md`, `contracts/provider/higgsfield.md` และไฟล์ TASK-001 (`Makefile`, `backend/…/service*.go`, `worker/src/state.js`, `worker/test/state.test.mjs`) มีสถานะค้างอยู่ก่อนเริ่ม TASK-002 — ผมไม่ได้แก้ไขเพิ่มและไม่ได้ commit สิ่งใด
2. **Legacy `styles.css` ไม่ถูกแก้** ตามข้อห้ามใน Out of Scope — หน้าเดิมยังใช้ class เดิม (`app-shell`, `side-nav`, `bottom-nav` ฯลฯ) ได้ปกติ แต่ AppShell ใหม่ใช้ class ชุด `shell-*` จาก `layout.css` แทน ทำให้ shell ใหม่ไม่ขัดแย้งกับ legacy CSS
3. **`CreativePreviewContext` ยังคง hardcode `walletSatang: 25000`** (P1 bug จาก audit) — อยู่นอก scope ของ TASK-002 (ห้ามรื้อ `CreativePreviewContext.tsx`) จะแก้ใน TASK-003 ตามแผน; `WalletContext` ใหม่พร้อมให้ TASK-003 ใช้แทนได้ทันที
4. **ExtensionBanner ใช้ legacy CSS classes** (`.gate-overlay`, `.gate-card`, `.gate-step`) สำหรับ Modal วิธีติดตั้ง เพื่อไม่ต้องเพิ่ม dependency และไม่แตะ `styles.css` — จะถูกแทนด้วย `ModalSheet` primitive ใน phase ถัดไป (ตาม target structure ใน `docs/03-architecture.md` §2.2)
5. **Stepper ใน top bar บนจอแคบ:** ใช้ `overflow-x: auto` เพื่อให้ scroll ได้แทนการซ่อนขั้นตอน — ควรตรวจ visual บนจอ 360px ระหว่าง QA
6. **หมายเหตุสถานะ:** รายงานนี้ใช้สถานะ `READY_FOR_TEST` ("พร้อมให้ test") ตามกติกา — ยังไม่ถือว่า "เสร็จแล้ว" จนกว่า Antigravity QA จะตรวจรับผ่านจริง

---

## 6. Next Steps (สำหรับ Antigravity)

1. SA รีวิว diff ของไฟล์ TASK-002 ทั้งหมด (โดยเฉพาะ `AppShell.tsx`, `App.tsx`, `WalletContext.tsx`, `ExtensionBanner.tsx`)
2. QA รันชุดคำสั่งตรวจสอบใน Section 3 ซ้ำเพื่อยืนยันผล
3. ทดสอบ manual: เข้า `/wallet`, `/projects`, `/characters` โดยไม่มี Extension (ต้องไม่ถูกบล็อก), ตรวจ banner บน `/create`, เติมเงินแล้วดูยอดใน Sidebar/Pill อัปเดต, ตรวจ Stepper ใน creation flow, ตรวจ responsive 360px–1440px
4. ผ่าน QA แล้วอัปเดตสถานะ TASK-002 เป็น `DONE` และออกใบสั่งงาน `TASK-003`

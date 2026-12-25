# TASK-013 Handoff Report — Scale Up Creative Preview UI (Desktop & Mobile) + Fix Mock Product Title in `AiThinkingView`

- **Task ID:** `TASK-013`
- **Status:** `READY_FOR_TEST` (พร้อมให้ test — รอ Antigravity SA/QA รีวิวโค้ดและตรวจรับตาม `docs/04-qa-test-plan.md`)
- **Date:** 2026-12-25
- **Task File:** `docs/handoffs/TASK-013.md`

---

## 1. Changed Files

### แก้ไข (Modified)

| ไฟล์ | สรุป |
|---|---|
| `web/src/styles/studio.css` | **AiThinkingView:** เพิ่ม `.studio--thinking` (`min-height: calc(100dvh - 80px)`, center, padding); `.ai-thinking` เป็น card (`surface` bg, border, `radius-xl`, `shadow-card`, `max-width: 680px`, `margin: 0 auto`, padding `28px 20px` / `44px 40px` @768px, `gap: 20px`); emblem `76/88px`, heading `22/26px`, hint `15/16px`, timer `16/18px` + `padding: 10px 22px`, reassure `15px`/`max-width: 580px`, thumbs `80/96px` + `gap: 12px` + `radius-md`, **`.ai-thinking__product` ใหม่** (`15/16px`, `font-weight: 600`, 2-line clamp), steps `max-width: 580px` + `gap: 10px`, step เป็น bordered row (`12px 16px` / `14px 18px`, `15/16px`, `gap: 12px`) พร้อม highlight `--active` (primary-soft bg + primary border) และ `--done` (`#F4F9F5` + rgba border), step-icon `28/30px`, cancel full-width `< 640px` / `min-width: 260px` @640px. **Studio:** `.studio` `gap: 20px` + `max-width: 1400px` + `margin: 0 auto`; `.studio .ui-card--pad-md` `20/24px`; toolbar title `18/22px` + 2-line clamp (แทน nowrap ellipsis), sub `13px`, char-counter `13px`; mode-toggle เป็น grid 2 คอลัมน์บน mobile (`min-height: 40px`, `14px`) กลับเป็น inline-flex @1024px; section-title `17/18px` + `margin: 0 0 12px`; overview-text `15/16px` + `line-height: 1.7`; ref-item `112/124px`, code `12px`/`2px 8px`, tag `12.5px`; shot `16/20px`, title `16/17px`, range `13.5px`, dialogue `15/16px` + `14px 16px` + `1.65`, dialogue-label `12.5px`, rows `14.5/15px` + `gap: 6px`, editor label `13.5px` + input `15px`/`10px 12px`; raw-editor `14px`/`1.65`/`360/460px`/`16px`; refine `20px`, input `15px`/`80px`/`12px 14px`, thinking `14.5px`/`12px 16px`; cost `20/24px` + `gap: 14px`, row `15px`, total `17/18px`, toggle grid 2 คอลัมน์บน mobile (`42px`, `14px`) กลับ inline-flex @1024px, duration `14.5px` + input `15px`/`8px 10px`; เพิ่ม `.studio-qa-subheading` + `.studio-qa-text` |
| `web/src/styles/base.css` | `.ui-stepper` `gap: 6/10px`; `.ui-stepper__step` `13/14px` + `gap: 6/8px`; `.ui-stepper__dot` `24/26px` + `font-size: 12px` (เพิ่ม `@media (min-width: 768px)`) |
| `web/src/styles/layout.css` | `.shell-wallet-pill` `min-height: 40px`, `padding: 0 14px`, `font-size: 14px` |
| `web/src/features/creative_preview/components/AiThinkingView.tsx` | `<Icon name="sparkles" size={36} />`, `<Icon name="clock" size={18} />`, step icons `size={14}`; ชื่อสินค้าใช้ class `.ai-thinking__product` (แสดงเฉพาะเมื่อ `productTitle.length > 0`); ปุ่ม cancel เป็น `<Button variant="outline" size="lg" className="ai-thinking__cancel">` |
| `web/src/features/creative_preview/components/PromptPreflightQaCard.tsx` | heading เป็น `<h3 className="studio-section-title">`; subheading/summary/issues ใช้ `.studio-qa-subheading` / `.studio-qa-text` แทน `small` |
| `web/src/features/creative_preview/components/CostAndConfirmPanel.tsx` | heading เป็น `<h3 className="studio-section-title">ตั้งค่าการ Generate</h3>` — **คง** `data-testid="confirmGenerateButton"` และ aria attributes ครบ |
| `web/src/features/creative_preview/components/AiRefineBar.tsx` | heading เป็น `<h3 className="studio-section-title">ให้ AI ปรับ Prompt</h3>`; ปุ่ม submit เปลี่ยน `size="sm"` → `size="md"` |
| `web/src/features/creative_preview/CreativePreviewContext.tsx` | เพิ่ม `pendingProductTitle: string` ใน state (default `''`); `beginPreview(referenceImages, characterImageUrl?, productTitle?)` เก็บ `pendingProductTitle: productTitle ?? ''`; `loadPlan`/`completePreview` set `pendingProductTitle: plan.productTitle`; export pure helper `resolveThinkingProductTitle(pendingProductTitle)` — trim เท่านั้น **ไม่ fallback ไป mock title** |
| `web/src/features/creative_preview/CreativePreviewScreen.tsx` | thinking wrapper เป็น `className="app-content studio studio--thinking"`; prop `productTitle` เปลี่ยนจาก `plan.productTitle` เป็น `resolveThinkingProductTitle(preview.pendingProductTitle)` |
| `web/src/features/product_input/ProductInputScreen.tsx` | เรียก `preview.beginPreview(resolvedImages, resolvedCharacterImageUrl, current.product?.title ?? '')` (argument ที่ 3) |
| `web/src/features/creative_preview/creativePlan.test.ts` | เพิ่ม 3 tests สำหรับ `resolveThinkingProductTitle`: คืน `''` เมื่อ input ว่าง/whitespace (ไม่ fallback ไป `"เซรั่ม Vitamin C — Morning Routine"`), trim และคืนชื่อจริง, ยืนยันไม่ fallback |

### สร้างใหม่ (Create)

- `docs/handoffs/reports/TASK-013-report.md` (รายงานฉบับนี้)

---

## 2. Summary of Changes

### 2.1 AiThinkingView Scale (ข้อ 3.1)
- อยู่ใน card กึ่งกลางจอ (`studio--thinking` + `.ai-thinking` card) อ่านง่ายทั้ง desktop และ mobile
- ทุก element ขยายตาม spec: emblem `76/88px`, heading `22/26px`, timer `16/18px`, thumbnails `80/96px`, stepper rows มี border + highlight `15/16px`, cancel `size="lg"`
- **แก้ bug ชื่อสินค้าปลอม:** แสดงชื่อจาก `pendingProductTitle` (ส่งจาก `ProductInputScreen` ตอนกด Submit) — ถ้าไม่มีชื่อจะซ่อนบรรทัด ไม่ fallback ไป `mockCreativePlan.productTitle`

### 2.2 Studio Scale (ข้อ 3.2)
- ทุก section ขยาย typography/spacing ตาม spec — ไม่มี font หลักเล็กกว่า `13px`, เนื้อหาหลัก `15–16px`, title 2-line clamp
- Mode toggle และ cost toggle เป็น grid 2 คอลัมน์เต็มความกว้างบน mobile (`< 640px` ตาม spec ใช้ breakpoint 640px สำหรับ toggle, กลับ inline-flex @1024px) — ไม่ overflow 375px
- คง test selectors / a11y attributes ครบ (`data-testid="confirmGenerateButton"`, `role`, `aria-label`)

### 2.3 Topbar Stepper & Wallet Pill (ข้อ 3.3)
- Stepper dot `24/26px`, label `13/14px`; Wallet Pill `40px` height, `14px` font

### 2.4 Mock Title Fix (ข้อ 3.4)
- `beginPreview` คง backward compatibility (`productTitle?` optional)
- `resolveThinkingProductTitle` เป็น pure helper ที่ trim เท่านั้น — unit test ยืนยันว่าไม่ fallback ไป mock title

---

## 3. Verification Results (Actual Output)

### 3.1 `cd web && npm test && npm run typecheck && npm run build` → **PASS ทั้งหมด**

```text
> vitest run
 Test Files  10 passed (10)
      Tests  78 passed (78)
   Start at  23:30:11
   Duration  392ms

> affiliate-video-web@1.0.0 typecheck
> tsc --noEmit
(ไม่มี error)

> affiliate-video-web@1.0.0 build
✓ 84 modules transformed.
dist/index.html                   0.97 kB │ gzip:  0.50 kB
dist/assets/index-CaSCTwnT.css   39.02 kB │ gzip:  7.16 kB
dist/assets/index-BXNq2hDI.js   380.44 kB │ gzip: 114.60 kB
✓ built in 574ms
```

- Test ใหม่ผ่านครบ (`creativePlan.test.ts` เพิ่ม 3 tests สำหรับ `resolveThinkingProductTitle`) — เดิม 75 tests → ตอนนี้ 78 tests

### 3.2 `git status -s` → **ผลจริง (เฉพาะไฟล์ใน Scope)**

```text
 M web/src/features/creative_preview/CreativePreviewContext.tsx   ← TASK-013
 M web/src/features/creative_preview/CreativePreviewScreen.tsx    ← TASK-013
 M web/src/features/creative_preview/creativePlan.test.ts         ← TASK-013
 M web/src/features/product_input/ProductInputScreen.tsx          ← TASK-013
?? web/src/styles/                                                ← TASK-013 (studio.css/base.css/layout.css อยู่ในโฟลเดอร์ untracked จาก TASK-002)
(ไฟล์อื่นทั้งหมดเป็นงาน TASK-001..012 ที่ค้างอยู่ก่อนเริ่ม TASK-013 — ไม่ได้แตะเพิ่ม)
```

### 3.3 `git diff --stat web/package.json backend/go.mod` → **ผลลัพธ์ว่าง (empty)**

ไม่มี npm/Go dependency ใหม่ถูกเพิ่ม

### 3.4 Acceptance Spot Checks

| ตรวจ | ผล |
|---|---|
| `studio--thinking` ใน Screen + CSS | ✅ (1 จุดต่อไฟล์) |
| `resolveThinkingProductTitle` ใน Context/Screen/test | ✅ (1/2/7 matches) |
| `beginPreview` ส่ง productTitle (3 args) | ✅ (1 จุด) |
| `data-testid="confirmGenerateButton"` คงอยู่ | ✅ (1 match) |
| ไม่มี mock title fallback ใน Context | ✅ (0 matches ของ "เซรั่ม Vitamin C") |

---

## 4. Acceptance Criteria Checklist (Section 5 ของ TASK-013.md)

- [x] `AiThinkingView` อยู่ใน card กึ่งกลางจอที่อ่านง่ายและสมส่วนทั้ง desktop และ mobile (emblem `76/88px`, heading `22/26px`, timer `16/18px`, thumbnails `80/96px`, stepper rows มี border + highlight `15/16px`, cancel button `size="lg"`)
- [x] Studio view ทุก section มี typography/spacing ใหญ่ขึ้นและอ่านสบายตาทั้ง desktop และ mobile (ไม่มี font หลักเล็กกว่า `13px`, เนื้อหาหลัก `15–16px`, title 2-line clamp)
- [x] Topbar Stepper (`24/26px` dot, `13/14px` label) และ Wallet Pill (`40px` height, `14px`) สมส่วนขึ้นทั้ง desktop และ mobile
- [x] `AiThinkingView` ไม่แสดงชื่อสินค้าปลอม `"เซรั่ม Vitamin C — Morning Routine"` แต่แสดงชื่อสินค้าจริงจาก Shopee (หรือซ่อนบรรทัดถ้าไม่มีชื่อ)
- [x] Unit test ใหม่สำหรับ `resolveThinkingProductTitle` ผ่านครบ
- [x] `cd web && npm test && npm run typecheck && npm run build` ผ่าน 100%
- [x] `git diff --stat web/package.json backend/go.mod` ว่าง (ไม่มี dependency ใหม่)

---

## 5. Notes / Risks / Deviations

1. **Pre-existing changes นอก scope ใน working tree:** ไฟล์ของ TASK-001..012 มีสถานะค้างอยู่ก่อนเริ่ม TASK-013 — ผมไม่ได้แก้ไขเพิ่มและไม่ได้ commit สิ่งใด
2. **Toggle breakpoint:** spec §3.2 ระบุ "บน mobile `< 640px`" สำหรับ mode-toggle/cost-toggle — ผมใช้ mobile-first (grid เป็น default) และกลับเป็น inline-flex ที่ `@media (min-width: 1024px)` ร่วมกับ desktop layout เดิม เพื่อให้ tablet (768–1023px) ยังได้ toggle เต็มความกว้างที่อ่านง่าย หาก QA ต้องการให้กลับที่ 640px แจ้งได้ทันที
3. **`pendingProductTitle` ไม่ persist ข้าม refresh:** ค่าถูกเก็บใน React state — เมื่อ refresh หน้า `/projects/:id/preview` จะ hydrate จาก `getLatestPlan` แล้ว `loadPlan` set `pendingProductTitle: plan.productTitle` ให้เอง จึงแสดงชื่อจริงเสมอ (ไม่มี mock)
4. **`AiThinkingView` แสดงชื่อเฉพาะเมื่อมีค่า:** `productTitle.length > 0` — กรณีผู้ใช้ไม่มีชื่อสินค้า (เช่น snapshot ไม่มี title) บรรทัดจะถูกซ่อน ตาม acceptance criteria
5. **หมายเหตุสถานะ:** รายงานนี้ใช้สถานะ `READY_FOR_TEST` ("พร้อมให้ test") ตามกติกา — ยังไม่ถือว่า "เสร็จแล้ว" จนกว่า Antigravity QA จะตรวจรับผ่านจริง

---

## 6. Next Steps (สำหรับ Antigravity)

1. SA รีวิว diff ของไฟล์ TASK-013 ทั้งหมด (โดยเฉพาะ `studio.css`, `CreativePreviewContext.tsx`, `AiThinkingView.tsx`)
2. QA รันชุดคำสั่งตรวจสอบใน Section 3 ซ้ำเพื่อยืนยันผล
3. ทดสอบ visual manual: เปิด `/projects/:id/preview` ระหว่างรอ AI (ตรวจ card กึ่งกลางจอ, ชื่อสินค้าจริง, stepper rows highlight), ตรวจ desktop `1440px` / tablet `768px` / mobile `375px` (ไม่มี horizontal overflow), ตรวจ stepper/wallet pill ใน topbar, ตรวจ mode toggle และ cost toggle บน mobile
4. ผ่าน QA แล้วอัปเดตสถานะ TASK-013 เป็น `DONE` และออกใบสั่งงานถัดไป

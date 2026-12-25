# TASK-013 — Scale Up Creative Preview UI (Desktop & Mobile) + Fix Mock Product Title in `AiThinkingView`

> **Status:** `DONE` *(Antigravity took over full UX/UI implementation 2026-12-25: polished preview + AiThinkingView + topbar stepper for desktop & mobile, fixed mock product title bug)*  
> **Assigned To:** Antigravity (UX/UI & Frontend UI Owner)  
> **Issued By:** Antigravity (PM / SA / UX-UI / QA)  
> **Depends On:** `TASK-011` (`DONE`)  
> **Report Output:** `docs/handoffs/reports/TASK-013-report.md`

---

## 1. Objective

1. **ปรับ scale และ visual hierarchy ของหน้า `/projects/:projectId/preview`** ให้อ่านง่ายและสมส่วนทั้ง **Desktop (`>= 1024px`, `>= 1440px`)** และ **Mobile (`375px–767px`)** ครอบคลุม 3 ส่วน:
   - **`AiThinkingView`** (สถานะรอ AI คิด 30–90 วินาที — เดิมลอยบนพื้นหลังเปล่า ไม่มี card, font `13–17px`, thumbnail `56px`, ไม่มีกรอบ stepper)
   - **Creative Preview Studio** (toolbar, overview, `@Image` strip, shot cards, raw editor, QA card, refine bar, cost panel)
   - **Topbar Creation Stepper & Wallet Pill** (เดิม stepper `12px`, dot `22px` ดูเล็กมากบน desktop และ mobile)
2. **แก้ bug ชื่อสินค้าปลอมใน `AiThinkingView` (พบจาก screenshot):**
   - ระหว่างรอ LLM หน้า `AiThinkingView` แสดง `"สินค้า: เซรั่ม Vitamin C — Morning Routine"` (ค่า `mockCreativePlan.productTitle`) แทนชื่อสินค้าจริงจาก Shopee เพราะ `beginPreview()` ยังไม่ได้รับและเก็บ `productTitle` แยกไว้

---

## 2. Allowed Files / Scope (Strict Boundary — `web/` only + report)

อนุญาตให้แก้ไข/สร้างได้ **เฉพาะ file ต่อไปนี้เท่านั้น**:

### Modify
- `web/src/styles/studio.css`
- `web/src/styles/base.css`
- `web/src/styles/layout.css`
- `web/src/features/creative_preview/components/AiThinkingView.tsx`
- `web/src/features/creative_preview/components/PromptPreflightQaCard.tsx`
- `web/src/features/creative_preview/components/CostAndConfirmPanel.tsx`
- `web/src/features/creative_preview/components/AiRefineBar.tsx`
- `web/src/features/creative_preview/CreativePreviewContext.tsx`
- `web/src/features/creative_preview/CreativePreviewScreen.tsx`
- `web/src/features/product_input/ProductInputScreen.tsx`
- `web/src/features/creative_preview/creativePlan.test.ts`

### Create
- `docs/handoffs/reports/TASK-013-report.md`

### Out of Scope / Do NOT Touch
- **ห้ามแก้** `backend/`, `worker/`, `extension/`, `app/`, `web/package.json`, `web/src/styles.css`, หรือ screen อื่นนอกเหนือจากรายการข้างต้น
- **ห้ามเปลี่ยน** API contract, reference image quota (`1–49` product + `1` character = `50`), single CTA `"ยืนยันและเริ่ม Generate"`, หรือ `<StrictMode>`
- **ห้ามเพิ่ม** npm หรือ Go dependency ใหม่

---

## 3. Implementation Requirements

### 3.1 `AiThinkingView` (`AiThinkingView.tsx` + `studio.css`)
- ใน `CreativePreviewScreen.tsx`: เมื่อ `preview.isLoading === true` ให้เพิ่ม class `studio--thinking` บน wrapper `div` (`className="app-content studio studio--thinking"`)
- `.studio--thinking`:
  - `min-height: calc(100dvh - 80px); justify-content: center; align-items: center; padding-top: 16px; padding-bottom: 32px;`
- ห่อ content ของ `AiThinkingView` ด้วย container card ชัดเจน (`.ai-thinking` บนพื้น `var(--color-surface)`, border `1px solid var(--color-border)`, `border-radius: var(--radius-xl)`, `box-shadow: var(--shadow-card)`, `width: 100%; max-width: 680px; margin: 0 auto;`):
  - Padding: `28px 20px` (mobile) / `44px 40px` (desktop `>= 768px`), `gap: 20px`
- ขนาด elements:
  - `.ai-thinking__emblem`: `76px × 76px` (mobile) / `88px × 88px` (desktop `>= 768px`), `<Icon name="sparkles" size={36} />`
  - `.ai-thinking__heading`: `22px` (mobile) / `26px` (desktop `>= 768px`), `line-height: 1.35`, `font-weight: 700`
  - `.ai-thinking__hint`: `15px` (mobile) / `16px` (desktop `>= 768px`)
  - `.ai-thinking__timer`: `16px` (mobile) / `18px` (desktop `>= 768px`), `padding: 10px 22px`, `<Icon name="clock" size={18} />`
  - `.ai-thinking__reassure`: `15px`, `line-height: 1.6`, `padding: 14px 18px`, `max-width: 580px`, `width: 100%`
  - `.ai-thinking__thumbs`: `gap: 12px`; `.ai-thinking__thumbs img`: `80px × 80px` (mobile) / `96px × 96px` (desktop `>= 768px`), `border-radius: var(--radius-md)`
  - เพิ่ม `.ai-thinking__product` สำหรับชื่อสินค้า: `15px` (mobile) / `16px` (desktop `>= 768px`), `font-weight: 600`, `color: var(--color-text)`, `max-width: 580px`, 2-line clamp (`display: -webkit-box; -webkit-line-clamp: 2; -webkit-box-orient: vertical; overflow: hidden;`)
  - `.ai-thinking__steps`: `width: 100%; max-width: 580px; gap: 10px`
  - `.ai-thinking__step`: ทำเป็น bordered row (`padding: 12px 16px` mobile / `14px 18px` desktop `>= 768px`, `border-radius: var(--radius-md)`, `border: 1px solid var(--color-border)`, `background: var(--color-surface)`, `font-size: 15px` mobile / `16px` desktop, `gap: 12px`, `line-height: 1.45`)
    - `.ai-thinking__step--active`: highlight ด้วย `background: var(--color-primary-soft); border-color: var(--color-primary);`
    - `.ai-thinking__step--done`: highlight ด้วย `background: #F4F9F5; border-color: rgba(31, 122, 69, 0.28);`
  - `.ai-thinking__step-icon`: `28px × 28px` (mobile) / `30px × 30px` (desktop `>= 768px`), `font-size: 13px`, `<Icon size={14} />`
  - ปุ่ม cancel: `<Button variant="outline" size="lg" className="ai-thinking__cancel" onClick={onCancel}>` — full width on `< 640px`, `min-width: 260px` on `>= 640px`

### 3.2 Creative Preview Studio (`studio.css`, `PromptPreflightQaCard.tsx`, `CostAndConfirmPanel.tsx`, `AiRefineBar.tsx`)
- `.studio`: `gap: 20px; width: 100%; max-width: 1400px; margin: 0 auto;`
- `.studio .ui-card--pad-md`: `padding: 20px` (mobile) / `24px` (desktop `>= 768px`)
- **Toolbar:**
  - `.studio-toolbar__title`: `18px` (mobile) / `22px` (desktop `>= 768px`), `line-height: 1.35`, 2-line clamp แทน single-line ellipsis (`white-space: nowrap` เดิมตัดชื่อสินค้าเร็วเกินไป)
  - `.studio-toolbar__sub`: `13px`
  - `.studio-char-counter`: `13px`
  - `.studio-mode-toggle`: บน mobile `< 640px` เป็น `display: grid; grid-template-columns: 1fr 1fr; width: 100%;`; `.studio-mode-toggle__btn`: `min-height: 40px; padding: 0 16px; font-size: 14px; justify-content: center;`
- **Section titles & overview:**
  - `.studio-section-title`: `17px` (mobile) / `18px` (desktop `>= 768px`), `font-weight: 700; margin: 0 0 12px;` — ใช้กับ heading ของ `PromptPreflightQaCard` (`Prompt Preflight QA`), `CostAndConfirmPanel` (`ตั้งค่าการ Generate`), และ `AiRefineBar` (`ให้ AI ปรับ Prompt`) ด้วย
  - `.studio-overview-text`: `15px` (mobile) / `16px` (desktop `>= 768px`), `line-height: 1.7`
- **Reference mapping bar:**
  - `.studio-ref-item` & `.studio-ref-item__thumb`: `112px` (mobile) / `124px` (desktop `>= 768px`)
  - `.studio-ref-item__code`: `12px; padding: 2px 8px`
  - `.studio-ref-item__tag`: `12.5px; line-height: 1.4`
- **Shot timeline:**
  - `.studio-shot`: `padding: 16px` (mobile) / `20px` (desktop `>= 768px`)
  - `.studio-shot__title`: `16px` (mobile) / `17px` (desktop `>= 768px`)
  - `.studio-shot__range`: `13.5px`
  - `.studio-shot__dialogue`: `15px` (mobile) / `16px` (desktop `>= 768px`), `padding: 14px 16px; line-height: 1.65`
  - `.studio-shot__dialogue-label`: `12.5px`
  - `.studio-shot__rows`: `14.5px` (mobile) / `15px` (desktop `>= 768px`), `gap: 6px; line-height: 1.55`
  - `.studio-shot-editor label`: `13.5px`; `.studio-shot-editor textarea, .studio-shot-editor input`: `15px; padding: 10px 12px`
- **Raw prompt editor:**
  - `.studio-raw-editor`: `font-size: 14px; line-height: 1.65; min-height: 360px` (mobile) / `460px` (desktop `>= 768px`), `padding: 16px`
- **QA card (`PromptPreflightQaCard.tsx` + `studio.css`):**
  - เพิ่ม `.studio-qa-subheading` (`font-size: 14px; font-weight: 600; color: var(--color-text-secondary);`) และ `.studio-qa-text` (`font-size: 14.5px; line-height: 1.55;`) แทน class `small` (`13px`) บน summary และรายการ issues
- **AI Refine bar (`AiRefineBar.tsx` + `studio.css`):**
  - `.studio-refine`: `padding: 20px`
  - `.studio-refine__input`: `font-size: 15px; min-height: 80px; padding: 12px 14px`
  - `.studio-refine__thinking`: `font-size: 14.5px; padding: 12px 16px`
  - ปุ่ม submit `"ให้ AI ปรับ Prompt"`: เปลี่ยนจาก `size="sm"` เป็น `size="md"`
- **Cost & Confirm panel (`CostAndConfirmPanel.tsx` + `studio.css`):**
  - `.studio-cost`: `padding: 20px` (mobile) / `24px` (desktop `>= 768px`), `gap: 14px`
  - `.studio-cost__row`: `15px`
  - `.studio-cost__row--total`: `17px` (mobile) / `18px` (desktop `>= 768px`)
  - `.studio-cost__toggle`: บน mobile `< 640px` เป็น `display: grid; grid-template-columns: 1fr 1fr; width: 100%;`; buttons: `min-height: 42px; font-size: 14px; padding: 0 16px`
  - `.studio-cost__duration`: `14.5px`; input: `font-size: 15px; padding: 8px 10px`
  - **คง** `data-testid="confirmGenerateButton"` และ `aria-label` / `role` เดิมทั้งหมดครบ

### 3.3 Topbar Creation Stepper & Wallet Pill (`base.css` + `layout.css`)
- ใน `web/src/styles/base.css`:
  - `.ui-stepper`: `gap: 6px` (mobile) / `10px` (desktop `>= 768px`)
  - `.ui-stepper__step`: `font-size: 13px` (mobile) / `14px` (desktop `>= 768px`), `gap: 6px` / `8px`
  - `.ui-stepper__dot`: `24px × 24px` (mobile) / `26px × 26px` (desktop `>= 768px`), `font-size: 12px`
- ใน `web/src/styles/layout.css`:
  - `.shell-wallet-pill`: `min-height: 40px; padding: 0 14px; font-size: 14px;`

### 3.4 Fix Hardcoded Mock Product Title in `AiThinkingView`
- **`web/src/features/creative_preview/CreativePreviewContext.tsx`:**
  - เพิ่ม `pendingProductTitle: string;` ใน `CreativePreviewState` (default `''`)
  - ปรับ signature `beginPreview(referenceImages: string[], characterImageUrl?: string | null, productTitle?: string)` (ให้ `productTitle` เป็น optional เพื่อ backward compatibility) แล้วเก็บ `pendingProductTitle: productTitle ?? ''`
  - ใน `loadPlan` และ `completePreview`: set `pendingProductTitle: plan.productTitle`
  - Export pure helper:
    ```ts
    export function resolveThinkingProductTitle(pendingProductTitle: string): string {
      return pendingProductTitle.trim();
    }
    ```
    (ห้าม fallback กลับไป `mockCreativePlan.productTitle`)
- **`web/src/features/product_input/ProductInputScreen.tsx`:**
  - ส่ง `current.product?.title ?? ''` เป็น argument ที่ 3 ตอนเรียก `preview.beginPreview(resolvedImages, resolvedCharacterImageUrl, current.product?.title ?? '')`
- **`web/src/features/creative_preview/CreativePreviewScreen.tsx`:**
  - เปลี่ยน prop `productTitle` ที่ส่งเข้า `<AiThinkingView />` จาก `plan.productTitle` เป็น `resolveThinkingProductTitle(preview.pendingProductTitle)`
- **`web/src/features/creative_preview/creativePlan.test.ts`:**
  - เพิ่ม unit test ตรวจว่า `resolveThinkingProductTitle`:
    - คืนค่าว่าง (`''`) เมื่อ input ว่างหรือมีแต่ whitespace (ไม่ fallback ไป `"เซรั่ม Vitamin C — Morning Routine"`)
    - trim และคืนชื่อสินค้าจริงเมื่อมีค่า

---

## 4. Pitfalls to Avoid

1. **Backward compatibility ของ `beginPreview`:** คง `productTitle?: string` เป็น optional parameter
2. **ห้ามใช้ `plan.productTitle` ตอน `preview.isLoading`:** เพราะก่อน `generatePreview` ตอบกลับ `plan` จะยังถือ `mockCreativePlan` หรือแผนของ project ก่อนหน้า
3. **Mobile overflow (`375px`):** ตรวจว่า `.ai-thinking`, `.studio-mode-toggle`, `.studio-cost__toggle`, `.studio-toolbar`, และ `.ui-stepper` ไม่ดัน horizontal overflow ออกนอกจอ
4. **คง test selectors / a11y attributes:** ห้ามลบหรือเปลี่ยน `data-testid="confirmGenerateButton"`, `role`, และ `aria-label` เดิม

---

## 5. Acceptance Criteria

- [ ] `AiThinkingView` อยู่ใน card กึ่งกลางจอที่อ่านง่ายและสมส่วนทั้ง desktop และ mobile (emblem `76/88px`, heading `22/26px`, timer `16/18px`, thumbnails `80/96px`, stepper rows มี border + highlight `15/16px`, cancel button `size="lg"`)
- [ ] Studio view ทุก section มี typography/spacing ใหญ่ขึ้นและอ่านสบายตาทั้ง desktop และ mobile (ไม่มี font หลักเล็กกว่า `13px`, เนื้อหาหลัก `15–16px`, title 2-line clamp)
- [ ] Topbar Stepper (`24/26px` dot, `13/14px` label) และ Wallet Pill (`40px` height, `14px`) สมส่วนขึ้นทั้ง desktop และ mobile
- [ ] `AiThinkingView` ไม่แสดงชื่อสินค้าปลอม `"เซรั่ม Vitamin C — Morning Routine"` แต่แสดงชื่อสินค้าจริงจาก Shopee (หรือซ่อนบรรทัดถ้าไม่มีชื่อ)
- [ ] Unit test ใหม่สำหรับ `resolveThinkingProductTitle` ผ่านครบ
- [ ] `cd web && npm test && npm run typecheck && npm run build` ผ่าน 100%
- [ ] `git diff --stat web/package.json backend/go.mod` ว่าง (ไม่มี dependency ใหม่)

---

## 6. Mandatory Verification Commands

รันคำสั่งต่อไปนี้และแนบผลลัพธ์จริงลงใน `docs/handoffs/reports/TASK-013-report.md`:

```bash
cd web && npm test && npm run typecheck && npm run build
git status -s
git diff --stat web/package.json backend/go.mod
```

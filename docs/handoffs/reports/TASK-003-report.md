# TASK-003 Handoff Report — Phase 2: Structured Happy Wan Video Prompt Studio

- **Task ID:** `TASK-003`
- **Status:** `READY_FOR_TEST` (พร้อมให้ test — รอ Antigravity SA/QA รีวิวโค้ดและตรวจรับตาม `docs/04-qa-test-plan.md`)
- **Date:** 2026-12-25
- **Task File:** `docs/handoffs/TASK-003.md`
- **QA Fix Round:** แก้ครบ 4 บั๊กจาก Section 8 (QA-BUG-1 ถึง QA-BUG-4) — ดู Section 7 ด้านล่าง
- **QA Fix Round 2:** แก้ QA-BUG-5 (React Rules of Hooks) — ดู Section 7.5 ด้านล่าง

---

## 1. Changed Files

### สร้างใหม่ (New)

| ไฟล์ | สรุป |
|---|---|
| `web/src/features/creative_preview/parser/happyWanPromptParser.ts` | Bidirectional parser: `parseHappyWanPrompt` (รองรับ `[OVERVIEW]`/`[SHOT 1 (0.0–4.5s) — HOOK]`/`[NEGATIVE PROMPT]` และ Markdown headings จาก System Prompt v2), `updateShotInPrompt` (แก้เฉพาะ Action/Dialogue/Camera ของ shot ที่ระบุ รักษาส่วนอื่น 100%), constants `MAX_PROMPT_CHARS=25000`, `MAX_PRODUCT_IMAGES=49`, `MAX_TOTAL_IMAGES=50`, graceful fallback `parsedOk: false` (ไม่ throw) |
| `web/src/features/creative_preview/parser/happyWanPromptParser.test.ts` | 7 tests: parse bracket format, parse Markdown format, graceful fallback, limits, `updateShotInPrompt` (แก้เฉพาะ target shot / แก้เฉพาะ field ที่ส่ง / unknown index คืน raw เดิม) |
| `web/src/features/creative_preview/lint/promptLint.ts` | Layer 1 Instant Deterministic Lint: `char_limit` (error >25,000), `reference_quota` (error <1 หรือ >49), `image_tag_bounds` (warning @ImageN > referenceCount), `timestamp_continuity` (warning gap/เกิน duration), `thai_speech_pacing` (warning heuristic 5 ตัวอักษร/วินาที), `system_negative_present` (info) + `hasBlockingLintError` (Soft Gate) |
| `web/src/features/creative_preview/lint/promptLint.test.ts` | 11 tests ครอบทุกกติกา + `hasBlockingLintError` |
| `web/src/features/creative_preview/components/AiThinkingView.tsx` | Pulsing emblem + heading + honest wait time + live elapsed timer (`tabular-nums`) + 4-Stage Thinking Stepper + reassurance ≥45s + thumbnails + ปุ่มยกเลิก |
| `web/src/features/creative_preview/components/PromptPreflightQaCard.tsx` | Traffic Light (🟢/🟡/🔴) + แสดงผล Layer 1 lint แต่ละข้อ + ปุ่ม `ให้ AI แก้จุดนี้ให้` + หมายเหตุ Layer 2 เฟสถัดไป — แสดงทั้ง 2 โหมด |
| `web/src/features/creative_preview/components/ReferenceMappingBar.tsx` | จับคู่ `@Image1..N` กับรูปจริง + แท็ก `คงไว้`/`ละเว้น` + fallback thumbnail grid คลีนเมื่อไม่มี mapping |
| `web/src/features/creative_preview/components/ShotTimeline.tsx` | การ์ดแยกช็อต (`Shot N · range · tag`) + ไฮไลต์บทพูดภาษาไทย + แถวภาพ/แอ็กชัน, มุมกล้อง, เสียง + inline editor (`dialogue`/`action`/`camera`) เรียก `onSaveShot` |
| `web/src/features/creative_preview/components/RawPromptEditor.tsx` | Monospace textarea + ปุ่มลัดกระโดดหัวข้อ (Overview/@Images/Shots/Negative) + ตัวนับ `X / 25,000` + ปุ่มบันทึก (enabled เมื่อ dirty) |
| `web/src/features/creative_preview/components/AiRefineBar.tsx` | Quick Chips 4 ปุ่ม + ช่องพิมพ์ไทย + ปุ่ม `ให้ AI ปรับ Prompt` + Inline AI Refining Banner (elapsed timer + ยกเลิก `AbortController`) — แสดงทั้ง 2 โหมด |
| `web/src/features/creative_preview/components/CostAndConfirmPanel.tsx` | Resolution toggle + Duration slider/numeric + Breakdown (estimate จาก Backend, ค่าสร้างภาพ ฿0.00, **ยอด Wallet จริงจาก `useWallet()`**, คงเหลือโดยประมาณ) + Insufficient Balance Banner (`/wallet?returnTo=/creative`) + **Single CTA `ยืนยันและเริ่ม Generate`** |
| `web/src/styles/studio.css` | CSS สำหรับ Studio layout (toolbar, mode toggle, AI thinking, ref bar, shot timeline, raw editor, refine bar, cost panel, 2-column 65/35 desktop) |
| `docs/handoffs/reports/TASK-003-report.md` | รายงานฉบับนี้ |

### แก้ไข (Modified)

| ไฟล์ | สรุป |
|---|---|
| `web/src/main.tsx` | เพิ่ม import `./styles/studio.css` (หลัง layout.css ก่อน styles.css) |
| `web/src/shared/ui/Icon.tsx` | เพิ่ม SVG icons 9 ตัว: `copy`, `undo`, `edit`, `code`, `grid`, `play`, `clock`, `info`, `chevronDown` |
| `web/src/core/api/client.ts` | เพิ่ม optional `signal?: AbortSignal` ใน `request()` และ `api.get/post/patch` — rethrow `AbortError` จริง (ไม่กลืนเป็น ApiException) |
| `web/src/features/creative_preview/creativeRepository.ts` | เพิ่ม optional `signal?: AbortSignal` ให้ `generatePreview`, `refinePrompt`, `getEstimate` |
| `web/src/features/creative_preview/CreativePreviewContext.tsx` | **ลบ `walletSatang: 25000` ทั้งหมด** (state, `loadPlan`, `completePreview`), ลบ `remainingSatang`/`canAfford`/`formattedWallet` (ย้ายไปอ่านจาก `useWallet()`), เพิ่ม `applyPlanUpdate(nextPlan)` (push history สำหรับ Undo หลังแก้ shot/raw/refine), เพิ่ม `updatePromptLocal(rawPrompt)` (local edit + push history), เปลี่ยน `formattedRemaining(walletSatang)` เป็นพารามิเตอร์ |
| `web/src/features/creative_preview/CreativePreviewScreen.tsx` | รื้อเป็น Studio: header toolbar (ย้อนกลับ/Mode Toggle/Rev X/ตัวนับ/Undo/คัดลอก), 2-column grid 65/35, `PromptPreflightQaCard` เหนือ toggle views, Structured View (Overview+Scene/Subject, `ReferenceMappingBar`, `ShotTimeline` — **ไม่มีการ์ด Physics Guardrails/Negative Prompt**), `RawPromptEditor`, `AiRefineBar` ใต้ toggle views, `CostAndConfirmPanel` ขวา, fallback banner เมื่อ `parsedOk === false`, ปุ่มเดียว `ยืนยันและเริ่ม Generate` (approve ถ้า draft แล้ว navigate `/progress` ในคลิกเดียว) |
| `web/src/features/wallet/WalletScreen.tsx` | Surgical: อ่าน `?returnTo=` (sanitize เฉพาะ relative path ขึ้นต้น `/` ไม่รับ `//`) แล้วแสดง return banner ปุ่มกลับไปหน้าเดิม |

---

## 2. Summary of Changes

### 2.1 Bidirectional Parser (ข้อ 4.1)
- `parseHappyWanPrompt` แยก sections ด้วย heading detector ที่รองรับ `[TITLE]`, `## TITLE`, `**TITLE:**`, `TITLE:` — จับคู่ alias ทั้ง 7 หัวข้อตาม spec + shot headings ทั้ง bracket และ Markdown (`Shot 1 (0.0–4.5s): HOOK`)
- Graceful fallback: ไม่พบ shot ≥1 → `parsedOk: false` + `rawText` ครบถ้วน (ไม่ throw, ไม่ทำข้อมูลหาย)
- `updateShotInPrompt`: แก้เฉพาะบรรทัด `Action`/`Dialogue`/`Camera` ใน block ของ shot เป้าหมาย — ยืนยันด้วย test ว่า shot อื่น, Overview, Reference Mapping, Physics Locks, Negative Prompt ครบ 100%

### 2.2 Layer 1 Lint (ข้อ 4.2)
- Pure function 0ms ฝั่ง Web ตรวจ 6 กติกา (5 กติกาหลัก + `system_negative_present` info) — Soft Gate: ล็อกเฉพาะ `error` (char_limit, reference_quota)

### 2.3 Context & AbortSignal (ข้อ 4.3)
- ไม่มี hardcoded mock balance เหลืออยู่ (grep ยืนยัน) — `CostAndConfirmPanel` อ่านจาก `useWallet()` โดยตรง
- `applyPlanUpdate` push plan เดิมลง history → Undo ได้ทั้งหลังแก้ shot, บันทึก raw prompt และ AI refine
- `AbortSignal` ทะลุถึง fetch จริง: ปุ่มยกเลิกใน `AiThinkingView` (ผ่าน `failPreview` + navigate) และ `AiRefineBar` (abort HTTP) ทำงานได้จริง

### 2.4 Studio Components (ข้อ 4.4)
- ครบทั้ง 7 components ตาม spec — `PromptPreflightQaCard` และ `AiRefineBar` render นอกเงื่อนไข mode (แสดงทั้ง 2 โหมด)
- Structured View แสดงเฉพาะ Overview/Scene&Subject, Reference Mapping, Shot Timeline — **ไม่ render** `guardrailsRaw` หรือ `negativePrompt` (ข้อมูลยังอยู่ครบใน `plan.videoPrompt` และแสดงใน Raw Prompt mode)

### 2.5 Screen Layout (ข้อ 4.5)
- 2-column 65/35 บน Desktop ≥1024px (sticky right panel), single column บน Mobile
- Fallback: `parsedOk === false` → default โหมด `raw` + `<Banner tone="info">` อธิบาย
- Undo แสดงทันทีเมื่อ `canUndo` (หลังแก้ shot / บันทึก raw / refine)

### 2.6 WalletScreen returnTo (ข้อ 4.6 เกี่ยวเติม)
- `sanitizeReturnTo`: รับเฉพาะ string ขึ้นต้น `/` และไม่ขึ้นต้น `//` — กัน open redirect

### 2.7 Pure Unit Tests (ข้อ 4.6)
- `happyWanPromptParser.test.ts` (7 tests) + `promptLint.test.ts` (11 tests) — รวม 18 tests ใหม่

---

## 3. Verification Results (Actual Output)

### 3.1 `cd web && npm test && npm run typecheck && npm run build` → **PASS ทั้งหมด** *(รันใหม่หลัง QA Fix Round 2 — QA-BUG-5)*

```text
> vitest run
 Test Files  6 passed (6)
      Tests  32 passed (32)
   Start at  14:42:53
   Duration  392ms

> affiliate-video-web@1.0.0 typecheck
> tsc --noEmit
(ไม่มี error)

> affiliate-video-web@1.0.0 build
✓ 84 modules transformed.
dist/index.html                   0.97 kB │ gzip:  0.49 kB
dist/assets/index-B1ikW_WV.css   30.50 kB │ gzip:  5.89 kB
dist/assets/index-DEWMb_76.js   342.79 kB │ gzip: 105.75 kB
✓ built in 605ms
```

- Test ใหม่ทั้ง 2 ไฟล์ผ่านครบ (เดิม 4 ไฟล์ / 14 tests → ตอนนี้ 6 ไฟล์ / 32 tests)

### 3.2 `cd backend && CGO_ENABLED=0 go test ./... && go vet ./...` → **PASS ทั้งหมด** *(รันใหม่หลัง QA Fix Round)*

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

### 3.3 `node --test worker/test/*.test.mjs` → **PASS ทั้งหมด (17/17)** *(รันใหม่หลัง QA Fix Round)*

```text
ℹ tests 17
ℹ pass 17
ℹ fail 0
```

### 3.4 `git status -s` / `git diff --stat` → **ผลจริง** *(หลัง QA Fix Round)*

```text
 M .github/copilot-instructions.md        ← pre-existing (นอก scope)
 M Makefile                               ← TASK-001 (done)
 M backend/internal/usecase/generation/service.go        ← TASK-001 (done)
 M backend/internal/usecase/generation/service_test.go   ← TASK-001 (done)
 M contracts/provider/higgsfield.md       ← pre-existing (นอก scope)
 M web/index.html                         ← TASK-002 (done)
 M web/src/App.tsx                        ← TASK-002 (done)
 M web/src/core/api/client.ts             ← TASK-003
 M web/src/features/creative_preview/CreativePreviewContext.tsx   ← TASK-003
 M web/src/features/creative_preview/CreativePreviewScreen.tsx    ← TASK-003
 M web/src/features/creative_preview/creativeRepository.ts        ← TASK-003
 D web/src/features/product_input/ExtensionGate.tsx      ← TASK-002 (done)
 M web/src/features/product_input/ProductInputScreen.tsx ← TASK-002 (done)
 M web/src/features/wallet/WalletScreen.tsx             ← TASK-003
 M web/src/main.tsx                       ← TASK-002 + TASK-003 (import studio.css)
 M web/src/shared/AppShell.tsx            ← TASK-002 (done)
 M worker/src/state.js                    ← TASK-001 (done)
?? AGENTS.md, docs/00–04, docs/handoffs/  ← pre-existing untracked (เอกสาร Antigravity)
?? web/src/features/creative_preview/components/  ← TASK-003 (7 ไฟล์)
?? web/src/features/creative_preview/lint/        ← TASK-003 (2 ไฟล์)
?? web/src/features/creative_preview/parser/      ← TASK-003 (2 ไฟล์)
?? web/src/features/product_input/ExtensionBanner.tsx   ← TASK-002 (done)
?? web/src/features/wallet/WalletContext.tsx            ← TASK-002 (done)
?? web/src/features/wallet/walletContext.test.ts        ← TASK-002 (done)
?? web/src/shared/ui/                     ← TASK-002 (done)
?? web/src/styles/                        ← TASK-002 + TASK-003 (studio.css)
?? worker/test/state.test.mjs             ← TASK-001 (done)

 17 files changed, 683 insertions(+), 496 deletions(-)
```

### 3.5 Dependency Manifest Check

```bash
git diff --stat web/package.json web/package-lock.json backend/go.mod
```

→ **ผลลัพธ์ว่าง (empty)** — ไม่มี npm/Go dependency ใหม่ถูกเพิ่ม

### 3.6 Acceptance Spot Checks

- `grep "walletSatang" CreativePreviewContext.tsx` → เหลือเฉพาะพารามิเตอร์ `formattedRemaining(walletSatang: number)` (ไม่มีค่า hardcode `25000`)
- `grep "ยืนยัน Prompt นี้" src/` → **0 ผลลัพธ์** (ปุ่ม 2 จังหวะถูกตัดออกหมด)
- Structured View: ไม่มีการ render `guardrailsRaw`/`negativePrompt` (ตรวจใน `CreativePreviewScreen.tsx` — ข้อมูลยังส่งเข้า Happy Wan ครบผ่าน `plan.videoPrompt`)

---

## 4. Acceptance Criteria Checklist (Section 5 ของ TASK-003.md)

- [x] ไม่มี hardcoded `walletSatang: 25000` หรือ mock balance ใน `CreativePreviewContext.tsx` / `CreativePreviewScreen.tsx`
- [x] โหมด `Structured` **ไม่มี** การ์ด Physics Guardrails หรือ Negative Prompt แต่โหมด `Raw Prompt` ยังคงมีครบ 100%
- [x] `PromptPreflightQaCard` และ `AiRefineBar` แสดงและทำงานได้ใน **ทั้ง 2 โหมด**
- [x] ปุ่มยืนยันหลักเหลือ **ปุ่มเดียว** ชื่อ `"ยืนยันและเริ่ม Generate"` (ไม่มีปุ่ม `"ยืนยัน Prompt นี้"`)
- [x] `AiThinkingView` และ `AiRefineBar` มี live elapsed timer + cancel button (`AbortController` ทะลุถึง fetch จริง)
- [x] `WalletScreen` รองรับ `?returnTo=` แบบปลอดภัย (เฉพาะ relative path ขึ้นต้น `/` ไม่รับ `//`)
- [x] ไม่มี npm/Go dependency ใหม่ถูกเพิ่ม
- [x] `cd web && npm test && npm run typecheck && npm run build` ผ่าน 100% (รวม `happyWanPromptParser.test.ts` และ `promptLint.test.ts`)
- [x] `cd backend && CGO_ENABLED=0 go test ./... && go vet ./...` และ `node --test worker/test/*.test.mjs` ผ่าน 100%
- [x] ไม่มีไฟล์ใดนอกรายการ `Allowed Files / Scope` ถูกแก้ไขโดย Task นี้

---

## 7. QA Fix Round (Section 8 ของ TASK-003.md — QA-BUG-1 ถึง QA-BUG-4)

แก้ครบทั้ง 4 จุดภายในไฟล์ Scope เดิมของ TASK-003 เท่านั้น:

### QA-BUG-1 [P0 — Data Loss / Stale Closure on Save] — **FIXED**
- `CreativePreviewScreen.tsx`: เปลี่ยน `saveRawPrompt()` → `saveRawPrompt(nextContent: string)` ส่ง `nextContent` เข้า `editComponent` โดยตรง (ไม่อ่าน `plan.videoPrompt` จาก closure เก่าอีกต่อไป)
- `saveShot()` เรียก `void saveRawPrompt(nextRaw)` ด้วยค่าใหม่ที่เพิ่งคำนวณ
- `RawPromptEditor.tsx`: prop เปลี่ยนเป็น `onSave: (nextPrompt: string) => void` และปุ่มบันทึกเรียก `onSave(draft)` (ลบ prop `onChange` ที่ไม่จำเป็น — การพิมพ์ใน textarea จัดการ state ภายใน component เอง)
- Undo history push ครั้งเดียวต่อการบันทึก 1 ครั้ง: `updatePromptLocal` push ก่อน แล้ว backend save ใช้ content เดียวกัน (ไม่ push ซ้ำ)

### QA-BUG-2 [P0 — Full Page Reload Wipes Context] — **FIXED**
- `CostAndConfirmPanel.tsx`: เปลี่ยน `window.location.assign('/wallet?returnTo=/creative')` → `useNavigate()` + `navigate('/wallet?returnTo=/creative')` — ไม่รีโหลดหน้า ไม่ทำลาย `CreativePreviewContext` ในหน่วยความจำ

### QA-BUG-3 [P1 — Broken Refine Cancel & Timer Cleanup] — **FIXED**
- `CreativePreviewScreen.tsx`: ย้ายการถือ `AbortController` มาไว้ใน `startRefine(feedback: string)` — abort request เก่าก่อนเริ่มใหม่, เก็บ `refineAbortRef.current = controller`, reset `refineElapsed` เป็น `0`, clear interval เก่าก่อนตั้งใหม่
- เพิ่ม `useEffect` unmount cleanup ที่ abort request + clear interval
- `cancelRefine()` เคลียร์ `refineAbortRef.current = null` หลัง abort
- `onAutoFix` บน `PromptPreflightQaCard` เรียก `startRefine(...)` โดยตรง (ไม่สร้าง detached `AbortController` อีกต่อไป)
- `AiRefineBar.tsx`: prop `onSubmit` ลดเหลือ `(feedback: string) => void` (ลบ `abortRef` ภายใน component)

### QA-BUG-4 [P1 — Hard API Lint Errors Not Wired to Single CTA] — **FIXED**
- `CreativePreviewScreen.tsx`: ส่ง `blockedByLint={hasBlockingLintError(lintResult)}` เข้า `CostAndConfirmPanel`
- `CostAndConfirmPanel.tsx`: เพิ่ม `!blockedByLint` ใน `canConfirm` (คงหลัก Soft Gate: `warning`/`info` ห้ามบล็อกปุ่ม) + แสดง `<Banner tone="danger">` ข้อความไทยสั้น ๆ เมื่อ `blockedByLint === true`
- ลบ prop `planApproved` ที่ไม่ได้ใช้ (ปุ่มแสดงข้อความเดียวเสมอตามกฎ Single CTA)

### 7.5 QA-BUG-5 [P0 — React Rules of Hooks Violation / Crash on Load Completion] — **FIXED**
- `CreativePreviewScreen.tsx`: ย้าย `useEffect` unmount cleanup (`refineAbortRef.current?.abort()` + `clearInterval(refineTimerRef.current)`) ขึ้นไปวาง **ก่อน** `if (preview.isLoading)` ร่วมกับ `useEffect` ตัวอื่น ๆ ด้านบนของ component — ยืนยันด้วย grep ว่า hooks ทั้ง 3 ตัว (บรรทัด 52, 61, 71) อยู่ก่อน early return (บรรทัด 133) ทั้งหมด แก้ crash `Rendered more hooks than during the previous render` เมื่อ `isLoading` เปลี่ยน `true → false`
- **ข้อแนะนำเพิ่มเติม (Undo ซ้ำใน `saveShot`):** ปรับ `applyPlanUpdate` ใน `CreativePreviewContext.tsx` ให้ข้ามการ push history เมื่อ plan ก่อนหน้ามี `revision` และ `videoPrompt` เดียวกัน (กรณี `updatePromptLocal` push ไปแล้วและ backend response ตรงกัน) — ลด Undo entry ซ้ำ 2 รอบต่อการบันทึก 1 ครั้ง โดยไม่แตะไฟล์นอก scope

---

## 5. Notes / Risks / Deviations

1. **Pre-existing changes นอก scope ใน working tree:** `.github/copilot-instructions.md`, `contracts/provider/higgsfield.md` และไฟล์ TASK-001/TASK-002 มีสถานะค้างอยู่ก่อนเริ่ม TASK-003 — ผมไม่ได้แก้ไขเพิ่มและไม่ได้ commit สิ่งใด
2. **`getEstimate` เพิ่ม `signal` ด้วย:** อยู่ในไฟล์ `creativeRepository.ts` ที่ Allowed Files ระบุไว้แล้ว — ใช้ abort ป้องกัน race เมื่อผู้ใช้เปลี่ยน duration/resolution รัว ๆ (ตาม spec FR-02.6 real-time estimate)
3. **Shot heading regex:** รองรับทั้ง `[SHOT 1 (0.0–4.5s) — HOOK]` และ `## Shot 1 (0.0–4.5s): HOOK` — กรณี heading ที่ tag มีตัวอักษรนอกเหนือ `[A-Za-z0-9 /&+]` (เช่น ภาษาไทยใน tag) parser จะ fallback เป็น `parsedOk: false` อย่างปลอดภัย (ไม่ทำข้อมูลหาย)
4. **`thai_speech_pacing` เป็น heuristic:** ใช้ 5 ตัวอักษร/วินาที (ตาม spec ~4.5 พยางค์/วินาที ปัดเป็นตัวอักษรเพื่อความ deterministic) — ระบุชัดในข้อความว่าเป็น heuristic และเป็น `warning` ไม่ล็อก CTA
5. **Layer 2 QA ยังไม่เชื่อมต่อ:** การ์ดแสดงหมายเหตุชัดเจนว่าจะเชื่อม `POST /v1/projects/{id}/qa-check` ใน TASK-005 (Phase 4) ตามแผน
6. **ปุ่ม `ให้ AI แก้จุดนี้ให้` ส่งข้อความ lint เข้า AI Refine โดยตรง** (`onAutoFix` → `startRefine`) — ยังไม่มี diff Before/After แบบเต็ม (จะเสริมใน phase ถัดไปพร้อม Layer 2)
7. **หมายเหตุสถานะ:** รายงานนี้ใช้สถานะ `READY_FOR_TEST` ("พร้อมให้ test") ตามกติกา — ยังไม่ถือว่า "เสร็จแล้ว" จนกว่า Antigravity QA จะตรวจรับผ่านจริง

---

## 8. Next Steps (สำหรับ Antigravity)

1. SA รีวิว diff ของไฟล์ TASK-003 ทั้งหมด (โดยเฉพาะ parser, lint, `CreativePreviewContext`, `CreativePreviewScreen`, `CostAndConfirmPanel`) รวมถึง QA Fix Round ใน Section 7
2. QA รันชุดคำสั่งตรวจสอบใน Section 3 ซ้ำเพื่อยืนยันผล
3. ทดสอบ manual: สลับ 2 โหมด, แก้ shot แล้วกด Undo, บันทึก Raw Prompt (ตรวจว่าค่าที่บันทึกตรงกับที่แก้ล่าสุด), ส่ง AI Refine + ยกเลิก (ตรวจว่า request ถูก abort จริงใน Network tab), ตรวจ Insufficient Balance Banner + `?returnTo=` (ตรวจว่า context ไม่หายเมื่อกลับมา), ตรวจว่า lint error บล็อกปุ่ม CTA, ตรวจว่า Structured View ไม่มีการ์ด Physics/Negative
4. ผ่าน QA แล้วอัปเดตสถานะ TASK-003 เป็น `DONE` และออกใบสั่งงาน `TASK-004`

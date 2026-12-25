# TASK-003 — Phase 2: Structured Happy Wan Video Prompt Studio

> **Status:** `DONE` *(ผ่าน SA + QA Review ครบทั้ง 5 QA Bugs โดย Antigravity วันที่ 2026-12-25 — ดูรายงานที่ `docs/handoffs/reports/TASK-003-report.md`)*  
> **Assigned To:** GitHub Copilot (DeepSeek / GLM via Deploy.com in VS Code)  
> **Issued By:** Antigravity (PM / SA / UX-UI / QA)  
> **Depends On:** `TASK-002` (`DONE`)

---

## 1. Objective

รื้อหน้า `CreativePreviewScreen` ให้เป็น **Structured Happy Wan Video Prompt Studio** ตามสเปก `docs/02-ux-ui-spec.md` §4.1.5 และ §4.2:

1. **AI Thinking View (`AiThinkingView.tsx`):** หน้าสถานะระหว่างรอ AI คิด 30–90 วินาที (pulsing emblem, elapsed timer สด, 4-stage stepper, >45s reassurance, selected thumbs, cancel `AbortController`)
2. **Structured View (ค่าเริ่มต้น — คลีน 3 ส่วนหลัก):** Overview (รวมฉาก & แสง / ตัวละครภาษาคน), Visual `@Image` Reference Mapping คู่รูปจริง, Shot-by-Shot Timeline พร้อมไฮไลต์บทพูดภาษาไทยและแก้เฉพาะช็อตได้ — **ห้ามแสดงการ์ด Physics Guardrails หรือ Negative Prompt ในโหมด Structured** (เก็บไว้เบื้องหลังและแสดงครบ 100% ในโหมด Raw Prompt)
3. **Raw Prompt View (1-Click Toggle):** Monospace editor sync สองทางกับ Structured View + section jump buttons + ตัวนับ `X / 25,000`
4. **Shared Prompt Preflight QA Card (แสดงทั้ง 2 โหมด):** รัน Layer 1 Instant Deterministic Lint (`promptLint.ts`) + ปุ่ม `"ตรวจ QA อีกรอบ"` / `"ให้ AI แก้จุดนี้ให้"` (ต่อกับ Layer 2 Backend ใน `TASK-005`)
5. **Shared AI Feedback Refine Bar (แสดงทั้ง 2 โหมด):** Quick Chips 4 ปุ่ม + ช่องพิมพ์ไทย + Inline AI Refining Thinking Banner (live elapsed timer + Cancel `AbortController`)
6. **Real Wallet Balance & Single Sticky CTA:** ถอด `walletSatang: 25000` ที่ hardcode ออกทั้งหมด, อ่านยอดจริงจาก `useWallet()`, แสดง Insufficient Balance Banner พร้อมทางลัด `/wallet?returnTo=/creative` และปุ่มหลัก **ปุ่มเดียว** `"ยืนยันและเริ่ม Generate"` (ตัดปุ่ม 2 จังหวะ `"ยืนยัน Prompt นี้"` ออก)

---

## 2. Mandatory Context to Read First

- `AGENTS.md`
- `docs/01-requirements.md` (`FR-02.0`–`FR-02.6`)
- `docs/02-ux-ui-spec.md` (§4.1.5 & §4.2)
- `docs/03-architecture.md` (§2.2)
- `docs/handoffs/TASK-003.md` (ใบสั่งงานนี้)

---

## 3. Allowed Files / Scope (Strict Boundary)

อนุญาตให้แก้ไข/สร้างได้ **เฉพาะไฟล์ต่อไปนี้เท่านั้น**:

- `web/src/styles/studio.css` *(สร้างใหม่)*
- `web/src/main.tsx` *(เพิ่ม import `./styles/studio.css`)*
- `web/src/shared/ui/Icon.tsx` *(เพิ่ม SVG icons ที่ Studio ต้องใช้: `copy`, `undo`, `edit`, `code`, `grid`, `play`, `clock`, `info`, `chevronDown`)*
- `web/src/core/api/client.ts` *(เพิ่ม optional `signal?: AbortSignal`)*
- `web/src/features/creative_preview/creativeRepository.ts` *(เพิ่ม optional `signal?: AbortSignal` ให้ `generatePreview` และ `refinePrompt`)*
- `web/src/features/creative_preview/CreativePreviewContext.tsx` *(ลบ hardcoded `walletSatang: 25000`, เพิ่ม Undo stack สำหรับ prompt/shot edits & refine, เพิ่ม `updatePromptLocal` / `applyPlanUpdate`)*
- `web/src/features/creative_preview/parser/happyWanPromptParser.ts` *(สร้างใหม่)*
- `web/src/features/creative_preview/parser/happyWanPromptParser.test.ts` *(สร้างใหม่)*
- `web/src/features/creative_preview/lint/promptLint.ts` *(สร้างใหม่)*
- `web/src/features/creative_preview/lint/promptLint.test.ts` *(สร้างใหม่)*
- `web/src/features/creative_preview/components/AiThinkingView.tsx` *(สร้างใหม่)*
- `web/src/features/creative_preview/components/PromptPreflightQaCard.tsx` *(สร้างใหม่)*
- `web/src/features/creative_preview/components/ReferenceMappingBar.tsx` *(สร้างใหม่)*
- `web/src/features/creative_preview/components/ShotTimeline.tsx` *(สร้างใหม่)*
- `web/src/features/creative_preview/components/RawPromptEditor.tsx` *(สร้างใหม่)*
- `web/src/features/creative_preview/components/AiRefineBar.tsx` *(สร้างใหม่)*
- `web/src/features/creative_preview/components/CostAndConfirmPanel.tsx` *(สร้างใหม่)*
- `web/src/features/creative_preview/CreativePreviewScreen.tsx` *(รื้อใช้ชุด Studio components ใหม่)*
- `web/src/features/wallet/WalletScreen.tsx` *(เพิ่มแบบ surgical: อ่าน `?returnTo=` query param แล้วแสดง return banner ปุ่มกลับไปหน้าเดิม — sanitize ให้รับเฉพาะ relative path ที่ขึ้นต้นด้วย `/` เท่านั้น กัน open redirect)*
- `docs/handoffs/reports/TASK-003-report.md` *(สร้างใหม่สำหรับเขียน Handoff Report ลงใน Repo)*

**Explicit Out of Scope (ห้ามแตะใน Task นี้):**
- **ห้ามเพิ่ม npm dependency ใหม่**
- **ห้ามรื้อ** `ProductInputScreen.tsx`, `GenerationProgressScreen.tsx`, หรือ `VideoResultScreen.tsx` (จะทำใน `TASK-004`)
- **ห้ามแก้** `backend/`, `worker/`, `extension/`, หรือ `app/` (Layer 2 Critic LLM `POST /v1/projects/{id}/qa-check` จะทำใน Phase 4 `TASK-005`)

---

## 4. Implementation Requirements

### 4.1 Bidirectional Happy Wan Prompt Parser (`parser/happyWanPromptParser.ts`)
- Export typed interfaces: `ParsedRefMapping` (`code`, `role`, `retain`, `ignore`), `ParsedShot` (`index`, `label`, `range`, `tag`, `startSec`, `endSec`, `framing`, `action`, `camera`, `dialogue`, `audio`, `rawBlock`), `ParsedHappyWanPrompt` (`parsedOk`, `overview`, `sceneAndSubject`, `refMappings`, `shots`, `guardrailsRaw`, `negativePrompt`, `rawText`).
- **`parseHappyWanPrompt(raw: string): ParsedHappyWanPrompt`:**
  - รองรับหัวข้อทั้งแบบ `[OVERVIEW]`, `[REFERENCE MAPPING]`, `[OVERALL SETUP]`, `[OBJECT & PHYSICS LOCKS]`, `[ACTION-SPEECH LOCK]`, `[SHOT 1 (0.0–4.5s) — HOOK]`, `[NEGATIVE PROMPT]` และรูปแบบ Markdown headings จาก System Prompt v2 (`Overview`, `Reference Mapping`, `Overall Setup`, `Shot 1 (0.0–4.5s): ...`, `Negative Prompt`)
  - **Graceful Fallback:** หากแยก `shots` ไม่ได้อย่างน้อย 1 ช็อต ให้คืน `parsedOk: false` พร้อม `rawText` เดิมครบถ้วน (ห้าม throw error หรือทำข้อมูลหาย) — หน้า Studio จะ fallback ไปเปิดโหมด `Raw Prompt` อัตโนมัติพร้อม banner แจ้งผู้ใช้
- **`updateShotInPrompt(raw: string, shotIndex: number, patch: { action?: string; dialogue?: string; camera?: string }): string`:**
  - แก้เฉพาะบรรทัด `Action`, `Dialogue`, `Camera` ภายใน block ของ shot ที่ระบุ โดย **รักษา shot อื่น, Overview, Reference Mapping, Physics Locks และ Negative Prompt เดิมไว้ 100%**
- **`MAX_PROMPT_CHARS = 25000`**, **`MAX_PRODUCT_IMAGES = 49`**, **`MAX_TOTAL_IMAGES = 50`**

### 4.2 Layer 1 Instant Deterministic Prompt Lint (`lint/promptLint.ts`)
- Pure function `runPromptLint(input: { rawPrompt: string; parsed: ParsedHappyWanPrompt; referenceCount: number; durationSeconds: number }): LintResult`
- ตรวจสอบ 5 กติกาฟรี (0ms ฝั่ง Web):
  1. `char_limit` (severity `'error'` เมื่อ `rawPrompt.length > 25000`)
  2. `reference_quota` (severity `'error'` เมื่อ `referenceCount < 1` หรือ `referenceCount > 49`)
  3. `image_tag_bounds` (severity `'warning'` เมื่อ Prompt อ้าง `@ImageN` ที่ `N > referenceCount`)
  4. `timestamp_continuity` (severity `'warning'` เมื่อพบ shot ที่มี `startSec`/`endSec` ขาดช่วงหรือรวมเกิน `45s`)
  5. `thai_speech_pacing` (severity `'warning'` เมื่อบทพูดภาษาไทยใน shot ยาวเกินประมาณ `duration * 5.0` พยางค์/ตัวอักษรโดยประมาณ — ระบุเป็น heuristic)
  6. `system_negative_present` (severity `'info'` หากไม่พบส่วน Negative Prompt เบื้องหลัง)
- Export helper `hasBlockingLintError(result: LintResult): boolean` (true เฉพาะเมื่อมี `'error'` — Soft Gate สำหรับ `'warning'` / `'info'`)

### 4.3 `CreativePreviewContext.tsx` & `AbortSignal`
- **ลบ `walletSatang: 25000` ที่ hardcode ออกจาก state และ `loadPlan`/`completePreview` ทั้งหมด** — ใช้ `useWallet()` จาก `features/wallet/WalletContext` ใน `CreativePreviewScreen` / `CostAndConfirmPanel` แทน
- เพิ่ม `applyPlanUpdate(nextPlan: CreativePlan)` ที่ push plan เดิมลง `history` เพื่อให้ Undo ย้อนกลับได้ทั้งหลังแก้ shot, หลังบันทึก raw prompt และหลัง AI refine
- `client.ts` และ `creativeRepository.ts` รองรับ optional `signal?: AbortSignal` เพื่อให้ปุ่มยกเลิกใน `AiThinkingView` และ `AiRefineBar` abort HTTP request จริงได้

### 4.4 Studio Components (`web/src/features/creative_preview/components/`)
- **`AiThinkingView.tsx`:** แสดงเมื่อ `preview.isLoading === true` — pulsing emblem, heading `"AI Creative Director กำลังคิดและเขียน Video Prompt..."`, ข้อความ `"ปกติใช้เวลาประมาณ 30–90 วินาที"`, elapsed timer สด (`tabular-nums`), 4-Stage Thinking Stepper, กล่องปลอบใจเมื่อ `>= 45s`, thumbnail รูปสินค้าที่เลือก, และปุ่ม `"ยกเลิกและกลับไปแก้ข้อมูล"` (เรียก `onCancel` ที่ abort request และนำกลับ `/create`)
- **`PromptPreflightQaCard.tsx`:** แสดง **ทั้ง 2 โหมด** — Traffic Light (🟢 ผ่าน / 🟡 แนะนำแก้ไข / 🔴 ต้องแก้ก่อนส่ง), แสดงผล Layer 1 lint แต่ละข้อแบบอ่านง่าย, ปุ่ม `"ให้ AI แก้จุดนี้ให้"` (เรียก `onAutoFix(issueMessage)` ส่งเข้า AI Refine), และหมายเหตุว่า Layer 2 AI Physics & Continuity QA จะเชื่อมต่อในเฟสถัดไป
- **`ReferenceMappingBar.tsx`:** จับคู่ `@Image1..N` กับรูปจริงจาก `preview.referenceImages` + แท็ก `คงไว้` / `ละเว้น` (หากไม่มี mapping ใน prompt ให้แสดง thumbnail grid แบบคลีนพร้อมป้าย `@Image1..N`)
- **`ShotTimeline.tsx`:** แสดงการ์ดแยกแต่ละช็อต (`Shot N · range · tag`) ไฮไลต์ **บทพูดภาษาไทย** ชัดเจน + แถว ภาพ/แอ็กชัน, มุมกล้อง, เสียง + ปุ่ม `"แก้ไขช็อตนี้"` เปิด inline editor (แก้ `dialogue`, `action`, `camera`) แล้วเรียก `onSaveShot`
- **`RawPromptEditor.tsx`:** Full monospace textarea + ปุ่มลัดกระโดดหัวข้อ (`Overview`, `@Images`, `Shots`, `Negative`) + ตัวนับ `X / 25,000` + ปุ่ม `"บันทึก Raw Prompt"` (enabled เมื่อ dirty)
- **`AiRefineBar.tsx`:** แสดง **ทั้ง 2 โหมด** — Quick Chips 4 ปุ่ม (`ปรับบทพูดให้เป็นธรรมชาติขึ้น`, `ลดการใช้มือจับสินค้า`, `กระชับช็อตให้ไม่แน่นเกินไป`, `เน้นโทนเล่าเรื่องจริงใจ`), ช่องพิมพ์ feedback ภาษาไทย, ปุ่ม `"ให้ AI ปรับ Prompt"`, และ **Inline AI Refining Thinking Banner** พร้อม elapsed timer + ปุ่ม `"ยกเลิก"` ระหว่างรอ
- **`CostAndConfirmPanel.tsx`:** Sticky right panel บน Desktop (≥1024px) / bottom summary บน Mobile:
  - Resolution toggle (`480p` / `720p`)
  - Duration slider + numeric input (`2–45` วินาที)
  - Breakdown: ราคาประมาณการ (`estimateSatang` จาก Backend `/estimate`), ค่าสร้างภาพ `฿0.00`, **ยอด Wallet จริงจาก `useWallet()`** (`loading`/`error`/real balance), คงเหลือโดยประมาณ
  - **Insufficient Balance Banner:** เมื่อ `wallet !== null && estimateReady && wallet.availableSatang < estimateSatang` แสดงขาดอีกกี่บาท + ปุ่ม `"เติมเงินแล้วกลับมาหน้านี้"` → `/wallet?returnTo=/creative`
  - **Single Primary CTA:** ปุ่มเดียวชื่อ **`"ยืนยันและเริ่ม Generate"`** (ห้ามมีปุ่ม `"ยืนยัน Prompt นี้"` แบบ 2 ขั้นตอนอีก) — เมื่อกด: ถ้า `plan.status !== 'approved'` ให้เรียก `approvePlan` แล้ว `navigate('/progress')` ในการคลิกครั้งเดียว

### 4.5 `CreativePreviewScreen.tsx`
- จัดวาง 2-column grid (Desktop 65/35) ตาม `studio.css`:
  - Header toolbar: ปุ่มย้อนกลับ, Mode Toggle (`โหมดอ่านง่าย` ↔ `โหมดข้อความเต็ม`), `Rev X`, ตัวนับ `X / 25,000`, `Undo`, `คัดลอก`
  - Left column: **`PromptPreflightQaCard`** (อยู่เหนือ toggle views → แสดงทั้ง 2 โหมด) → `Structured View` (Overview + Scene/Subject, `ReferenceMappingBar`, `ShotTimeline` — **ไม่มีการ์ด Physics Guardrails / Negative Prompt**) หรือ `RawPromptEditor` → **`AiRefineBar`** (อยู่ใต้ toggle views → แสดงทั้ง 2 โหมด)
  - Right column: **`CostAndConfirmPanel`**
- หาก `parsed.parsedOk === false` ให้ default ไปโหมด `raw` พร้อม `<Banner tone="info">` อธิบายสั้น ๆ ว่าแสดงแบบข้อความเต็มเนื่องจากรูปแบบ Prompt ต่างจากเทมเพลตมาตรฐาน
- แสดง **Undo** ทันทีเมื่อแก้ shot, บันทึก raw prompt หรือ AI refine สำเร็จ

### 4.6 Pure Unit Tests (Node Vitest)
- `happyWanPromptParser.test.ts`: ทดสอบ parse format `[OVERVIEW]/[SHOT 1]`, parse Markdown format, graceful fallback เมื่อ format ไม่ตรง, `updateShotInPrompt` แก้เฉพาะ shot ที่ระบุและรักษา shot อื่น + `[NEGATIVE PROMPT]` ครบ 100%
- `promptLint.test.ts`: ทดสอบ `char_limit` (>25,000 → error), `reference_quota` (0 และ 50 → error, 1 และ 49 → ok), `image_tag_bounds` (`@Image4` เมื่อมี 3 รูป → warning), `timestamp_continuity` (gap detection), `hasBlockingLintError`

---

## 5. Acceptance Criteria (Definition of Done)

- [x] ไม่มี hardcoded `walletSatang: 25000` หรือ mock balance ใน `CreativePreviewContext.tsx` / `CreativePreviewScreen.tsx`
- [x] โหมด `Structured` **ไม่มี** การ์ด Physics Guardrails หรือ Negative Prompt แต่โหมด `Raw Prompt` ยังคงมีครบ 100%
- [x] `PromptPreflightQaCard` และ `AiRefineBar` แสดงและทำงานได้ใน **ทั้ง 2 โหมด** (`Structured` และ `Raw Prompt`)
- [x] ปุ่มยืนยันหลักเหลือ **ปุ่มเดียว** ชื่อ `"ยืนยันและเริ่ม Generate"` (ไม่มีปุ่ม `"ยืนยัน Prompt นี้"`)
- [x] `AiThinkingView` และ `AiRefineBar` มี live elapsed timer + cancel button (`AbortController`)
- [x] `WalletScreen` รองรับ `?returnTo=` แบบปลอดภัย (เฉพาะ relative path ขึ้นต้นด้วย `/` ไม่รับ `//`)
- [x] ไม่มี npm/Go dependency ใหม่ถูกเพิ่ม
- [x] `cd web && npm test && npm run typecheck && npm run build` ผ่าน 100% (รวม `happyWanPromptParser.test.ts` และ `promptLint.test.ts`)
- [x] `cd backend && CGO_ENABLED=0 go test ./... && go vet ./...` และ `node --test worker/test/*.test.mjs` ผ่าน 100%
- [x] ไม่มีไฟล์ใดนอกรายการ `Allowed Files / Scope` ถูกแก้ไข

---

## 6. Required Verification Commands

```bash
cd web && npm test && npm run typecheck && npm run build
cd backend && CGO_ENABLED=0 go test ./... && go vet ./...
node --test worker/test/*.test.mjs
git status -s
git diff --stat
```

---

## 7. Handoff Report (Write to Repo)

เขียนรายงานฉบับเต็มลงไฟล์ **`docs/handoffs/reports/TASK-003-report.md`** (ใช้สถานะ `READY_FOR_TEST` หรือ `BLOCKED` — ห้ามใช้คำว่า "เสร็จแล้ว" ก่อนผ่าน QA จริง) และตอบสั้น ๆ ในแชทพร้อมยืนยัน path ของไฟล์รายงานครับ

---

## 8. QA Review Findings (Must Fix Before `DONE`)

ผลตรวจ SA/QA โดย Antigravity (2026-12-25): Tests 32/32, typecheck, build, Worker 17/17 และ Go tests ผ่านหมดแล้ว **แต่พบ 4 บั๊กจริงใน Runtime ที่ต้องแก้ก่อนปิด `TASK-003`:**

### QA-BUG-1 [P0 — Data Loss / Stale Closure on Save] — ✅ FIXED (QA Verified)
- **ไฟล์:** `CreativePreviewScreen.tsx` & `RawPromptEditor.tsx`
- **อาการ:** `saveShot()` และปุ่มบันทึกใน `RawPromptEditor` เรียก `preview.updatePromptLocal(next)` แล้วเรียก `saveRawPrompt()` ทันทีโดยไม่ส่ง argument — `saveRawPrompt()` อ่านค่า `plan.videoPrompt` ตัวเก่าจาก closure รอบ render เดิม จึงส่ง Prompt **เก่า** ไปที่ `editComponent` แล้วนำ response เก่ามาเขียนทับการแก้ไขของผู้ใช้หายหมด
- **แนวทางแก้:**
  - ปรับ `saveRawPrompt(nextContent: string)` ให้รับและส่ง `nextContent` เข้า `editComponent` โดยตรง
  - ปรับ prop ของ `RawPromptEditor` เป็น `onSave: (nextPrompt: string) => void` และเรียก `onSave(draft)`
  - ปรับ `saveShot` ให้เรียก `void saveRawPrompt(nextRaw)`
  - หลีกเลี่ยงการ push Undo history ซ้ำ 2 ครั้งต่อการบันทึก 1 ครั้ง (push ครั้งเดียวให้สะอาดทั้งกรณีบันทึก backend สำเร็จและ fallback local)

### QA-BUG-2 [P0 — Full Page Reload Wipes Context] — ✅ FIXED (QA Verified)
- **ไฟล์:** `CostAndConfirmPanel.tsx`
- **อาการ:** ปุ่ม `"เติมเงินแล้วกลับมาหน้านี้"` เรียก `window.location.assign('/wallet?returnTo=/creative')` ทำให้รีโหลดทั้งหน้าเว็บและทำลาย `CreativePreviewContext` ในหน่วยความจำทั้งหมด
- **แนวทางแก้:** เปลี่ยนมาใช้ `useNavigate()` จาก `react-router-dom` แล้วเรียก `navigate('/wallet?returnTo=/creative')`

### QA-BUG-3 [P1 — Broken Refine Cancel & Timer Cleanup] — ✅ FIXED (QA Verified)
- **ไฟล์:** `CreativePreviewScreen.tsx` & `AiRefineBar.tsx`
- **อาการ:** `refineAbortRef.current` ใน `CreativePreviewScreen.tsx` ไม่เคยถูก assign ค่าจริง ทำให้กดปุ่ม `"ยกเลิก"` แล้ว HTTP request ของ `refinePrompt` ไม่ถูก abort จริง (รวมถึง `onAutoFix` บน `PromptPreflightQaCard` ที่สร้าง detached `AbortController`) และ `refineTimerRef` ไม่ถูก clear ก่อนเริ่ม refine รอบใหม่หรือตอน unmount
- **แนวทางแก้:**
  - ย้ายการถือ `AbortController` มาไว้ใน `CreativePreviewScreen.startRefine(feedback: string)`: abort request เก่าก่อน (ถ้ามี), เก็บ `refineAbortRef.current = controller`, reset `refineElapsed` เป็น `0`, clear interval เก่าก่อนตั้งใหม่ และ cleanup ทั้ง `refineAbortRef` และ `refineTimerRef` ใน `useEffect` unmount cleanup
  - ลดรูป prop `AiRefineBar.onSubmit` เป็น `(feedback: string) => void`

### QA-BUG-4 [P1 — Hard API Lint Errors Not Wired to Single CTA] — ✅ FIXED (QA Verified)
- **ไฟล์:** `CreativePreviewScreen.tsx` & `CostAndConfirmPanel.tsx`
- **อาการ:** ยังไม่ได้ต่อ `hasBlockingLintError(lintResult)` (`> 25,000` ตัวอักษร หรือรูปอ้างอิง `< 1` / `> 49`) เข้ากับ `canConfirm` ของปุ่ม `"ยืนยันและเริ่ม Generate"`
- **แนวทางแก้:** ส่ง `blockedByLint={hasBlockingLintError(lintResult)}` เข้า `CostAndConfirmPanel`, เพิ่ม `!blockedByLint` ใน `canConfirm` (คงหลัก Soft Gate: `warning`/`info` ห้ามบล็อกปุ่ม), และแสดงข้อความแจ้งสั้น ๆ ภาษาไทยเมื่อ `blockedByLint === true`

> **หมายเหตุ:** หลังแก้ครบ 4 จุดนี้ ให้รัน verification commands ใน Section 6 ทั้งหมด และอัปเดต `docs/handoffs/reports/TASK-003-report.md` (เพิ่มหัวข้อ `QA Fix Round`) พร้อมสถานะ `READY_FOR_TEST` ครับ

### QA-BUG-5 [P0 — React Rules of Hooks Violation / Crash on Load Completion] — ✅ FIXED (QA Verified)
- **ไฟล์:** `web/src/features/creative_preview/CreativePreviewScreen.tsx`
- **อาการ:** `useEffect` unmount cleanup ที่เพิ่มใหม่ (บรรทัด ~233) ถูกวางไว้ **หลัง** conditional early returns `if (preview.isLoading) return ...` (บรรทัด ~117) และ `if (preview.previewError) return ...` (บรรทัด ~129) — เมื่อ `preview.isLoading` เปลี่ยนจาก `true` → `false` React จะ throw `Rendered more hooks than during the previous render` และหน้าจอล่มทันที
- **แนวทางแก้:**
  - ย้าย `useEffect` unmount cleanup (`refineAbortRef.current?.abort()` + `clearInterval(refineTimerRef.current)`) ขึ้นไปวาง **ก่อน** `if (preview.isLoading)` ร่วมกับ `useEffect` ตัวอื่น ๆ ด้านบนของ component
  - *(ข้อแนะนำเพิ่มเติมเล็กน้อย)* ใน `saveShot()` ระวังอย่า push Undo history ซ้ำ 2 รอบเมื่อ `saveRawPrompt` สำเร็จ (ปัจจุบัน `updatePromptLocal` push 1 รอบ และ `applyPlanUpdate` ใน `saveRawPrompt` push อีก 1 รอบ — ให้เลือก update state โดยไม่ push ซ้ำได้หากทำแบบ clean และไม่แตะไฟล์นอก scope)
- **หลังแก้เสร็จ:** รัน `cd web && npm test && npm run typecheck && npm run build` และอัปเดต `docs/handoffs/reports/TASK-003-report.md` สถานะ `READY_FOR_TEST`

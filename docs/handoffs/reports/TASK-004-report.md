# TASK-004 Handoff Report — Phase 3: Product Input Zero-Paste Auto-Sync, 1–49 Quota, Canvas Cropper, Progress Auto-Poll & Real Video Result

- **Task ID:** `TASK-004`
- **Status:** `READY_FOR_TEST` (พร้อมให้ test — รอ Antigravity SA/QA รีวิวโค้ดและตรวจรับตาม `docs/04-qa-test-plan.md`)
- **Date:** 2026-12-25
- **Task File:** `docs/handoffs/TASK-004.md`
- **QA Fix Round 1:** แก้ครบ 5 จุดจาก Section 8 (QA-BUG-1 ถึง QA-BUG-5) — ดู Section 7 ด้านล่าง

---

## 1. Changed Files

### สร้างใหม่ (New)

| ไฟล์ | สรุป |
|---|---|
| `web/src/features/product_input/productInputRules.ts` | Pure rules: `MIN_PRODUCT_IMAGES=1`, `MAX_PRODUCT_IMAGES=49`, `canSelectMoreProductImages`, `isSupportedShopeeSnapshotUrl` (ใช้ `validateProductUrl`), `validateProductInputSubmission` (error ไทยครบทุกกรณี: ไม่มีสินค้า / รูป <1 หรือ >49 / upload ไม่มีรูปหน้า / upload ไม่ติ๊ก consent) |
| `web/src/features/product_input/productInputRules.test.ts` | 11 tests: quota `0/1/48/49/50`, supported/unsupported URLs, submission validation ครบทุกกรณีรวม Face Consent |
| `web/src/features/product_input/uploadApi.ts` | `uploadImageViaPresignedUrl(file, contentType)`: `POST /v1/uploads/image` → `PUT` ไฟล์พร้อม `uploadHeaders` → ตรวจ `res.ok` → คืน `publicUrl` (throw `ApiException` ข้อความไทยเมื่อล้มเหลว) |
| `web/src/features/generation/generationHelpers.ts` | `isRunTerminal` (succeeded/failed/cancelled), `computeReceiptSatang` (integer satang, refund = max(0, estimate−actual)), `getSucceededSceneOutputs` |
| `web/src/features/generation/generationHelpers.test.ts` | 9 tests: terminal statuses, receipt (normal/partial refund/zero refund/integer math), succeeded outputs |
| `web/src/features/product_input/components/ShopeeSyncCard.tsx` | Zero-Paste card 2 สถานะ: **Waiting** (pulse dot + คำแนะนำ 2 ขั้นตอน + error) / **Synced** (แถบเขียว + ชื่อสินค้า + micro-tip + ตัวนับ `X / 49` + clean grid **ไม่มี hash overlay** + ปุ่ม ✓/ดูเต็มจอ/✂️ ครอป + `+ เพิ่มรูปจากเครื่อง` + ล็อกเมื่อครบ 49) |
| `web/src/features/product_input/components/ClientImageCropper.tsx` | ฿0 HTML5 Canvas cropper: sliders 4 ด้าน (0–35%) + presets (`ตัดขอบ 10%`, `ตัดขอบล่าง 20%`, `รีเซ็ต`) + live preview + `toBlob('image/jpeg', 0.92)` → presigned upload + **CORS fallback** (`crossOrigin='anonymous'`, tainted → ข้อความไทยแนะนำอัปโหลดไฟล์แทน ไม่ crash) |
| `web/src/features/product_input/components/CharacterPicker.tsx` | Segmented 3 โหมด: AI (default) / อัปโหลดรูปใบหน้า (presigned upload + preview + privacy notice + **Explicit Face Consent checkbox**) / Saved (ลิงก์ไป `/characters` รองรับ list จริงใน TASK-005) |
| `web/src/styles/product-flow.css` | CSS สำหรับ sync card, clean grid, cropper modal, character picker, summary card, result video frame 9:16 |
| `docs/handoffs/reports/TASK-004-report.md` | รายงานฉบับนี้ |

### แก้ไข (Modified)

| ไฟล์ | สรุป |
|---|---|
| `web/src/main.tsx` | เพิ่ม import `./styles/product-flow.css` |
| `web/src/shared/ui/Icon.tsx` | เพิ่ม SVG icons 5 ตัว: `scissors`, `upload`, `download`, `video`, `eye` |
| `web/src/features/product_input/ProductInputScreen.tsx` | **รื้อใหม่:** ถอดช่องวางลิงก์ `<input>` ออกทั้งหมด — รับ snapshot ผ่าน `createShopeeExtensionBridge()` + ตรวจ `isSupportedShopeeSnapshotUrl` ก่อนรับ; ใช้ `ShopeeSyncCard` + Brief (chips + 9:16 static) + `CharacterPicker` + Summary/CTA; กด `"สร้าง Video Prompt"` → ตรวจ `validateProductInputSubmission` → สร้าง `AbortController` + `registerPreviewAbort` + `beginPreview` → **`navigate('/creative')` ทันที** → `generatePreview(..., signal)` ในพื้นหลัง → `completePreview`/`failPreview` (abort ไม่เขียนทับ state) |
| `web/src/features/creative_preview/CreativePreviewContext.tsx` | Surgical: เพิ่ม `characterImageUrl` ใน state (คงค่าผ่าน `loadPlan`/`completePreview`), เพิ่ม `registerPreviewAbort(controller)` / `cancelPreview()` |
| `web/src/features/creative_preview/CreativePreviewScreen.tsx` | Surgical: `cancelThinking` เรียก `preview.cancelPreview()` ก่อน abort จริง |
| `web/src/features/generation/GenerationProgressScreen.tsx` | แนบ `character_image` reference (รวม ≤50); **Auto-Poll ทุก 4000ms** (`useEffect` + `setInterval`, หยุดเมื่อ `isRunTerminal` หรือ unmount); Retry Scene เปิด **กล่องยืนยันค่าใช้จ่ายเพิ่ม** ก่อนเรียก `retryScene`; เมื่อ succeeded → บันทึก `sessionStorage['affiliatevideo:last-run']` + `navigate('/result', { state: { run } })` |
| `web/src/features/result/VideoResultScreen.tsx` | **รื้อ mock ทั้งหมด:** อ่าน run จาก `location.state?.run` หรือ fallback `sessionStorage`; ไม่มี run → `<EmptyState>` + ปุ่มไป `/projects`/`/create`; `<video controls playsInline>` จาก `outputUri` จริง + สลับคลิปแยก Scene + ปุ่มดาวน์โหลด + Receipt จาก `computeReceiptSatang` (integer satang จริง) |

---

## 2. Summary of Changes

### 2.1 Pure Rules (ข้อ 4.1)
- โควตา `1–49` รูปบังคับทั้ง UI (`ShopeeSyncCard` ล็อกปุ่มเมื่อครบ 49 + ข้อความอธิบายช่อง Character Sheet) และ pure helper (20 tests ใหม่ผ่านครบ)
- `isSupportedShopeeSnapshotUrl` ใช้ `validateProductUrl` เดิม (https + `shopee.co.th`/`www.`/`s.shopee.co.th` เท่านั้น) — snapshot จากโดเมนอื่นถูกปฏิเสธพร้อมข้อความชัดเจน

### 2.2 Presigned Upload (ข้อ 4.2)
- ตรวจ response shape จริงจาก backend (`publicUrl`, `uploadUrl`, `uploadHeaders` ตาม `higgsfield_upload.go`) — headers ถูก forward ไปยัง `PUT` ทุก key ที่เป็น string

### 2.3 Zero-Paste UX (ข้อ 4.3–4.5)
- ไม่มี `<input>` URL และไม่มี raw hash overlay เหลืออยู่ (grep ยืนยัน 0 ผลลัพธ์)
- Cropper เป็นการครอปในเบราว์เซอร์ล้วน (ต้นทุน ฿0, ไม่มี Image Generation API) พร้อม CORS safety ไม่ crash

### 2.4 Immediate Transition + Real Abort (ข้อ 4.6)
- กด CTA → `navigate('/creative')` ทันที (ผู้ใช้เห็น `AiThinkingView` ตั้งแต่เสี้ยววินาทีแรก) แล้ว request รันต่อในพื้นหลัง
- ปุ่มยกเลิกใน `AiThinkingView` → `cancelPreview()` → abort `generatePreview` จริง; abort ไม่เขียนทับ error state ที่ตั้งไว้แล้ว

### 2.5 Auto-Poll & Retry Confirmation (ข้อ 4.7)
- Poll ทุก 4 วินาที, หยุดเองเมื่อ terminal/unmount, transient poll failure ไม่หยุด loop
- Retry confirmation แจ้งชัด `"การลองใหม่เฉพาะ Scene นี้อาจมีค่าใช้จ่ายเพิ่มเติม — Scene ที่สำเร็จแล้วจะไม่ถูกสร้างซ้ำ"` (คงกฎ Scene Independence)

### 2.6 Real Video Result (ข้อ 4.8)
- ไม่มีตัวเลข mock `฿110.00 / ฿104.00 / ฿6.00` เหลืออยู่ (grep ยืนยัน 0 ผลลัพธ์) — Receipt คำนวณจาก integer satang จริงของ run

### 2.7 Rules of Hooks
- `GenerationProgressScreen` / `VideoResultScreen` / `ProductInputScreen`: hooks ทั้งหมดประกาศก่อน conditional early return (ตรวจแล้วไม่มี violation)

---

## 3. Verification Results (Actual Output)

### 3.1 `cd web && npm test && npm run typecheck && npm run build` → **PASS ทั้งหมด** *(รันใหม่หลัง QA Fix Round 1)*

```text
> vitest run
 Test Files  8 passed (8)
      Tests  52 passed (52)
   Start at  15:14:45
   Duration  470ms

> affiliate-video-web@1.0.0 typecheck
> tsc --noEmit
(ไม่มี error)

> affiliate-video-web@1.0.0 build
✓ 84 modules transformed.
dist/index.html                   0.97 kB │ gzip:  0.49 kB
dist/assets/index-Qs9zpUbV.css   36.55 kB │ gzip:  6.72 kB
dist/assets/index-chpserWF.js   360.55 kB │ gzip: 110.03 kB
✓ built in 638ms
```

- Test ใหม่ทั้ง 2 ไฟล์ผ่านครบ (เดิม 6 ไฟล์ / 32 tests → ตอนนี้ 8 ไฟล์ / 52 tests)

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
 M .github/copilot-instructions.md        ← pre-existing (นอก scope)
 M Makefile                               ← TASK-001 (done)
 M backend/internal/usecase/generation/service.go        ← TASK-001 (done)
 M backend/internal/usecase/generation/service_test.go   ← TASK-001 (done)
 M contracts/provider/higgsfield.md       ← pre-existing (นอก scope)
 M web/index.html                         ← TASK-002 (done)
 M web/src/App.tsx                        ← TASK-002 (done)
 M web/src/core/api/client.ts             ← TASK-003 (done)
 M web/src/features/creative_preview/CreativePreviewContext.tsx   ← TASK-003 + TASK-004 (surgical)
 M web/src/features/creative_preview/CreativePreviewScreen.tsx    ← TASK-003 + TASK-004 (surgical)
 M web/src/features/creative_preview/creativeRepository.ts        ← TASK-003 (done)
 M web/src/features/generation/GenerationProgressScreen.tsx       ← TASK-004
 D web/src/features/product_input/ExtensionGate.tsx      ← TASK-002 (done)
 M web/src/features/product_input/ProductInputScreen.tsx ← TASK-004
 M web/src/features/result/VideoResultScreen.tsx        ← TASK-004
 M web/src/features/wallet/WalletScreen.tsx             ← TASK-003 (done)
 M web/src/main.tsx                       ← TASK-002/003 + TASK-004 (import product-flow.css)
 M web/src/shared/AppShell.tsx            ← TASK-002 (done)
 M worker/src/state.js                    ← TASK-001 (done)
?? AGENTS.md, docs/00–04, docs/handoffs/  ← pre-existing untracked (เอกสาร Antigravity)
?? web/src/features/creative_preview/{components,lint,parser}/  ← TASK-003 (done)
?? web/src/features/generation/generationHelpers.{ts,test.ts}   ← TASK-004 (ใหม่)
?? web/src/features/product_input/ExtensionBanner.tsx           ← TASK-002 (done)
?? web/src/features/product_input/components/                   ← TASK-004 (ใหม่ 3 ไฟล์)
?? web/src/features/product_input/productInputRules.{ts,test.ts} ← TASK-004 (ใหม่)
?? web/src/features/product_input/uploadApi.ts                  ← TASK-004 (ใหม่)
?? web/src/features/wallet/{WalletContext.tsx,walletContext.test.ts} ← TASK-002 (done)
?? web/src/shared/ui/                     ← TASK-002/003 (done)
?? web/src/styles/                        ← TASK-002/003 + TASK-004 (product-flow.css)
?? worker/test/state.test.mjs             ← TASK-001 (done)

 19 files changed, 1171 insertions(+), 775 deletions(-)
```

### 3.5 Dependency Manifest Check

```bash
git diff --stat web/package.json web/package-lock.json backend/go.mod
```

→ **ผลลัพธ์ว่าง (empty)** — ไม่มี npm/Go dependency ใหม่ถูกเพิ่ม

### 3.6 Acceptance Spot Checks

- `grep "productUrlField|วางลิงก์สินค้า" ProductInputScreen.tsx` → **0 ผลลัพธ์** (ไม่มีช่องวางลิงก์)
- `grep "image-filename" ProductInputScreen.tsx ShopeeSyncCard.tsx` → **0 ผลลัพธ์** (ไม่มี raw hash overlay)
- `grep "฿110.00|฿104.00|฿6.00" web/src/` → **0 ผลลัพธ์** (ไม่มีตัวเลข mock)

---

## 4. Acceptance Criteria Checklist (Section 5 ของ TASK-004.md)

- [x] ไม่มีช่องวางลิงก์ Shopee (`<input>` URL) และไม่มี raw hash overlay (`image-filename`) ใน `ProductInputScreen.tsx` / `ShopeeSyncCard.tsx`
- [x] โควตา Product Reference Image (`min 1`, `max 49`, กัน 1 ช่องสำหรับ Character Sheet) ทำงานครบทั้ง UI และ pure helper tests
- [x] มี `ClientImageCropper.tsx` (HTML5 Canvas ฿0) และ `uploadApi.ts` (presigned URL upload) พร้อม CORS error fallback
- [x] กด `"สร้าง Video Prompt"` แล้วเปลี่ยนไปหน้า `AiThinkingView` ทันที และปุ่มยกเลิก abort HTTP request ได้จริง
- [x] `GenerationProgressScreen` มี auto-poll ทุก 4 วินาทีพร้อม unmount cleanup และยืนยันค่าใช้จ่ายเพิ่มก่อน Retry Scene
- [x] `VideoResultScreen` มี `<video controls playsInline>`, ปุ่มดาวน์โหลด และ Receipt จริง (ไม่มี `฿110.00 / ฿104.00 / ฿6.00`)
- [x] ไม่มี React Rules-of-Hooks violation (hooks ทั้งหมดอยู่ก่อน early `return`)
- [x] ไม่มี npm/Go dependency ใหม่ถูกเพิ่ม
- [x] `cd web && npm test && npm run typecheck && npm run build` ผ่าน 100% (รวม 2 test files ใหม่)
- [x] `cd backend && CGO_ENABLED=0 go test ./... && go vet ./...` และ `node --test worker/test/*.test.mjs` ผ่าน 100%
- [x] ไม่มีไฟล์ใดนอกรายการ `Allowed Files / Scope` ถูกแก้ไขโดย Task นี้

---

## 7. QA Fix Round 1 (Section 8 ของ TASK-004.md — QA-BUG-1 ถึง QA-BUG-5)

แก้ครบทั้ง 5 จุดภายในไฟล์ Scope เดิมของ TASK-004 เท่านั้น:

### `QA-BUG-1` [P0 — Regression: `ExtensionBanner` ถูกลบออกจาก `ProductInputScreen.tsx`] — **FIXED**
- Re-import `ExtensionBanner` จาก `./ExtensionBanner` และ render `<ExtensionBanner />` ด้านบนภายใน `<div className="app-content">` เหมือนเดิมตาม TASK-002

### `QA-BUG-2` [P0 — `characterImageUrl` ไม่เคยถูกส่งเข้า `CreativePreviewContext`] — **FIXED**
- `CreativePreviewContext.tsx`: ปรับ signature เป็น `beginPreview(referenceImages: string[], characterImageUrl?: string | null)` (ทั้ง interface และ implementation) และบันทึก `characterImageUrl: characterImageUrl ?? null` ลง state
- `ProductInputScreen.tsx` (`submit()`): คำนวณ `chosenImages` จาก `current` (`stateRef.current`) ครั้งเดียว → เรียก `preview.beginPreview(chosenImages, current.characterMode === 'upload' ? current.characterImageUrl : null)` และใช้ `chosenImages` ตัวเดียวกันส่งเข้า `generatePreview`
- ผลลัพธ์: `preview.characterImageUrl` ใน `GenerationProgressScreen` ได้รับค่าจริงและถูกแนบเป็น `character_image` reference ไปยัง R2V

### `QA-BUG-3` [P0 — `ClientImageCropper.tsx` ส่งออกภาพขนาดเดิมที่มีขอบว่าง/ดำ] — **FIXED**
- ปรับ `draw()` ให้ตั้งขนาด canvas เท่าส่วนที่ครอปก่อนวาด: `outW = Math.max(1, Math.round(sw))`, `outH = Math.max(1, Math.round(sh))`, `canvas.width = outW; canvas.height = outH;` แล้ว `ctx.drawImage(image, sx, sy, sw, sh, 0, 0, outW, outH)` — ภาพ JPEG ที่ export มีขนาดเท่าส่วนที่ครอปจริง ไม่มีขอบว่าง/ดำ

### `QA-BUG-4` [P1 — `isRunTerminal` ขาดสถานะ `'reconciliation_required'`] — **FIXED**
- เพิ่ม `'reconciliation_required'` ใน `TERMINAL_RUN_STATUSES` (อ้างอิง `backend/internal/domain/generation.go`) และเพิ่ม assertion ใน `generationHelpers.test.ts` ยืนยัน `isRunTerminal('reconciliation_required') === true` — auto-poll หยุดเมื่อ run เข้าสู่สถานะดังกล่าว

### `QA-BUG-5` [P1 — Minor UX & Link Hygiene] — **FIXED**
- `ShopeeSyncCard.tsx`: ปุ่ม toggle เลือกรูปตอนยังไม่ได้เลือกเปลี่ยนจาก `<Icon name="eye" />` เป็น `<span aria-hidden="true">+</span>` (ไม่ซ้ำกับปุ่ม Lightbox ที่ใช้ `eye`)
- `CharacterPicker.tsx`: เปลี่ยน `<a href="/characters">` เป็น `<Link to="/characters">` จาก `react-router-dom` (ไม่ reload ทั้งหน้า ไม่ล้าง Context) + `stopPropagation()` บน interactive controls ที่ซ้อนอยู่ใน `.character-option` (ปุ่มอัปโหลดรูปหน้า และ label consent)

---

## 5. Notes / Risks / Deviations

1. **Pre-existing changes นอก scope ใน working tree:** ไฟล์ของ TASK-001/002/003 และ `.github/copilot-instructions.md`, `contracts/provider/higgsfield.md` มีสถานะค้างอยู่ก่อนเริ่ม TASK-004 — ผมไม่ได้แก้ไขเพิ่มและไม่ได้ commit สิ่งใด
2. **`CreativePreviewContext` / `CreativePreviewScreen` แก้แบบ surgical ตาม Allowed Files:** เพิ่ม `characterImageUrl`, `registerPreviewAbort`, `cancelPreview` และเรียก `cancelPreview()` ใน `cancelThinking` เท่านั้น — ไม่รื้อส่วนอื่น
3. **`character_image` reference:** แนบเป็นรายการที่ `(type: 'character_image')` เพิ่มจากรูปสินค้า รวมไม่เกิน 50 ตาม ADR-06 — การบังคับ quota ฝั่ง UI ทำที่ `ShopeeSyncCard` (49) + 1 ช่อง character
4. **Auto-poll transient failure:** poll ที่ล้มเหลวชั่วคราว (network glitch) จะไม่หยุด loop — รอบถัดไปลองใหม่เอง; terminal reconciliation ยังอยู่ฝั่ง backend
5. **`VideoResultScreen` อ่าน run จาก router state ก่อน sessionStorage:** รองรับทั้งกรณีกดปุ่มปกติและ refresh หน้า (deep-link จาก `/projects/:id/runs/:runId` จะมาใน TASK-005 ตามแผน Phase 4)
6. **Cropper CORS:** รูปจากโดเมนภายนอกที่ไม่ส่ง CORS header จะแสดงข้อความแนะนำอัปโหลดไฟล์จากเครื่องแทน (ไม่ crash) — รูปที่อัปโหลดผ่าน presigned URL ครอปได้ปกติ
7. **หมายเหตุสถานะ:** รายงานนี้ใช้สถานะ `READY_FOR_TEST` ("พร้อมให้ test") ตามกติกา — ยังไม่ถือว่า "เสร็จแล้ว" จนกว่า Antigravity QA จะตรวจรับผ่านจริง

---

## 8. Next Steps (สำหรับ Antigravity)

1. SA รีวิว diff ของไฟล์ TASK-004 ทั้งหมด (โดยเฉพาะ `ProductInputScreen`, `ShopeeSyncCard`, `ClientImageCropper`, `GenerationProgressScreen`, `VideoResultScreen`) รวมถึง QA Fix Round 1 ใน Section 7
2. QA รันชุดคำสั่งตรวจสอบใน Section 3 ซ้ำเพื่อยืนยันผล
3. ทดสอบ manual: ซิงก์สินค้าผ่าน Extension (Waiting → Synced), ตรวจ ExtensionBanner บน `/create`, เลือกรูปจนครบ 49 (ต้องล็อก), ครอปรูป (ตรวจว่าภาพที่ได้มีขนาดเท่าส่วนที่ครอป ไม่มีขอบดำ), อัปโหลดรูปจากเครื่อง, อัปโหลดรูปหน้า + consent (ตรวจว่า `character_image` ถูกส่งเข้า R2V), กดสร้าง → เห็น AiThinkingView ทันที → กดยกเลิก, ตรวจ auto-poll หยุดเมื่อ terminal (รวม `reconciliation_required`), กด Retry Scene (ต้องมี confirmation), ตรวจหน้า Result เล่นวิดีโอจริง + ดาวน์โหลด + Receipt ตรงกับ run, ตรวจลิงก์ "ตัวละครของฉัน" ไม่ reload หน้า
4. ผ่าน QA แล้วอัปเดตสถานะ TASK-004 เป็น `DONE` และออกใบสั่งงาน `TASK-005`

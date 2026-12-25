# TASK-004 — Phase 3: Product Input Zero-Paste Auto-Sync, 1–49 Quota, Canvas Cropper, Progress Auto-Poll & Real Video Result

> **Status:** `DONE` *(QA Passed หลัง Fix Round 1 วันที่ 2026-12-25 — Web 52/52 tests + typecheck + build, Worker 17/17 tests, แก้ครบ QA-BUG-1..5)*  
> **Assigned To:** GitHub Copilot (DeepSeek / GLM via Deploy.com in VS Code)  
> **Issued By:** Antigravity (PM / SA / UX-UI / QA)  
> **Depends On:** `TASK-003` (`DONE`)

---

## 1. Objective

ยกระดับ Creation Flow ต้นทางและปลายทางให้สมบูรณ์และตรงสเปก `docs/02-ux-ui-spec.md` §4.1, §4.3, §4.4:

1. **Product Input — Zero-Paste Shopee Auto-Sync (`ProductInputScreen.tsx`):**
   - ถอดช่องวางลิงก์ `<input>` ออกทั้งหมด ใช้ **Shopee Auto-Sync Card** 2 สถานะ: **Waiting** (คำแนะนำ 2 ขั้นตอน: เปิดหน้าสินค้า Shopee ค้างไว้ → สลับกลับมาที่แอป) และ **Synced** (แถบสีเขียว + ชื่อสินค้า + กริดรูปคลีน **ไม่มี raw hash overlay**)
   - ตรวจสอบโดเมน `shopee.co.th` / `s.shopee.co.th` ภายใน snapshot ที่รับเข้ามา (ความปลอดภัย)
   - บังคับโควตา **Product Reference Image `1–49` รูป** (กัน 1 ช่องสำหรับ Character Sheet = รวมสูงสุด 50 `image_urls` ตาม Happy Wan API spec)
   - เพิ่มอัปโหลดรูปเพิ่มเติมผ่าน Presigned URL (`POST /v1/uploads/image` → `PUT` → `publicUrl`)
   - เพิ่ม **฿0 Client-Side Canvas Cropper (`ClientImageCropper.tsx`)** สำหรับครอปตัดกรอบโปรโมชัน/ป้ายราคาในเบราว์เซอร์
   - เพิ่ม Character Picker 3 แบบจริง (AI / อัปโหลดรูปใบหน้าพร้อม Preview + Privacy Notice + Explicit Face Consent / Saved Character)
   - กด `"สร้าง Video Prompt"` แล้วเปลี่ยนเข้า `/creative` (`AiThinkingView`) ทันที พร้อม `AbortController` ที่กดยกเลิกได้จริง
2. **Generation Progress Auto-Poll (`GenerationProgressScreen.tsx`):**
   - เพิ่ม **Auto-Polling Loop ทุก 4 วินาที** หยุดอัตโนมัติเมื่อถึง terminal state หรือ unmount
   - กด Retry Scene ที่ล้มเหลวต้องแสดงยืนยันค่าใช้จ่ายเพิ่มก่อนเรียก `retryScene`
   - แนบ `character_image` reference หากผู้ใช้อัปโหลดรูปใบหน้าไว้ และส่ง `GenerationRunView` จริงไป `/result` (router state + `sessionStorage`)
3. **Real Video Result & Receipt (`VideoResultScreen.tsx`):**
   - แทนที่หน้า mock ทั้งหมด (ลบตัวเลข `฿110.00 / ฿104.00 / ฿6.00`) ด้วย **`<video controls playsInline>`** จาก `outputUri` จริง, สลับดูคลิปแยกตาม Scene ได้, ปุ่มดาวน์โหลด, และ **Receipt card จาก integer satang จริง**

---

## 2. Mandatory Context to Read First

- `AGENTS.md`
- `docs/01-requirements.md` (`FR-01`, `FR-03`, `FR-04`)
- `docs/02-ux-ui-spec.md` (§4.1, §4.3, §4.4)
- `docs/03-architecture.md` (§2.2, `ADR-06`)
- `docs/handoffs/TASK-004.md` (ใบสั่งงานนี้)

---

## 3. Allowed Files / Scope (Strict Boundary)

อนุญาตให้แก้ไข/สร้างได้ **เฉพาะไฟล์ต่อไปนี้เท่านั้น**:

- `web/src/styles/product-flow.css` *(สร้างใหม่)*
- `web/src/main.tsx` *(เพิ่ม import `./styles/product-flow.css`)*
- `web/src/shared/ui/Icon.tsx` *(เพิ่ม SVG icons: `scissors`, `upload`, `download`, `video`, `eye` ถ้ายังไม่มี)*
- `web/src/features/product_input/uploadApi.ts` *(สร้างใหม่)*
- `web/src/features/product_input/productInputRules.ts` *(สร้างใหม่)*
- `web/src/features/product_input/productInputRules.test.ts` *(สร้างใหม่)*
- `web/src/features/product_input/components/ShopeeSyncCard.tsx` *(สร้างใหม่)*
- `web/src/features/product_input/components/ClientImageCropper.tsx` *(สร้างใหม่)*
- `web/src/features/product_input/components/CharacterPicker.tsx` *(สร้างใหม่)*
- `web/src/features/product_input/ProductInputScreen.tsx`
- `web/src/features/creative_preview/CreativePreviewContext.tsx` *(เพิ่มแบบ surgical: `characterImageUrl` + `registerPreviewAbort` / `cancelPreview` เพื่อ abort `generatePreview` จริงจาก `AiThinkingView`)*
- `web/src/features/creative_preview/CreativePreviewScreen.tsx` *(เพิ่มแบบ surgical: เรียก `preview.cancelPreview()` ใน `cancelThinking`)*
- `web/src/features/generation/generationHelpers.ts` *(สร้างใหม่)*
- `web/src/features/generation/generationHelpers.test.ts` *(สร้างใหม่)*
- `web/src/features/generation/GenerationProgressScreen.tsx`
- `web/src/features/result/VideoResultScreen.tsx`
- `docs/handoffs/reports/TASK-004-report.md` *(สร้างใหม่สำหรับเขียน Handoff Report ลงใน Repo)*

**Explicit Out of Scope (ห้ามแตะใน Task นี้):**
- **ห้ามเพิ่ม npm dependency ใหม่**
- **ห้ามแก้** `backend/`, `worker/`, `extension/`, หรือ `app/` (D1 Persistence, Projects/Characters APIs, Layer 2 QA จะทำใน Phase 4 `TASK-005`)
- **ข้อควรระวัง React Rules of Hooks:** ประกาศ `useState`, `useEffect`, `useMemo`, `useCallback`, `useRef` **ทั้งหมดก่อน** conditional early `return` เสมอ!

---

## 4. Implementation Requirements

### 4.1 Pure Rules (`product_input/productInputRules.ts`)
- Export constants: `MIN_PRODUCT_IMAGES = 1`, `MAX_PRODUCT_IMAGES = 49`
- `canSelectMoreProductImages(selectedCount: number): boolean` → `selectedCount < MAX_PRODUCT_IMAGES`
- `isSupportedShopeeSnapshotUrl(rawUrl: string): boolean` → ตรวจด้วย `validateProductUrl(rawUrl) === null`
- `validateProductInputSubmission(input: { hasProduct: boolean; selectedImageCount: number; characterMode: 'ai' | 'upload' | 'saved'; faceConsent: boolean; hasCharacterImage: boolean }): string | null`
  - คืน error message ภาษาไทยชัดเจนเมื่อ: ไม่มีสินค้าซิงก์, รูปสินค้า `< 1` หรือ `> 49`, โหมด `upload` แต่ไม่ติ๊ก Face Consent, หรือโหมด `upload` แต่ยังไม่ได้อัปโหลดรูปใบหน้า

### 4.2 Presigned Upload Helper (`product_input/uploadApi.ts`)
- `uploadImageViaPresignedUrl(file: Blob | File, contentType: string): Promise<string>`:
  1. เรียก `api.post('/v1/uploads/image', { contentType })` → รับ `{ publicUrl, uploadUrl, uploadHeaders }`
  2. `fetch(uploadUrl, { method: 'PUT', headers: uploadHeaders, body: file })`
  3. ตรวจ `res.ok` และคืน `publicUrl` (ถ้าล้มเหลว throw `ApiException` พร้อมข้อความไทยเป็นมิตร)

### 4.3 `ShopeeSyncCard.tsx` (Zero-Paste UX — ไม่มีช่องวางลิงก์!)
- **Waiting State (`product === null`):**
  - แสดง animated pulse dot + `"กำลังรอตรวจจับหน้าสินค้าจาก Shopee..."`
  - การ์ดคำแนะนำ 2 ขั้นตอน: `1. เปิดหน้าสินค้าบน Shopee ค้างไว้` → `2. สลับกลับมาที่ AffiliateVideo`
  - แสดงข้อความ error ชัดเจนถ้ามี (เช่น extension เชื่อมต่อไม่ได้ หรือ snapshot ไม่ใช่โดเมน Shopee)
- **Synced State (`product !== null`):**
  - แสดงแถบสีเขียว `"● ซิงก์อัตโนมัติจากหน้าสินค้า Shopee ที่เปิดค้างไว้"` + ข้อความ `"ต้องการเปลี่ยนสินค้า? เปิดหน้าสินค้าใหม่บน Shopee แล้วสลับกลับมา"`
  - แสดงชื่อสินค้า + Micro-tip 1 บรรทัดแนะนำให้เลือกรูปสินค้าที่ไม่มีป้ายลดราคา/กรอบโปรโมชันบัง
  - แสดงตัวนับ: **`"เลือกรูปสินค้าอ้างอิง (เลือกแล้ว X / 49 รูป · บังคับอย่างน้อย 1 รูป · กัน 1 ช่องให้ Character Sheet)"`**
  - **Clean Image Grid:** แสดงรูปสินค้า **ไม่มี raw hash overlay (`image-filename`)**; มีปุ่ม `✓` เลือก/ยกเลิก, ปุ่มเปิดดูเต็มจอ (Lightbox), และปุ่ม `✂️ ครอป` (`ClientImageCropper`)
  - ปุ่ม **`+ เพิ่มรูปจากเครื่อง`** (file input `image/jpeg,image/png,image/webp` → `uploadImageViaPresignedUrl` → เพิ่มเข้า grid และเลือกให้อัตโนมัติถ้ายังไม่ครบ 49 รูป)
  - เมื่อครบ 49 รูป: ล็อกไม่ให้เลือก/อัปโหลดรูปสินค้าเพิ่มพร้อมข้อความอธิบายว่ากัน 1 ช่องสำหรับ Character Sheet

### 4.4 `ClientImageCropper.tsx` (฿0 HTML5 Canvas Cropper)
- Modal/Drawer ใช้ `<canvas>` ในเบราว์เซอร์ (ต้นทุน API = **฿0**)
- มี controls ปรับตัดขอบ 4 ด้าน (`Top`, `Bottom`, `Left`, `Right` percentage sliders 0–35%) + Preset (`ตัดขอบ 10%`, `ตัดขอบล่าง 20%`, `รีเซ็ต`) + live preview บน `<canvas>`
- กด `"ครอปและใช้รูปนี้"` → `canvas.toBlob(..., 'image/jpeg', 0.92)` → `uploadImageViaPresignedUrl` → แทนที่หรือเพิ่มเข้า reference images
- **CORS Safety:** โหลดรูปด้วย `crossOrigin = 'anonymous'`; หาก canvas tainted (CORS ไม่อนุญาต) ให้แสดงข้อความเป็นมิตรภาษาไทยแนะนำให้อัปโหลดไฟล์รูปจากเครื่องแทน (ห้าม crash!)

### 4.5 `CharacterPicker.tsx`
- Segmented cards 3 ตัวเลือก:
  1. `ให้ AI ออกแบบตัวละครให้` (Default)
  2. `ใช้รูปใบหน้าของฉัน / ผู้ที่อนุญาต` → file upload (`uploadImageViaPresignedUrl`) + thumbnail preview + คำอธิบายความเป็นส่วนตัว (การประมวลผล, ส่งต่อ provider, การลบ) + **Checkbox Explicit Face Consent**
  3. `เลือกตัวละครที่บันทึกไว้` → แสดงข้อความสุภาพพร้อมลิงก์ไปหน้า `/characters` (รองรับ list จริงใน Phase 4 `TASK-005`)

### 4.6 `ProductInputScreen.tsx` & Immediate Transition to `AiThinkingView`
- **ไม่มี `<input>` สำหรับวางลิงก์ Shopee แล้ว** (รับ snapshot ผ่าน `createShopeeExtensionBridge()` + ตรวจ `isSupportedShopeeSnapshotUrl` ก่อนรับ)
- รวม `ShopeeSyncCard` + Optional Brief (พร้อม Quick suggestion chips + static `9:16 แนวตั้ง`) + `CharacterPicker` + Summary/CTA Card (`"สร้าง Video Prompt"`)
- กด `"สร้าง Video Prompt"`:
  1. ตรวจ `validateProductInputSubmission`
  2. สร้าง `AbortController`, เก็บผ่าน `preview.registerPreviewAbort(controller)` และเก็บ `characterImageUrl` (ถ้ามี)
  3. เรียก `preview.beginPreview(selectedImages)` และ **`navigate('/creative')` ทันที** เพื่อให้ผู้ใช้เห็น `AiThinkingView` ตั้งแต่เสี้ยววินาทีแรก
  4. เมื่อ `generatePreview(..., controller.signal)` สำเร็จ → `preview.completePreview(plan)`
  5. หากถูก abort → ไม่เขียนทับ error state; หาก error อื่น → `preview.failPreview(friendlyMessage)`

### 4.7 `GenerationProgressScreen.tsx` (Auto-Poll + Retry Confirmation)
- ส่ง `character_image` ใน `references` เพิ่มอีก 1 รายการ (รวมไม่เกิน 50) หาก `preview.characterImageUrl` มีค่า
- **Auto-Polling Loop:** เมื่อ `run.status` ยังไม่ใช่ terminal (`!isRunTerminal(run.status)`) ให้ตั้ง `setInterval` ทุก `4000ms` เรียก `pollRun(run.id)` และ `clearInterval` ทันทีเมื่อถึง terminal หรือ unmount
- **Failed-Scene Retry Confirmation:** กด `"ลองใหม่"` บน Scene ที่ `failed` → เปิดกล่องยืนยันแจ้งชัดเจนว่า **"การลองใหม่เฉพาะ Scene นี้อาจมีค่าใช้จ่ายเพิ่มเติม — Scene ที่สำเร็จแล้วจะไม่ถูกสร้างซ้ำ"** ก่อนเรียก `retryScene`
- เมื่อ `run.status === 'succeeded'` → บันทึก `run` ลง `sessionStorage` (`affiliatevideo:last-run`) และส่งผ่าน `navigate('/result', { state: { run } })`

### 4.8 `VideoResultScreen.tsx` (Real Video + Real Receipt)
- อ่าน `GenerationRunView` จาก `location.state?.run` หรือ fallback `sessionStorage.getItem('affiliatevideo:last-run')`
- **ห้ามมีตัวเลข mock (`฿110.00`, `฿104.00`, `฿6.00`) เด็ดขาด**
- หากไม่มีข้อมูล run ให้แสดง `<EmptyState>` พร้อมปุ่มกลับไป `/projects` หรือ `/create`
- แสดง **`<video controls playsInline>`** จาก `outputUri` ของ Scene ที่สำเร็จ (ถ้ามีหลาย Scene มีปุ่มสลับเลือกเล่นแต่ละคลิป) + ปุ่ม **ดาวน์โหลดวิดีโอ**
- แสดง **Usage Receipt Card** จาก integer satang จริง (`computeReceiptSatang(run)`: `estimateSatang`, `actualSatang`, `refundedSatang = Math.max(0, estimate - actual)`, `run.id`)

### 4.9 Pure Unit Tests (Node Vitest)
- `productInputRules.test.ts`: ทดสอบ quota `0 / 1 / 49 / 50`, `canSelectMoreProductImages`, `isSupportedShopeeSnapshotUrl`, `validateProductInputSubmission` (ครบทุกกรณีรวม Face Consent)
- `generationHelpers.test.ts`: ทดสอบ `isRunTerminal`, `computeReceiptSatang` (normal / partial refund / zero refund / integer satang math), `getSucceededSceneOutputs`

---

## 5. Acceptance Criteria (Definition of Done)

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

เขียนรายงานฉบับเต็มลงไฟล์ **`docs/handoffs/reports/TASK-004-report.md`** (ใช้สถานะ `READY_FOR_TEST` หรือ `BLOCKED` — ห้ามใช้คำว่า "เสร็จแล้ว" ก่อนผ่าน QA จริง) และตอบสั้น ๆ ในแชทพร้อมยืนยัน path ของไฟล์รายงานครับ

---

## 8. QA Review Findings — Fix Round 1 (Must Fix Before DONE)

ผลการตรวจ QA รอบที่ 1: automated checks ผ่านครบ (Web 52/52 tests + typecheck + build, Worker 17/17 tests, Go vet & unit tests, ไม่มี dependency ใหม่, อยู่ในขอบเขตไฟล์ที่อนุญาต) แต่พบ **3 P0 bugs และ 2 P1 issues** จากการตรวจโค้ดจริงที่ต้องแก้ไขก่อนปิดสถานะ `DONE`:

### `QA-BUG-1` [P0 — Regression: `ExtensionBanner` ถูกลบออกจาก `ProductInputScreen.tsx`]
- **ไฟล์:** `web/src/features/product_input/ProductInputScreen.tsx`
- **สาเหตุ:** หลัง rewrite หน้า `ProductInputScreen.tsx` ใน `TASK-004` ไม่มีการ import หรือ render `<ExtensionBanner />` (จาก `TASK-002`) ทำให้ผู้ใช้ที่ยังไม่มี Chrome Extension ไม่เห็นคำแนะนำการติดตั้งบนหน้า `/create`
- **วิธีแก้:** Re-import `ExtensionBanner` จาก `./ExtensionBanner` และ render `<ExtensionBanner />` ด้านบนภายใน `<div className="app-content">`

### `QA-BUG-2` [P0 — `characterImageUrl` ไม่เคยถูกส่งเข้า `CreativePreviewContext` → ไม่ถูกส่งไป R2V]
- **ไฟล์:** `web/src/features/creative_preview/CreativePreviewContext.tsx`, `web/src/features/product_input/ProductInputScreen.tsx`
- **สาเหตุ:** `CreativePreviewContext` กำหนด `characterImageUrl: null` แต่ไม่มี setter หรือ parameter ใน `beginPreview` เพื่ออัปเดตค่า และ `ProductInputScreen.submit()` ไม่เคยส่ง `current.characterImageUrl` เข้าไป ส่งผลให้ `preview.characterImageUrl` ใน `GenerationProgressScreen.tsx` เป็น `null` ตลอดเวลา
- **วิธีแก้:**
  1. ปรับ signature ใน `CreativePreviewContext.tsx` เป็น `beginPreview(referenceImages: string[], characterImageUrl?: string | null)` และบันทึก `characterImageUrl: characterImageUrl ?? null` ลง state
  2. ใน `ProductInputScreen.tsx` (`submit()`) ให้คำนวณ `chosenImages` จาก `current` (`stateRef.current`) ครั้งเดียว แล้วเรียก `preview.beginPreview(chosenImages, current.characterMode === 'upload' ? current.characterImageUrl : null)` (และใช้ `chosenImages` ตัวเดียวกันส่งเข้า `generatePreview`)

### `QA-BUG-3` [P0 — `ClientImageCropper.tsx` ส่งออกภาพขนาดเดิมที่มีขอบว่าง/ดำ แทนที่จะครอปขนาดจริง]
- **ไฟล์:** `web/src/features/product_input/components/ClientImageCropper.tsx` (`draw()`, lines 53–61)
- **สาเหตุ:** โค้ดตั้งค่า `canvas.width = image.naturalWidth; canvas.height = image.naturalHeight;` แล้วเรียก `ctx.drawImage(image, sx, sy, sw, sh, 0, 0, sw, sh)` ทำให้ภาพ JPEG ที่ export ออกมามีขอบว่าง/ดำด้านขวาและด้านล่างแทนที่จะมีขนาดเท่าส่วนที่ครอปจริง
- **วิธีแก้:** ปรับขนาด canvas ให้เท่าขนาดส่วนที่ครอปก่อนวาด:
  ```ts
  const outW = Math.max(1, Math.round(sw));
  const outH = Math.max(1, Math.round(sh));
  canvas.width = outW;
  canvas.height = outH;
  ctx.clearRect(0, 0, outW, outH);
  ctx.drawImage(image, sx, sy, sw, sh, 0, 0, outW, outH);
  ```

### `QA-BUG-4` [P1 — `isRunTerminal` ขาดสถานะ `'reconciliation_required'` → Auto-poll วนไม่หยุด]
- **ไฟล์:** `web/src/features/generation/generationHelpers.ts`, `web/src/features/generation/generationHelpers.test.ts`
- **สาเหตุ:** `TERMINAL_RUN_STATUSES` มีเฉพาะ `'succeeded'`, `'failed'`, `'cancelled'` แต่ขาด `'reconciliation_required'` (อ้างอิง `backend/internal/domain/generation.go`) ทำให้ `GenerationProgressScreen` อาจ poll ไม่หยุดเมื่อ run เข้าสู่สถานะดังกล่าว
- **วิธีแก้:** เพิ่ม `'reconciliation_required'` ใน `TERMINAL_RUN_STATUSES` และเพิ่ม unit test ยืนยัน `isRunTerminal('reconciliation_required') === true`

### `QA-BUG-5` [P1 — Minor UX & Link Hygiene]
- **ไฟล์ `web/src/features/product_input/components/ShopeeSyncCard.tsx` (line 128):** เปลี่ยน `<Icon name="eye" />` บนปุ่ม toggle เลือกรูปตอนที่ยังไม่ได้เลือก ให้เป็น `+` (เช่น `<span aria-hidden="true">+</span>`) เพื่อไม่ให้ซ้ำกับไอคอน `eye` ของปุ่มเปิด Lightbox ที่อยู่ข้าง ๆ
- **ไฟล์ `web/src/features/product_input/components/CharacterPicker.tsx` (line 146):** เปลี่ยน `<a href="/characters">` เป็น `<Link to="/characters">` จาก `react-router-dom` (ป้องกันการ reload ทั้งหน้าแล้วล้าง Context) และใส่ `stopPropagation()` บน interactive controls ที่ซ้อนอยู่ภายใน `.character-option`

### การตรวจสอบและส่งรายงาน Fix Round 1
```bash
cd web && npm test && npm run typecheck && npm run build
```
หลังแก้ครบและรันผ่านแล้ว ให้เพิ่มหัวข้อ **Fix Round 1** ใน **`docs/handoffs/reports/TASK-004-report.md`** พร้อมผลรันจริงและคงสถานะ `READY_FOR_TEST`ครับ

---

## 9. QA Sign-Off (`DONE`)

- **วันที่ปิดงาน:** 2026-12-25
- **ผู้ตรวจรับ:** Antigravity (SA / QA)
- **ผลการตรวจ Fix Round 1:** ยืนยันจากโค้ดจริงว่า `QA-BUG-1`..`QA-BUG-5` ถูกแก้ครบถ้วน
  - `QA-BUG-1`: `<ExtensionBanner />` กลับมา render ด้านบนใน `ProductInputScreen.tsx`
  - `QA-BUG-2`: `beginPreview(chosenImages, characterImageUrl)` ส่งค่าจาก `ProductInputScreen` เข้า `CreativePreviewContext` และคงค่าจนถึง R2V submit
  - `QA-BUG-3`: `ClientImageCropper.tsx` ตั้งขนาด `canvas` เป็น `outW × outH` ก่อน `drawImage` ไม่มีขอบว่าง/ดำ
  - `QA-BUG-4`: `TERMINAL_RUN_STATUSES` ใน `generationHelpers.ts` รวม `'reconciliation_required'` แล้ว พร้อม unit test
  - `QA-BUG-5`: `ShopeeSyncCard.tsx` ใช้ `+` แทนไอคอน `eye` ซ้ำ และ `CharacterPicker.tsx` เปลี่ยนเป็น `<Link to="/characters">` พร้อม `stopPropagation()`
- **ผลรันตรวจสอบซ้ำโดย QA:**
  - `cd web && npm test` → **52/52 PASS** (8 files)
  - `cd web && npm run typecheck && npm run build` → **PASS** (711ms)
  - `node --test worker/test/*.test.mjs` → **17/17 PASS**
  - `git diff --stat web/package.json web/package-lock.json backend/go.mod` → ว่าง (0 new deps)
  - อยู่ในขอบเขต `Allowed Files / Scope` ครบถ้วน

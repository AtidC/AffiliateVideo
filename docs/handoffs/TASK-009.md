# TASK-009 — `/create` UX Polish: Remove Cropper, Image-Click Lightbox, Deferred Upload on Submit, Hide `9:16` Format UI & Reorder Character Card

> **Status:** `DONE` *(QA Passed หลัง Fix Round 1 วันที่ 2026-12-25 — Web 71/71 tests + typecheck + build ผ่านครบ, แก้ครบ QA-BUG-1..2)*  
> **Assigned To:** GitHub Copilot (DeepSeek / GLM via Deploy.com in VS Code)  
> **Issued By:** Antigravity (PM / SA / UX-UI / QA)  
> **Depends On:** `TASK-008` (`DONE`)

---

## 1. Objective

ปรับปรุงหน้า `/create` (`ProductInputScreen`, `ShopeeSyncCard`, `CharacterPicker`) ให้ตรงตาม UX ล่าสุดทั้ง 6 ข้อของ Product Owner:

1. เอา feature crop ภาพออกจากหน้า `/create` (ลบ `ClientImageCropper.tsx`)
2. คลิกที่รูปสินค้า = เปิดดูรูปเต็มจอ (Lightbox) โดยตรง
3. ไม่มีปุ่มดูรูปเต็มจอ (ไอคอน `eye`) แยกบนรูปสินค้า
4. การ browse เลือกรูปเพิ่มเติม (ทั้งรูปสินค้าและรูปใบหน้าบน `/create`) แสดงตัวอย่างไฟล์ใน UI เฉย ๆ **ยังไม่ upload ขึ้น server จริง** — จะอัปโหลดจริงผ่าน Presigned URL **เมื่อกด Submit เท่านั้น** (เฉพาะไฟล์ที่ถูกเลือก)
5. บังคับรูปแบบวิดีโอเป็น `9:16` แนวตั้งไว้ภายในระบบ — ไม่ต้องแสดงป้าย/แถว `รูปแบบวิดีโอ 9:16` บน UI หน้า `/create`
6. ย้าย card **`ตัวละครในวิดีโอ (Character)`** ให้อยู่ **เหนือ** card **`คำแนะนำเพิ่มเติมให้ AI`**

---

## 2. Mandatory Context to Read First

- `AGENTS.md`
- `docs/02-ux-ui-spec.md` (§4.1 Product Input `/create`)
- `docs/handoffs/TASK-009.md` (ใบสั่งงานนี้)

---

## 3. Allowed Files / Scope (Strict Boundary — `web/` only + report)

อนุญาตให้แก้ไข/สร้าง/ลบได้ **เฉพาะไฟล์ต่อไปนี้เท่านั้น**:

- `web/src/features/product_input/components/ClientImageCropper.tsx` *(ลบออก)*
- `web/src/features/product_input/components/ShopeeSyncCard.tsx`
- `web/src/features/product_input/components/CharacterPicker.tsx`
- `web/src/features/product_input/ProductInputScreen.tsx`
- `web/src/features/product_input/productInputRules.ts`
- `web/src/features/product_input/productInputRules.test.ts`
- `web/src/styles/product-flow.css`
- `docs/handoffs/reports/TASK-009-report.md` *(สร้างใหม่)*

**Explicit Out of Scope (ห้ามแตะใน Task นี้):**
- **ห้ามเพิ่ม npm หรือ Go dependency ใหม่** (`web/package.json`, `backend/go.mod` ต้องไม่เปลี่ยน)
- **ห้ามแก้** `backend/`, `worker/`, `extension/`, `app/`, `CharacterLibraryScreen.tsx` หรือหน้าจออื่นนอก `/create`

---

## 4. Critical Pitfalls to Avoid

1. **ห้ามลบ `.cropper-overlay`, `.cropper-card`, `.cropper-error` ใน `web/src/styles/product-flow.css`!**
   - ทั้ง 3 คลาสนี้ถูกใช้ซ้ำใน `GenerationProgressScreen.tsx` (modal ยืนยัน Retry Scene), `CharacterLibraryScreen.tsx` (modal เพิ่มตัวละคร) และ error state ของ `ShopeeSyncCard.tsx`
   - ลบได้เฉพาะคลาสที่ไม่มีใครใช้แล้ว: `.cropper-canvas`, `.cropper-controls`, `.cropper-presets`, `.sync-tile__actions`, `.sync-tile__action`
2. **คง `<ExtensionBanner />`** render ด้านบนใน `ProductInputScreen.tsx`
3. **React Rules of Hooks:** ประกาศ hooks ทั้งหมดก่อน conditional early `return`
4. **ห้ามส่ง `blob:` URL เข้า Backend เด็ดขาด** (`createProject`, `beginPreview`, `generatePreview`)
5. **Cleanup `blob:` URLs:** เรียก `URL.revokeObjectURL(...)` เสมอเมื่อเปลี่ยนรูป, ซิงก์สินค้า Shopee ใหม่, หรือ unmount component

---

## 5. Implementation Requirements

### 5.1 Remove Cropper from `/create`
- ลบไฟล์ `web/src/features/product_input/components/ClientImageCropper.tsx`
- ใน `ShopeeSyncCard.tsx`:
  - ลบ import `ClientImageCropper`, state `cropperTarget`, prop `onImageReplaced` และทุก handler/ปุ่ม crop
  - ปรับ micro-tip เป็นข้อความคลีน ๆ ไม่มีเรื่องครอป เช่น:
    `"💡 เลือกรูปที่เห็นตัวสินค้าชัด ไม่มีกรอบส้ม/ป้ายลดราคาบัง — แตะที่รูปเพื่อดูเต็มจอ"`
  - อัปเดตการเรียก `<ShopeeSyncCard />` ใน `ProductInputScreen.tsx` (ลบ `onImageReplaced`)

### 5.2 Click Image = Fullscreen Lightbox, No Eye Button
- ใน `ShopeeSyncCard.tsx`:
  - ลบ `<div className="sync-tile__actions">...</div>` (ทั้งปุ่ม `eye` และปุ่ม `scissors`) ออกทั้งหมด
  - ทำให้การคลิกที่รูปสินค้า (ใช้ `<button>` หรือ `<img>` ที่รองรับ keyboard `Enter`/`Space` + `cursor: pointer`) เรียก `onOpenLightbox(index)`
  - ปุ่มเลือก/ยกเลิกมุมขวาบน (`sync-tile__select`): ใส่ `e.stopPropagation()` เพื่อไม่ให้การติ๊กเลือกรูปไปเปิด Lightbox

### 5.3 Deferred Upload on Submit (Local Preview Only on Browse)
- **รูปสินค้าเพิ่มเติม (`ShopeeSyncCard.tsx` + `ProductInputScreen.tsx`):**
  - ใน `ShopeeSyncCard.tsx`: ลบ `uploadImageViaPresignedUrl` และ state `uploading` / `uploadError`
  - เปลี่ยน prop เป็น `onFilesSelected: (files: File[]) => void` (รับ `File[]` จาก `<input type="file" multiple>`) และแก้ข้อความปุ่มเป็น `+ เพิ่มรูปจากเครื่อง`
  - ใน `ProductInputScreen.tsx`:
    - สร้าง preview URL ด้วย `URL.createObjectURL(file)`, เก็บ `Map<string, File>` (ใน `useRef`) สำหรับไฟล์ที่ยังไม่ถูกอัปโหลด และ `Map<string, string>` (`blobUrl -> publicUrl`) สำหรับ cache ไฟล์ที่อัปโหลดสำเร็จแล้ว (กันอัปโหลดซ้ำถ้าผู้ใช้กด retry submit)
    - เพิ่ม `previewUrl` เข้า `product.images` และติ๊กเลือกอัตโนมัติถ้ายังไม่ครบ 49 รูป
    - (Optional UX) แสดงป้ายเล็ก ๆ `"รออัปโหลด"` บนรูปที่เป็น `blob:` URL ที่ยังไม่ได้อัปโหลดจริง
    - Revoke `blob:` URLs ทั้งหมดเมื่อมี Shopee snapshot ใหม่เข้ามาแทนที่ หรือเมื่อ unmount
- **รูปใบหน้าตัวละคร (`CharacterPicker.tsx` + `ProductInputScreen.tsx`):**
  - ใน `CharacterPicker.tsx`: ลบ `uploadImageViaPresignedUrl` และ state `uploading`
  - เพิ่ม optional prop `onCharacterFileSelected?: (file: File, previewUrl: string) => void`
  - เมื่อผู้ใช้ browse ไฟล์รูปใบหน้าในโหมด `upload`: สร้าง `URL.createObjectURL(file)` → แสดงตัวอย่างทันทีใน UI และเรียก `onCharacterFileSelected(file, previewUrl)` (ไม่ยิง API upload ทันที)
  - ใน `ProductInputScreen.tsx`: เก็บ `characterFileRef` (พร้อม revoke blob URL เดิมเมื่อเปลี่ยนรูป, เปลี่ยนโหมดออกจาก `upload`, หรือ unmount)
- **ตอนกด Submit (`submit()` ใน `ProductInputScreen.tsx`):**
  1. ตรวจ `validateProductInputSubmission` ก่อน (ถ้ามี error ห้ามเริ่ม upload)
  2. อัปโหลด **เฉพาะรูปสินค้าที่ผู้ใช้เลือกไว้** (`chosenImages`) ที่ยังเป็น `blob:` URL และยังไม่อยู่ใน cache ด้วย `uploadImageViaPresignedUrl(file, file.type || 'image/jpeg')` — คงลำดับรูปเดิมครบ 100%
  3. หาก `characterMode === 'upload'` และรูปใบหน้ายังเป็นไฟล์ local (ยังไม่มี `publicUrl` ใน cache) ให้อัปโหลดผ่าน `uploadImageViaPresignedUrl(...)`
  4. หากการอัปโหลดรูปใดล้มเหลว: หยุด submit, **อยู่หน้า `/create` เดิม**, แสดง error ภาษาไทยชัดเจน และคงรูป/ตัวเลือก/brief ทั้งหมดไว้
  5. เมื่อได้ `publicUrl` ครบแล้วจึงเรียก `createProject(...)`, `preview.beginPreview(resolvedImages, resolvedCharacterImageUrl)`, `navigate('/projects/:id/preview')` และ `generatePreview(...)` — **ห้ามมี `blob:` URL หลุดออกไป**

### 5.4 Lightbox Support for `blob:` & Uploaded URLs (`productInputRules.ts`)
- เพิ่ม pure helper `resolveGalleryImageSrc(src: string): string` ใน `productInputRules.ts`:
  - ถ้า `src` ขึ้นต้นด้วย `blob:` หรือ `data:` → คืน `src` ตรง ๆ
  - ถ้า `src` เป็น `http(s)://` URL ที่ไม่ใช่ host ของ Shopee หรือไม่มี `/file/` → คืน `src` ตรง ๆ
  - กรณีอื่น (Shopee hash หรือ Shopee `/file/` URL) → คืน `shopeeImageUrl(src)`
- นำไปใช้ใน `ImageGallery` ภายใน `ProductInputScreen.tsx` เพื่อให้คลิกดูรูปจากเครื่อง (local `blob:` preview) แบบเต็มจอได้จริง
- เพิ่ม unit tests สำหรับ `resolveGalleryImageSrc` ใน `productInputRules.test.ts` (ครอบ `blob:`, `data:`, non-Shopee https URL, Shopee hash, Shopee CDN URL)

### 5.5 Hide `9:16` Video Format UI on `/create`
- ใน `ProductInputScreen.tsx`:
  - ลบ `<p>รูปแบบวิดีโอ: <span className="chip static">9:16 แนวตั้ง (Reels / TikTok / Shorts)</span></p>` ออกจาก card Brief
  - ลบแถว `<span>รูปแบบวิดีโอ</span><span>9:16 แนวตั้ง</span>` ออกจาก `.product-summary`
  - **คง `format: '9:16'` ไว้ใน payload ที่ส่งให้ `createProject(...)` และ `generatePreview(...)`**

### 5.6 Card Ordering on `/create`
- จัดลำดับในคอลัมน์หลักของ `ProductInputScreen.tsx` เป็น:
  1. `<ShopeeSyncCard ... />`
  2. `<CharacterPicker ... />` *(อยู่เหนือ card คำแนะนำเพิ่มเติมให้ AI)*
  3. `<section aria-label="คำแนะนำเพิ่มเติมให้ AI">...</section>`

---

## 6. Acceptance Criteria (Definition of Done)

- [x] ไม่มีไฟล์ `ClientImageCropper.tsx` และไม่มีปุ่ม/ข้อความ crop ภาพบนหน้า `/create`
- [x] คลิกที่รูปสินค้าเปิด Lightbox เต็มจอได้โดยตรง (รวมรูป local `blob:`) และไม่มีปุ่ม `eye` แยก
- [x] คลิกปุ่ม `✓` / `+` เลือกรูปสินค้าไม่เปิด Lightbox
- [x] การ browse รูปสินค้าเพิ่มเติมและรูปใบหน้าแสดง preview ใน UI ทันทีโดย **ไม่เรียก `/v1/uploads/image` จนกว่าจะกด Submit**
- [x] กด Submit แล้วอัปโหลดเฉพาะไฟล์ที่ถูกเลือก (และ cache กันอัปโหลดซ้ำเมื่อ retry), ไม่มี `blob:` URL หลุดเข้า `createProject` / `beginPreview` / `generatePreview`
- [x] ไม่มีข้อความหรือแถว `รูปแบบวิดีโอ 9:16` บน UI หน้า `/create` (แต่ยังส่ง `format: '9:16'` ภายในระบบ)
- [x] Card `ตัวละครในวิดีโอ (Character)` อยู่เหนือ card `คำแนะนำเพิ่มเติมให้ AI`
- [x] คลาส `.cropper-overlay`, `.cropper-card`, `.cropper-error` ยังอยู่ครบใน `product-flow.css` (ไม่กระทบ `GenerationProgressScreen` / `CharacterLibraryScreen`)
- [x] Unit tests ใหม่สำหรับ `resolveGalleryImageSrc` ผ่านครบ
- [x] `cd web && npm test && npm run typecheck && npm run build` ผ่าน 100%
- [x] ไม่มี npm/Go dependency ใหม่ (`web/package.json`, `backend/go.mod` ไม่เปลี่ยน)
- [x] ไม่มีไฟล์นอกรายการ `Allowed Files / Scope` ถูกแก้ไข

---

## 7. Required Verification Commands

```bash
cd web && npm test && npm run typecheck && npm run build
git status -s
git diff --stat web/package.json backend/go.mod
```

---

## 8. Handoff Report (Write to Repo)

เขียนรายงานฉบับเต็มลงไฟล์ **`docs/handoffs/reports/TASK-009-report.md`** (ใช้สถานะ `READY_FOR_TEST` หรือ `BLOCKED` — ห้ามใช้คำว่า "เสร็จแล้ว" ก่อนผ่าน QA จริง) และตอบสั้น ๆ ในแชทพร้อมยืนยัน path ของไฟล์รายงานครับ

---

## 9. QA Review Findings — Fix Round 1 (Must Fix Before DONE)

ผลการตรวจ QA รอบที่ 1: automated checks ผ่านครบ (Web 71/71 tests + typecheck + build, ไม่มี dependency ใหม่, ลบ `ClientImageCropper.tsx` เรียบร้อย และคง `.cropper-overlay`/`.cropper-card`/`.cropper-error` ครบ) แต่พบ **2 P1 bugs** ใน `ProductInputScreen.tsx` ที่ต้องแก้ก่อนปิด `DONE`:

### `QA-BUG-1` [P1 — คลิก card โหมดตัวละครเดิมซ้ำทำให้รูปใบหน้าหาย + เงื่อนไข `revokeCharacterBlob` กลับด้าน]
- **file:** `web/src/features/product_input/ProductInputScreen.tsx` (`CharacterPicker` `onModeChange`)
- **สาเหตุ:**
  1. เมื่อ user อยู่ในโหมด `'upload'` (หรือ `'saved'`) แล้วคลิกพื้นที่ใน card เดิมอีกครั้ง `onModeChange` จะ reset `characterImageUrl: null` และ `selectedCharacterId: null` ทำให้รูปที่เลือกไว้หายทันที
  2. เงื่อนไข `if (state.characterMode !== 'upload') revokeCharacterBlob();` กลับด้าน — ตอนสลับออกจาก `'upload'` ค่า `state.characterMode` ยังเป็น `'upload'` จึงไม่เคย revoke `blob:` URL ของรูปใบหน้า
- **วิธีแก้:**
  ```tsx
  onModeChange={(mode) => {
    if (mode === state.characterMode) return;
    if (mode !== 'upload') revokeCharacterBlob();
    setState((prev) => ({
      ...prev,
      characterMode: mode,
      selectedCharacterId: null,
      characterImageUrl: null,
    }));
  }}
  ```

### `QA-BUG-2` [P1 — Side effect (`URL.createObjectURL`) อยู่ใน React `setState` updater + `uploadedUrlsRef` ไม่ถูก clear]
- **file:** `web/src/features/product_input/ProductInputScreen.tsx` (`handleFilesSelected`, `revokePendingBlobs`, `revokeCharacterBlob`), `web/src/styles/product-flow.css`
- **สาเหตุ:**
  1. `handleFilesSelected` เรียก `URL.createObjectURL(file)` และ `pendingFilesRef.current.set(...)` ภายใน `setState((prev) => ...)` ซึ่งใน React `StrictMode` updater จะถูกเรียก 2 รอบ ทำให้สร้าง `blob:` URL ซ้ำและ leak memory
  2. `revokePendingBlobs()` ไม่ได้เรียก `uploadedUrlsRef.current.clear()` เมื่อ sync สินค้าใหม่
- **วิธีแก้:**
  1. ตรวจ `if (!stateRef.current.product) return;` แล้วสร้าง `blobUrl` และเก็บลง `pendingFilesRef.current` **นอก** `setState(...)` ก่อนส่ง array `newUrls` เข้า `setState`
  2. เพิ่ม `uploadedUrlsRef.current.clear()` ใน `revokePendingBlobs()` (และใน `revokeCharacterBlob()` ลบ key เดิมออกจาก `uploadedUrlsRef.current` ถ้ามี)
  3. (Minor CSS) เพิ่ม `pointer-events: none;` ให้ `.sync-tile__pending` ใน `product-flow.css` เพื่อให้คลิกตรงป้าย `"รออัปโหลด"` แล้วเปิด Lightbox ได้ด้วย

### การตรวจสอบและส่งรายงาน Fix Round 1
```bash
cd web && npm test && npm run typecheck && npm run build
```
หลังแก้ครบและรันผ่านแล้ว ให้เพิ่มหัวข้อ **Fix Round 1** ใน **`docs/handoffs/reports/TASK-009-report.md`** พร้อมผลรันจริงและคงสถานะ `READY_FOR_TEST` ครับ

---

## 10. QA Sign-Off (`DONE`)

- **วันที่ปิดงาน:** 2026-12-25
- **ผู้ตรวจรับ:** Antigravity (SA / QA)
- **ผลการตรวจ Fix Round 1:** ยืนยันจาก code จริงว่า `QA-BUG-1` และ `QA-BUG-2` ถูกแก้ครบถ้วน
  - `QA-BUG-1`: `onModeChange` ใน `ProductInputScreen.tsx` เพิ่ม `if (mode === state.characterMode) return;` และแก้เงื่อนไข revoke เป็น `if (state.characterMode === 'upload') revokeCharacterBlob();`
  - `QA-BUG-2`: `handleFilesSelected` ย้าย `URL.createObjectURL` และ `pendingFilesRef.current.set(...)` ออกนอก `setState` updater, `revokePendingBlobs()` clear `uploadedUrlsRef`, `revokeCharacterBlob()` ลบ key เดิมออกจาก `uploadedUrlsRef`, และเพิ่ม `pointer-events: none;` ให้ `.sync-tile__pending` ใน `product-flow.css`
- **ผลรันตรวจสอบซ้ำโดย QA:**
  - `cd web && npm test` → **71/71 PASS** (10 files)
  - `cd web && npm run typecheck && npm run build` → **PASS** (579ms)
  - `git diff --stat web/package.json web/package-lock.json backend/go.mod` → ว่าง (0 new deps)

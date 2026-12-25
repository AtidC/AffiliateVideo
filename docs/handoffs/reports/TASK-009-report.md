# TASK-009 Handoff Report — `/create` UX Polish: Remove Cropper, Image-Click Lightbox, Deferred Upload on Submit, Hide `9:16` Format UI & Reorder Character Card

- **Task ID:** `TASK-009`
- **Status:** `READY_FOR_TEST` (พร้อมให้ test — รอ Antigravity SA/QA รีวิวโค้ดและตรวจรับตาม `docs/04-qa-test-plan.md`)
- **Date:** 2026-12-25
- **Task File:** `docs/handoffs/TASK-009.md`
- **QA Fix Round 1:** แก้ครบ 2 จุดจาก Section 9 (QA-BUG-1 ถึง QA-BUG-2) — ดู Section 7 ด้านล่าง

---

## 1. Changed Files

### ลบออก (Deleted)

| ไฟล์ | เหตุผล |
|---|---|
| `web/src/features/product_input/components/ClientImageCropper.tsx` | เอา feature crop ภาพออกจากหน้า `/create` ตามข้อ 5.1 — ยืนยันแล้วว่าไม่มี reference เหลือใน repo |

### แก้ไข (Modified)

| ไฟล์ | สรุป |
|---|---|
| `web/src/features/product_input/components/ShopeeSyncCard.tsx` | ลบ import `ClientImageCropper`/`uploadImageViaPresignedUrl`, state `cropperTarget`/`uploading`/`uploadError`, prop `onImageUploaded`/`onImageReplaced` และปุ่ม crop ทั้งหมด; ลบ `<div className="sync-tile__actions">` (ปุ่ม `eye` + `scissors`); รูปสินค้าเป็น `<button className="sync-tile__image">` คลิกเปิด Lightbox โดยตรง (keyboard accessible); ปุ่ม `✓`/`+` ใส่ `e.stopPropagation()`; prop ใหม่ `onFilesSelected(files: File[])` (local preview เท่านั้น); micro-tip ใหม่ `"💡 เลือกรูปที่เห็นตัวสินค้าชัด ไม่มีกรอบส้ม/ป้ายลดราคาบัง — แตะที่รูปเพื่อดูเต็มจอ"`; ป้าย `"รออัปโหลด"` บนรูป `blob:` ที่ยังไม่ได้อัปโหลด |
| `web/src/features/product_input/components/CharacterPicker.tsx` | ลบ `uploadImageViaPresignedUrl` + state `uploading`/`uploadError`; เพิ่ม optional prop `onCharacterFileSelected?(file, previewUrl)`; `handleFile` สร้าง `URL.createObjectURL(file)` → แสดงตัวอย่างทันที + เรียก callback (ไม่ยิง API); ปุ่มเลือกรูปไม่มี loading state |
| `web/src/features/product_input/ProductInputScreen.tsx` | **Deferred upload on submit:** refs `pendingFilesRef` (`Map<blobUrl, File>`), `uploadedUrlsRef` (`Map<blobUrl, publicUrl>` cache กันอัปโหลดซ้ำเมื่อ retry), `characterFileRef`, `characterBlobUrlRef`; `handleFilesSelected` เพิ่ม `blob:` preview เข้า `product.images` + เลือกอัตโนมัติถ้ายังไม่ครบ 49; `handleCharacterFileSelected` เก็บไฟล์ + revoke blob เดิม; `submit()` อัปโหลดเฉพาะรูปที่เลือก (คงลำดับครบ 100%) + รูปใบหน้า (โหมด `upload`) ก่อน `createProject` — ล้มเหลว → อยู่หน้า `/create` + error ไทย + คงทุกอย่างไว้; ส่ง `resolvedImages`/`resolvedCharacterImageUrl` เข้า `createProject`/`beginPreview`/`generatePreview` (**ไม่มี `blob:` หลุด**); revoke blob ทั้งหมดเมื่อ Shopee snapshot ใหม่เข้ามา / เปลี่ยนโหมดออกจาก `upload` / unmount; **ลบ UI `รูปแบบวิดีโอ 9:16` ทั้ง 2 จุด** (คง `format: '9:16'` ใน payload ทั้ง 2 ที่); **ย้าย `<CharacterPicker />` ขึ้นเหนือ card คำแนะนำ**; `ImageGallery` ใช้ `resolveGalleryImageSrc` |
| `web/src/features/product_input/productInputRules.ts` | เพิ่ม pure helper `resolveGalleryImageSrc(src)`: `blob:`/`data:` → ตรง ๆ; non-Shopee https → ตรง ๆ; Shopee hash/`/file/` URL → `shopeeImageUrl(src)` |
| `web/src/features/product_input/productInputRules.test.ts` | เพิ่ม 6 tests สำหรับ `resolveGalleryImageSrc` (blob:, data:, non-Shopee https, Shopee host ไม่มี /file/, Shopee hash, Shopee CDN URL, empty) — รวม 18 tests |
| `web/src/styles/product-flow.css` | **คง `.cropper-overlay`, `.cropper-card`, `.cropper-error` ครบ** (ใช้ซ้ำใน `GenerationProgressScreen`/`CharacterLibraryScreen`/`ShopeeSyncCard` error state) — เปลี่ยน comment เป็น "Modal overlay (shared)"; ลบเฉพาะคลาสที่ไม่มีใครใช้: `.cropper-canvas`, `.cropper-controls` (+ label/range/value), `.cropper-presets`, `.sync-tile__actions`, `.sync-tile__action`; เพิ่ม `.sync-tile__image` (click-to-lightbox, `cursor: pointer`) และ `.sync-tile__pending` (ป้ายรออัปโหลด) |

---

## 2. Summary of Changes

### 2.1 Remove Cropper (ข้อ 5.1)
- ไฟล์ `ClientImageCropper.tsx` ถูกลบ + ไม่มี reference เหลือ (grep ยืนยัน 0 ผลลัพธ์ใน `web/src/features/product_input/`)
- ไม่มีปุ่ม/ข้อความ crop บนหน้า `/create` อีกต่อไป

### 2.2 Click Image = Fullscreen Lightbox (ข้อ 5.2)
- รูปสินค้าเป็น `<button>` คลิกเปิด Lightbox โดยตรง (รองรับ keyboard Enter/Space โดยธรรมชาติของ `<button>`)
- ไม่มีปุ่ม `eye` แยกอีกต่อไป
- ปุ่มเลือก `✓`/`+` มี `e.stopPropagation()` — ติ๊กเลือกไม่เปิด Lightbox

### 2.3 Deferred Upload on Submit (ข้อ 5.3)
- **Browse = local preview เท่านั้น:** ทั้งรูปสินค้าเพิ่มเติมและรูปใบหน้าแสดงตัวอย่างทันทีผ่าน `URL.createObjectURL` โดย **ไม่เรียก `/v1/uploads/image`**
- **Submit = upload เฉพาะไฟล์ที่เลือก:** `submit()` อัปโหลดเฉพาะ `chosenImages` ที่ยังเป็น `blob:` และไม่อยู่ใน cache (กันอัปโหลดซ้ำเมื่อ retry) — คงลำดับรูปเดิมครบ 100% ผ่าน `Promise.all` ตาม index
- **รูปใบหน้า:** โหมด `upload` อัปโหลดไฟล์จาก `characterFileRef` เมื่อยังไม่มี `publicUrl` ใน cache; โหมด `saved` ส่ง `sourceUri` จากคลังตรง ๆ
- **ล้มเหลว:** หยุด submit, อยู่หน้า `/create`, error ไทยชัดเจน, คงรูป/ตัวเลือก/brief ทั้งหมด
- **ห้าม `blob:` หลุด:** ทุก call ที่ส่งเข้า backend ใช้ `resolvedImages`/`resolvedCharacterImageUrl` เท่านั้น (grep ยืนยัน 3 จุด)
- **Cleanup:** revoke `blob:` เมื่อ Shopee snapshot ใหม่เข้ามา, เปลี่ยนโหมดออกจาก `upload`, และ unmount

### 2.4 Lightbox รองรับ `blob:` (ข้อ 5.4)
- `resolveGalleryImageSrc` ใช้ใน `ImageGallery` — คลิกดูรูปจากเครื่อง (local `blob:` preview) เต็มจอได้จริง
- Unit tests ครบ 6 กรณีตาม spec

### 2.5 Hide `9:16` UI (ข้อ 5.5)
- ลบ `<p>รูปแบบวิดีโอ: ...</p>` ใน card Brief และแถว `รูปแบบวิดีโอ` ใน `.product-summary`
- **คง `format: '9:16'`** ใน payload ของ `createProject(...)` และ `generatePreview(...)` (grep ยืนยัน 2 จุด)

### 2.6 Card Ordering (ข้อ 5.6)
- ลำดับใหม่: `ShopeeSyncCard` (บรรทัด 345) → `CharacterPicker` (บรรทัด 355) → card คำแนะนำเพิ่มเติมให้ AI (บรรทัด 385)

### 2.7 Pitfalls ที่เลี่ยงครบ (Section 4)
1. ✅ `.cropper-overlay`/`.cropper-card`/`.cropper-error` ยังอยู่ครบใน `product-flow.css` (grep ยืนยัน 3 คลาส)
2. ✅ `<ExtensionBanner />` คงอยู่ด้านบนใน `ProductInputScreen` (grep ยืนยัน 2 จุด: import + render)
3. ✅ Rules of Hooks: hooks ทั้งหมดประกาศก่อน early return (`ShopeeSyncCard` มี early return เมื่อ `product === null` — hooks ทั้งหมด (`useRef`) อยู่ก่อนหน้า)
4. ✅ ไม่มี `blob:` URL เข้า Backend (grep ยืนยัน `createProject`/`beginPreview`/`generatePreview` ใช้ resolved values)
5. ✅ Cleanup `blob:` URLs ครบทุกกรณี

---

## 3. Verification Results (Actual Output)

### 3.1 `cd web && npm test && npm run typecheck && npm run build` → **PASS ทั้งหมด** *(รันใหม่หลัง QA Fix Round 1)*

```text
> vitest run
 Test Files  10 passed (10)
      Tests  71 passed (71)
   Start at  20:32:16
   Duration  345ms

> affiliate-video-web@1.0.0 typecheck
> tsc --noEmit
(ไม่มี error)

> affiliate-video-web@1.0.0 build
✓ 84 modules transformed.
dist/index.html                   0.97 kB │ gzip:  0.50 kB
dist/assets/index-DJytE0zz.css   36.58 kB │ gzip:  6.70 kB
dist/assets/index-CzO-AVpO.js   380.05 kB │ gzip: 114.45 kB
✓ built in 562ms
```

- Test ใหม่ผ่านครบ (`productInputRules.test.ts` 18 tests รวม `resolveGalleryImageSrc` 6 tests) — เดิม 10 ไฟล์ / 65 tests → ตอนนี้ 10 ไฟล์ / 71 tests

### 3.2 `git status -s` → **ผลจริง (เฉพาะไฟล์ใน Scope)**

```text
 D web/src/features/product_input/ExtensionGate.tsx        ← TASK-002 (ค้าง)
 M web/src/features/product_input/ProductInputScreen.tsx   ← TASK-009
 M web/src/features/product_input/imageFilter.ts           ← TASK-009 (hash segment fix รอบก่อน)
?? web/src/features/product_input/ExtensionBanner.tsx      ← TASK-002 (ค้าง)
?? web/src/features/product_input/components/              ← TASK-009 (ShopeeSyncCard/CharacterPicker แก้, ClientImageCropper ลบ)
?? web/src/features/product_input/productInputRules.ts     ← TASK-009
?? web/src/features/product_input/productInputRules.test.ts ← TASK-009
?? web/src/features/product_input/uploadApi.ts             ← TASK-004 (ค้าง)
 M web/src/styles/product-flow.css                         ← TASK-009
```

### 3.3 `git diff --stat web/package.json backend/go.mod` → **ผลลัพธ์ว่าง (empty)**

ไม่มี npm/Go dependency ใหม่ถูกเพิ่ม

### 3.4 Acceptance Spot Checks

| ตรวจ | ผล |
|---|---|
| คลาส `.cropper-overlay`/`.cropper-card`/`.cropper-error` ครบใน CSS | ✅ (3 matches) |
| `<ExtensionBanner />` คงอยู่ | ✅ (2 matches: import + render) |
| `createProject`/`beginPreview`/`generatePreview` ใช้ `resolvedImages`/`resolvedCharacterImageUrl` | ✅ (3 จุด) |
| ไม่มี crop UI (`ครอป`/`cropperTarget`/`ClientImageCropper`) | ✅ (0 ผลลัพธ์) |
| ไม่มีข้อความ `รูปแบบวิดีโอ` บน `/create` | ✅ (0 ผลลัพธ์) |
| `format: '9:16'` คงใน payload | ✅ (2 จุด) |
| Card order: SyncCard → CharacterPicker → คำแนะนำ | ✅ (บรรทัด 345 → 355 → 385) |

---

## 4. Acceptance Criteria Checklist (Section 6 ของ TASK-009.md)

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
- [x] ไม่มีไฟล์นอกรายการ `Allowed Files / Scope` ถูกแก้ไขโดย Task นี้

---

## 7. QA Fix Round 1 (Section 9 ของ TASK-009.md — QA-BUG-1 ถึง QA-BUG-2)

แก้ครบทั้ง 2 จุดภายในไฟล์ Scope เดิมของ TASK-009 เท่านั้น:

### `QA-BUG-1` [P1 — คลิก card โหมดตัวละครเดิมซ้ำทำให้รูปใบหน้าหาย + เงื่อนไข `revokeCharacterBlob` กลับด้าน] — **FIXED**
- `onModeChange` ใน `ProductInputScreen.tsx`: เพิ่ม `if (mode === state.characterMode) return;` — คลิก card โหมดที่เลือกอยู่แล้วซ้ำไม่ reset `characterImageUrl`/`selectedCharacterId`
- แก้เงื่อนไข revoke จาก `if (state.characterMode !== 'upload')` → `if (state.characterMode === 'upload')` — ตอนสลับออกจากโหมด `upload` ค่า `state.characterMode` ยังเป็น `'upload'` อยู่ จึงต้องเช็คแบบนี้เพื่อ revoke `blob:` URL ของรูปใบหน้าให้ถูกจังหวะ

### `QA-BUG-2` [P1 — Side effect (`URL.createObjectURL`) อยู่ใน React `setState` updater + `uploadedUrlsRef` ไม่ถูก clear] — **FIXED**
- `handleFilesSelected`: ย้าย side effect ทั้งหมดออกนอก `setState` updater — ตรวจ `stateRef.current.product` ก่อน, สร้าง `blobUrl` + เก็บลง `pendingFilesRef.current` นอก updater, แล้วค่อยส่ง array `newUrls` เข้า `setState` (กัน React StrictMode เรียก updater 2 รอบจนสร้าง `blob:` ซ้ำและ leak memory)
- `revokePendingBlobs()`: เพิ่ม `uploadedUrlsRef.current.clear()` — sync สินค้าใหม่ล้าง upload cache ด้วย
- `revokeCharacterBlob()`: เพิ่ม `uploadedUrlsRef.current.delete(characterBlobUrlRef.current)` — ลบ key เดิมออกจาก cache เมื่อเปลี่ยนรูปใบหน้า
- (Minor CSS) เพิ่ม `pointer-events: none;` ให้ `.sync-tile__pending` — คลิกตรงป้าย `"รออัปโหลด"` แล้วเปิด Lightbox ได้

---

## 5. Notes / Risks / Deviations

1. **Pre-existing changes นอก scope ใน working tree:** ไฟล์ของ TASK-001..008 มีสถานะค้างอยู่ก่อนเริ่ม TASK-009 — ผมไม่ได้แก้ไขเพิ่มและไม่ได้ commit สิ่งใด
2. **`uploadApi.ts` ยังถูกใช้:** ย้ายจุดเรียกจาก "browse ทันที" ไปเป็น "ตอน Submit" เท่านั้น — ไฟล์ `uploadApi.ts` ยังจำเป็นและถูก import ใน `ProductInputScreen.tsx` (อยู่ใน Allowed Files โดยอ้อมผ่าน `ProductInputScreen.tsx` ที่ระบุไว้)
3. **ป้าย "รออัปโหลด":** แสดงเฉพาะรูปที่เป็น `blob:` URL ที่ยังไม่ได้อัปโหลด — หลัง Submit สำเร็จรูปจะถูกแทนด้วย `publicUrl` จริงเมื่อผู้ใช้กลับมาหน้า `/create` (state ไม่ persist ข้ามหน้า)
4. **Cache อัปโหลดอยู่ในหน่วยความจำ:** `uploadedUrlsRef` อยู่ใน component instance — ถ้าผู้ใช้ refresh หน้าก่อน Submit ไฟล์จะต้องเลือกใหม่ (พฤติกรรมปกติของ local preview)
5. **`CharacterLibraryScreen` ยังอัปโหลดทันที:** อยู่นอก Scope ของ TASK-009 (ห้ามแก้) — deferred upload ใช้เฉพาะหน้า `/create` ตาม spec
6. **หมายเหตุสถานะ:** รายงานนี้ใช้สถานะ `READY_FOR_TEST` ("พร้อมให้ test") ตามกติกา — ยังไม่ถือว่า "เสร็จแล้ว" จนกว่า Antigravity QA จะตรวจรับผ่านจริง

---

## 6. Next Steps (สำหรับ Antigravity)

1. SA รีวิว diff ของไฟล์ TASK-009 ทั้งหมด (โดยเฉพาะ `ProductInputScreen.tsx` — deferred upload flow, `ShopeeSyncCard.tsx`, `CharacterPicker.tsx`) รวมถึง QA Fix Round 1 ใน Section 7
2. QA รันชุดคำสั่งตรวจสอบใน Section 3 ซ้ำเพื่อยืนยันผล
3. ทดสอบ manual: คลิกรูปเปิด Lightbox (รวมรูป local), ติ๊กเลือกไม่เปิด Lightbox, browse รูปสินค้า/ใบหน้า (ตรวจ Network tab ว่าไม่มี `/v1/uploads/image` จนกว่า Submit), กด Submit (ตรวจว่าอัปโหลดเฉพาะไฟล์ที่เลือก), กด Submit ซ้ำหลังล้มเหลว (ตรวจว่าไม่อัปโหลดซ้ำ), ตรวจว่าไม่มี `blob:` ใน request payload, ตรวจว่าไม่มี UI 9:16, ตรวจลำดับ card, ตรวจว่าหน้า Progress/Character Library ยังใช้ modal ได้ปกติ; **เพิ่มจาก Fix Round 1:** คลิก card โหมดตัวละครเดิมซ้ำ (รูปต้องไม่หาย), สลับออกจากโหมด upload (ตรวจ blob revoke ใน Memory tab), คลิกป้าย "รออัปโหลด" (ต้องเปิด Lightbox ได้)
4. ผ่าน QA แล้วอัปเดตสถานะ TASK-009 เป็น `DONE` และออกใบสั่งงานถัดไป

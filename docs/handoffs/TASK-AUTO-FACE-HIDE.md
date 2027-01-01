# TASK-AUTO-FACE-HIDE — Client-Side Auto-Detect & Hide Model Faces on Product Reference Images

- **Status:** `READY_FOR_CODING`
- **Source of Truth:**
  - [happywan-prompt-guide.md](file:///Users/atidc/Works/App/AffiliateVideo/contracts/provider/happywan-prompt-guide.md) (Section 1.7 Auto Face Hide note)
- **Target Apps:** `web-v2/` + minor 1-line prompt update in `backend/internal/adapter/llm/playbooks.go`
- **Problem:** When a selected Shopee product reference image contains a store model's face, HappyWan often copies that model's face instead of the user's selected character reference image.
- **Verified Environment Fact (2026-12-31):**
  - Sample Shopee CDN image `https://cf.shopee.co.th/file/th-11134207-81ztc-mvsrf4umuvbabe.webp` returned **`HTTP/2 200`**, `content-type: image/webp`, and **`access-control-allow-origin: *`** with `Origin: http://localhost:8082`.
  - Therefore, face detection + Canvas processing runs **100% client-side in the browser (฿0)** — no backend image proxy needed. (Still handle CORS/network errors gracefully so a single un-fetchable image never blocks submission.)

---

## 1. Dependency (`web-v2/` only)

Install `@mediapipe/tasks-vision` inside `web-v2/`:
```bash
cd /Users/atidc/Works/App/AffiliateVideo/web-v2 && npm install @mediapipe/tasks-vision
```
- Lazy-load WASM files and the **`blaze_face_full_range`** float16 model (better than `short_range` for full-body Shopee fashion photos where faces are small) on demand inside `faceHideProcessor.ts` so the initial Vite bundle stays fast.
- Do NOT bundle `.tflite` or `.wasm` directly into the JS bundle; load from CDN at runtime (`FilesetResolver.forVisionTasks('https://cdn.jsdelivr.net/npm/@mediapipe/tasks-vision/wasm')` + `https://storage.googleapis.com/mediapipe-models/face_detector/blaze_face_full_range/float16/1/blaze_face_full_range.tflite`).
- Prefer `delegate: 'GPU'` with automatic fallback to `'CPU'` if WebGL fails.

---

## 2. New Module: `web-v2/src/features/create_project/faceHideProcessor.ts`

### Types
```ts
export type FaceHideMode = 'none' | 'crop_head' | 'blur_face' | 'original';

export interface DetectedFaceBox {
  x: number; // pixel space
  y: number;
  width: number;
  height: number;
}

export interface FaceHidePlan {
  faces: DetectedFaceBox[];
  recommendedMode: 'none' | 'crop_head' | 'blur_face';
  cropTopY: number; // used when mode === 'crop_head'
  canCropHead: boolean;
}
```

### Pure Logic (`computeFaceHidePlan`) — must be unit-tested in Vitest (no WebGL)
```ts
export function computeFaceHidePlan(
  imgWidth: number,
  imgHeight: number,
  faces: DetectedFaceBox[],
): FaceHidePlan
```
Rules:
1. If `faces.length === 0` or invalid dimensions → `{ faces: [], recommendedMode: 'none', cropTopY: 0, canCropHead: false }`.
2. Compute `maxBottom = max(f.y + f.height)` and `maxFaceH = max(f.height)` across all detected faces (clamped inside `[0, imgHeight]`).
3. Compute `cropTopY = Math.min(Math.round(imgHeight * 0.48), Math.round(maxBottom + maxFaceH * 0.08))`.
4. `canCropHead = maxBottom <= imgHeight * 0.48 && (imgHeight - cropTopY) >= imgHeight * 0.5`.
   - Removes **both face and hair** cleanly (HappyWan often leaks hairstyle too when only the face is masked).
5. `recommendedMode = canCropHead ? 'crop_head' : 'blur_face'`.

### Async Detection (`detectFacesInImageUrl(url: string)`)
- Resolve image src via `resolveGalleryImageSrc(url)`.
- Cache `Promise<FaceHidePlan>` by source URL in module-level `Map`.
- Load `new Image()` with `crossOrigin = 'anonymous'` (skip for `blob:` / `data:` if already same-origin; `crossOrigin = 'anonymous'` is safe on `blob:`/`data:` in modern browsers too).
- Run MediaPipe `FaceDetector` (`runningMode: 'IMAGE'`, `minDetectionConfidence: 0.45`).
- Map detections' `boundingBox` (`originX`, `originY`, `width`, `height`) into `DetectedFaceBox[]` and return `computeFaceHidePlan(img.naturalWidth, img.naturalHeight, boxes)`.
- **Graceful fallback:** on ANY load/CORS/WASM error, return `{ faces: [], recommendedMode: 'none', cropTopY: 0, canCropHead: false }` (never crash or block submission).

### Canvas Rendering (`renderFaceHiddenBlob(url: string, plan: FaceHidePlan, mode: 'crop_head' | 'blur_face')`)
- Draw into HTML5 `<canvas>` (cap max dimension at `1600px` if larger so uploads stay crisp & fast).
- **`crop_head`:** draw source region `(0, cropTopY, naturalWidth, naturalHeight - cropTopY)` onto canvas.
- **`blur_face`:**
  - Draw full original image first.
  - For each detected face box, expand an elliptical clip region with generous padding (e.g. `padX = width * 0.25`, `padY = height * 0.30` upward/downward to cover hair/chin edge lightly without hiding earrings/product edges unnecessarily).
  - Apply **multi-pass downscale → upscale pixelation/blur** using an offscreen tiny canvas (do NOT rely solely on `ctx.filter = 'blur(...)'` because Safari inconsistencies and dark edge bleeding).
  - **NEVER draw solid black boxes or stickers** (HappyWan can interpret solid boxes as masks or props).
- Export via `canvas.toBlob(..., 'image/jpeg', 0.92)`.

---

## 3. UX/UI Integration (`web-v2/src/features/create_project/`)

### `CreateProjectScreen.tsx`
- Add per-image face-hide state:
  - `facePlansByUrl: Record<string, FaceHidePlan>`
  - `faceModeByUrl: Record<string, FaceHideMode>` (user overrides; when absent, falls back to `plan.recommendedMode`)
  - `processedPreviewByUrl: Record<string, string>` (object URLs created via `URL.createObjectURL(blob)`; revoke cleanly on product change & unmount)
  - `faceProcessingRef` cache: `Map<string, Promise<Blob>>` keyed by `${url}#${mode}` so `handleSubmit` reuses the already-rendered Blob without re-drawing!
- When a product image is **selected** (via `toggleImage` or `handleFilesSelected`):
  - Trigger `detectFacesInImageUrl(url)` asynchronously in the background.
  - If `plan.faces.length > 0`, store `facePlansByUrl[url] = plan`, default mode to `plan.recommendedMode`, render preview Blob, and store `processedPreviewByUrl[url]`.
- In `ImageGallery` (fullscreen image modal):
  - Display the processed preview image (`processedPreviewByUrl[url]`) when active mode is `'crop_head'` or `'blur_face'`; otherwise original `resolveGalleryImageSrc(url)`.
  - When `facePlansByUrl[url]?.faces.length > 0`, show a sleek bottom 1-tap segmented control bar:
    - `ตัดหัวออก` (shown/enabled when `plan.canCropHead`)
    - `เบลอหน้า`
    - `ต้นฉบับ` (`'original'` — important for eyewear, earrings, hats, lipstick, or false positives)
  - Show tiny hint label when `'crop_head'` or `'blur_face'` is active: `ซ่อนหน้านางแบบแล้ว เพื่อไม่ให้ชนกับใบหน้าตัวละคร`
- In `handleSubmit`:
  - For each selected image URL:
    - Resolve effective mode (`faceModeByUrl[url] ?? facePlansByUrl[url]?.recommendedMode ?? 'none'`).
    - If mode is `'crop_head'` or `'blur_face'`, reuse or render the processed JPEG `Blob`, check `uploadedUrlsRef` using key `${url}#${mode}`, and upload via `uploadImageViaPresignedUrl(blob, 'image/jpeg')`.
    - If mode is `'original'` or `'none'`, keep existing logic (raw URL for Shopee images, presigned upload for local `File` blobs).
  - Do NOT overwrite `uploadedUrlsRef` under the bare `url` so switching between `crop_head` / `blur_face` / `original` uploads the right version.

### `ShopeeSyncCard.tsx` (STRICT MINIMAL EDIT)
- Add **optional** props:
  - `processedPreviewByUrl?: Record<string, string>`
  - `faceHiddenUrls?: Set<string>` (or check `Boolean(processedPreviewByUrl?.[image])`)
- When rendering each image tile `<img>`: use `processedPreviewByUrl?.[image] ?? image`.
- When a processed preview is active on that tile, render a tiny unobtrusive pill badge (e.g. `ซ่อนหน้า`) in a corner that doesn't collide with `.m-pick-num` (top-right) or `.m-pick-zoom` (bottom-left) — e.g. top-left.
- **FORBIDDEN inside `ShopeeSyncCard.tsx`:**
  - **DO NOT** edit any text inside `.m-section-head`!
  - **DO NOT** reorder the images/videos sections!
  - **DO NOT** remove or alter the horizontal scrollable 3-row image / 1-row video grids!

### `mobile-app.css`
- Add minimal dark-theme styles for `.m-pick-face-badge` (top-left tiny pill) and `.m-gallery-face-bar` (floating 1-tap mode toggle inside `ImageGallery`).

---

## 4. Minor Backend Prompt Update (`backend/internal/adapter/llm/playbooks.go`)

Add 1 line to the `@ImageN` `Ignore` guidance in `creativeCorePrompt` and `compilerCorePrompt`:
- Ignore any cropped or blurred face regions on product reference images; anchor the character's actual face strictly to the cast character reference image.

*(No changes to backend API schema or image-proxy endpoints needed.)*

---

## 5. Unit Tests & Verification

- Create `web-v2/src/features/create_project/faceHideProcessor.test.ts` testing `computeFaceHidePlan`:
  - Empty faces → `'none'`
  - Upper-half face on full-body fashion photo → `'crop_head'` with valid `cropTopY` leaving ≥50% of image
  - Mid-frame / large close-up face (cropping leaves <50%) → `'blur_face'`, `canCropHead: false`
  - Multiple faces where one is lower than 48% → `'blur_face'`
  - Edge/out-of-bounds boxes clamped safely
- Run and pass:
  ```bash
  cd /Users/atidc/Works/App/AffiliateVideo/web-v2 && npm test && npm run typecheck && npx vite build
  cd /Users/atidc/Works/App/AffiliateVideo/backend && CGO_ENABLED=0 go test -count=1 ./... && go vet ./...
  ```
  *(Pre-existing `src/features/prompt_studio/components/AiRefineBar.tsx:5:7 TS6133` may remain untouched.)*

## 6. Allowed / Forbidden Files

- **Allowed:**
  - `web-v2/package.json`, `web-v2/package-lock.json`
  - `web-v2/src/features/create_project/faceHideProcessor.ts` (new)
  - `web-v2/src/features/create_project/faceHideProcessor.test.ts` (new)
  - `web-v2/src/features/create_project/CreateProjectScreen.tsx`
  - `web-v2/src/features/create_project/components/ShopeeSyncCard.tsx` (**only** optional preview props + `src` + tiny top-left badge — preserve all `.m-section-head` text, section order, and horizontal grids verbatim!)
  - `web-v2/src/styles/mobile-app.css`
  - `backend/internal/adapter/llm/playbooks.go`
- **Forbidden (DO NOT MODIFY):**
  - `web/` (original app at `:8081`)
  - `app/` (Flutter)

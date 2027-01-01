# TASK-AUTO-FACE-HIDE Report

- **Status:** `READY_FOR_TEST` (พร้อมให้ test)
- **Date:** 2026-12-31
- **Spec:** [TASK-AUTO-FACE-HIDE.md](file:///Users/atidc/Works/App/AffiliateVideo/docs/handoffs/TASK-AUTO-FACE-HIDE.md), [happywan-prompt-guide.md](file:///Users/atidc/Works/App/AffiliateVideo/contracts/provider/happywan-prompt-guide.md) §1.7

## 1. Files Added / Modified

- **Dependencies (`web-v2/` only):**
  - [package.json](file:///Users/atidc/Works/App/AffiliateVideo/web-v2/package.json) — added `@mediapipe/tasks-vision`
  - [package-lock.json](file:///Users/atidc/Works/App/AffiliateVideo/web-v2/package-lock.json) — updated lockfile
- **New modules & unit tests:**
  - [faceHideProcessor.ts](file:///Users/atidc/Works/App/AffiliateVideo/web-v2/src/features/create_project/faceHideProcessor.ts) — `FaceHideMode`, `DetectedFaceBox`, `FaceHidePlan`, pure `computeFaceHidePlan`, lazy-loaded MediaPipe `blaze_face_full_range` (`GPU` → `CPU` fallback, CDN WASM + `.tflite`, module-level `Map` cache, graceful empty-plan fallback), Canvas `renderFaceHiddenBlob` (`crop_head` and multi-pass offscreen downscale→upscale elliptical `blur_face`, max 1600px, JPEG 0.92)
  - [faceHideProcessor.test.ts](file:///Users/atidc/Works/App/AffiliateVideo/web-v2/src/features/create_project/faceHideProcessor.test.ts) — 6 unit tests covering empty/invalid dimensions, upper-half full-body `crop_head`, close-up `blur_face`, multiple faces with one >48% height, out-of-bounds/degenerate clamping, and 48% boundary clamping
- **UI integration (`web-v2/` only):**
  - [CreateProjectScreen.tsx](file:///Users/atidc/Works/App/AffiliateVideo/web-v2/src/features/create_project/CreateProjectScreen.tsx) — added `facePlansByUrl`, `faceModeByUrl`, `processedPreviewByUrl` state, `faceProcessingRef` (`${url}#${mode}` promise cache) and object URL cleanup on product change/unmount, background detection on `toggleImage` and `handleFilesSelected`, `ImageGallery` bottom 1-tap segmented control (`ตัดหัวออก` / `เบลอหน้า` / `ต้นฉบับ`) + hint label, and `handleSubmit` uploading processed JPEG via `uploadedUrlsRef` keyed by `${url}#${mode}` without overwriting bare `url`
  - [ShopeeSyncCard.tsx](file:///Users/atidc/Works/App/AffiliateVideo/web-v2/src/features/create_project/components/ShopeeSyncCard.tsx) — minimal edit only: optional `processedPreviewByUrl` and `faceHiddenUrls` props, tile `<img>` uses `processedPreviewByUrl?.[image] ?? image`, and tiny top-left `.m-pick-face-badge` (`ซ่อนหน้า`); all `.m-section-head` texts, section order, and horizontal scrollable grids remain untouched
  - [mobile-app.css](file:///Users/atidc/Works/App/AffiliateVideo/web-v2/src/styles/mobile-app.css) — added dark-theme styles for `.m-pick-face-badge` and `.m-gallery-face-bar`
- **Backend prompt update:**
  - [playbooks.go](file:///Users/atidc/Works/App/AffiliateVideo/backend/internal/adapter/llm/playbooks.go) — added 1-line `Ignore` guidance under `@ImageN` rules in both `creativeCorePrompt` and `compilerCorePrompt`
- **Untouched (forbidden):** `web/`, `app/`

## 2. Verification Commands & Results

1. `cd /Users/atidc/Works/App/AffiliateVideo/web-v2 && npm install @mediapipe/tasks-vision`
   - Result: **exit 0** (`added 1 package, and audited 104 packages in 3s`, `found 0 vulnerabilities`)
2. `cd /Users/atidc/Works/App/AffiliateVideo/web-v2 && npm test && npm run typecheck && npx vite build`
   - `npm test`: **exit 0** — **18 test files passed, 153 tests passed** (including `faceHideProcessor.test.ts` 6/6)
   - `npm run typecheck`: **exit 0** — 0 TypeScript errors
   - `npx vite build`: **exit 0** — built in `811ms`; MediaPipe lazy chunk split cleanly into `dist/assets/vision_bundle-DFIaFnVy.js` (`168.23 kB | gzip: 51.23 kB`)
3. `cd /Users/atidc/Works/App/AffiliateVideo/backend && CGO_ENABLED=0 go test -count=1 ./... && go vet ./...`
   - Initial sandboxed run failed on `httptest.NewServer` local loopback restrictions; re-run outside sandbox passed **exit 0** across all packages (`cmd/api`, `internal/adapter/llm`, `internal/adapter/payment`, `internal/adapter/statestore`, `internal/adapter/video`, `internal/domain`, `internal/platform/logger`, `internal/pricing`, `internal/server`, `internal/usecase/*`) and `go vet ./...` reported no issues.

## 3. Notes & Risks for Manual QA

- Real-browser test still required on `http://localhost:8082` with real Shopee model photos (full-body vs close-up vs glasses/earrings/lipstick) to verify:
  - WASM & `blaze_face_full_range.tflite` CDN load speed and GPU/CPU delegate behavior on Chrome & Safari
  - Visual quality of `crop_head` and multi-pass elliptical `blur_face`
  - Top-left `ซ่อนหน้า` badge spacing on narrow viewports next to `.m-pick-num`
  - Toggling `ตัดหัวออก` / `เบลอหน้า` / `ต้นฉบับ` in `ImageGallery` and verifying the uploaded image URL sent to HappyWan matches the active mode
- If a user clicks through Step 1 → Step 2 → `ให้ AI เขียนบท` before background face detection resolves, `handleSubmit` proceeds immediately with the original URL without blocking submission (graceful non-blocking behavior).

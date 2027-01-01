# TASK-CHARACTER-TRAITS-FACE-HIDE Report

- **Status:** `READY_FOR_TEST` (พร้อมให้ test)
- **Date:** 2026-12-31
- **Spec:** [TASK-CHARACTER-TRAITS-FACE-HIDE.md](file:///Users/atidc/Works/App/AffiliateVideo/docs/handoffs/TASK-CHARACTER-TRAITS-FACE-HIDE.md)
- **Implementation Sessions:** 2 parallel `implementer` subagents (Backend + Frontend `web-v2/` with disjoint scopes)

## 1. Files Modified

### Backend (`backend/`) — 10 files
- [prompt.go](file:///Users/atidc/Works/App/AffiliateVideo/backend/internal/domain/prompt.go) — added `VisualTraits` & `ReferenceTraits` on `CastMemberSpec`, `ProductImageEdits` on `VideoPromptPlan`, trait/edit constants (`MaxVisualTraitsLen = 300`), and validation in `ValidateCastAndClipAudio` (allows omitted/empty `ReferenceTraits`, rejects invalid traits, enforces `<= 300` runes on `VisualTraits`)
- [prompt_test.go](file:///Users/atidc/Works/App/AffiliateVideo/backend/internal/domain/prompt_test.go) — added `TestValidateCastVisualTraitsAndReferenceTraits`
- [client.go](file:///Users/atidc/Works/App/AffiliateVideo/backend/internal/adapter/llm/client.go) — added `ProductImageEdits []string` to `PromptRequest` and `CompileRequest`
- [playbooks.go](file:///Users/atidc/Works/App/AffiliateVideo/backend/internal/adapter/llm/playbooks.go) — removed unconditional static cropped/blurred face anchor line from `creativeCorePrompt` and `compilerCorePrompt`; softened `store backgrounds`, `No Stray Props`, `referenceMappings` ignore examples, and `Raw Smartphone UGC` rules so they apply by default unless the user brief asks to preserve the product reference's setting/lighting/styling/composition
- [prompt_templates.go](file:///Users/atidc/Works/App/AffiliateVideo/backend/internal/adapter/llm/prompt_templates.go) — softened `Style lock`, added `normalizeReferenceTraits` / `productImageEditLines`, updated `castAndClipAudioLines` for AI `visualTraits` (`requested appearance`) and trait-specific retain/ignore guidance (explicitly locking `body shape and proportions` when `body` is selected), and emitted dynamic `@ImageN` crop/blur instructions only when `domain.CountCastImageRefs(cast) > 0`
- [openai_compat_test.go](file:///Users/atidc/Works/App/AffiliateVideo/backend/internal/adapter/llm/openai_compat_test.go) — added `TestPlaybooksRemoveHardcodedFaceHideAndSoftenOverrides` and `TestPromptTemplatesCharacterTraitsAndProductImageEdits`
- [service.go](file:///Users/atidc/Works/App/AffiliateVideo/backend/internal/usecase/prompt/service.go) — persisted and forwarded `ProductImageEdits` across `Generate`, `RefineWithOptions`, and `Compile`
- [service_test.go](file:///Users/atidc/Works/App/AffiliateVideo/backend/internal/usecase/prompt/service_test.go) — added `TestGenerateRefineCompilePersistAndForwardProductImageEdits`
- [server.go](file:///Users/atidc/Works/App/AffiliateVideo/backend/internal/server/server.go) — added `ProductImageEdits` to `generatePromptRequest`, validated values (`""` / `none` / `crop_head` / `blur_face`), and forwarded normalized array to `llm.PromptRequest`
- [prompt_test.go](file:///Users/atidc/Works/App/AffiliateVideo/backend/internal/server/prompt_test.go) — added `TestGeneratePromptValidatesProductImageEditsAndTraits`

### Frontend (`web-v2/`) — 10 files
- [videoPromptPlan.ts](file:///Users/atidc/Works/App/AffiliateVideo/web-v2/src/features/prompt_studio/videoPromptPlan.ts) — exported `CharacterReferenceTrait` & `ProductImageEditMode`, added `visualTraits` / `referenceTraits` on `CastMemberSpec`, and `productImageEdits` on `VideoPromptPlan` & parser
- [videoPromptPlan.test.ts](file:///Users/atidc/Works/App/AffiliateVideo/web-v2/src/features/prompt_studio/videoPromptPlan.test.ts) — added parsing & backward-compatibility tests
- [promptRepository.ts](file:///Users/atidc/Works/App/AffiliateVideo/web-v2/src/features/prompt_studio/promptRepository.ts) — added optional `productImageEdits` to `GeneratePromptInput` and POST payload
- [faceHideProcessor.ts](file:///Users/atidc/Works/App/AffiliateVideo/web-v2/src/features/create_project/faceHideProcessor.ts) — added pure helpers `deriveAutoFaceHideMode` and `resolveEffectiveFaceHideMode` (no `blur_hair`, no `hair_segmenter`, no new dependency)
- [faceHideProcessor.test.ts](file:///Users/atidc/Works/App/AffiliateVideo/web-v2/src/features/create_project/faceHideProcessor.test.ts) — covered all derivation & override cases (18 tests total)
- [createProjectRules.ts](file:///Users/atidc/Works/App/AffiliateVideo/web-v2/src/features/create_project/createProjectRules.ts) — added `DEFAULT_CHARACTER_REFERENCE_TRAITS`, `visualTraits` & `referenceTraits` on `DraftCastMember`, `hasImageBackedCast`, and validation rules
- [createProjectRules.test.ts](file:///Users/atidc/Works/App/AffiliateVideo/web-v2/src/features/create_project/createProjectRules.test.ts) — added trait defaults, helper, and validation tests (31 tests total)
- [CreateProjectScreen.tsx](file:///Users/atidc/Works/App/AffiliateVideo/web-v2/src/features/create_project/CreateProjectScreen.tsx) — kept Step 1 images & lightbox 100% original (read-only background detection only); added `visualTraits` input (`ai`) and `ใบหน้า` / `ทรงผม` / `รูปร่าง` toggle chips (`saved`/`upload`) in Step 2 bottom sheet; added compact 1-line `.m-face-status-strip` with `ปรับรายรูป ›` override modal & lazy preview rendering; added 4-second `Promise.race` race guard and aligned `productImageEdits` submission in `handleSubmit`
- [ShopeeSyncCard.tsx](file:///Users/atidc/Works/App/AffiliateVideo/web-v2/src/features/create_project/components/ShopeeSyncCard.tsx) — strict minimal revert only: tile `<img>` always renders original `image`, removed `.m-pick-face-badge` and unused face-hide props; `.m-section-head` text, section order, and horizontal grids verified verbatim
- [mobile-app.css](file:///Users/atidc/Works/App/AffiliateVideo/web-v2/src/styles/mobile-app.css) — added dark-theme styles for `.m-trait-chips`, `.m-trait-chip`, `.m-face-status-strip`, and removed unused `.m-pick-face-badge`

### Untouched (Forbidden / Out of Scope)
- `web/`, `app/`, `worker/`, `package.json`, `package-lock.json`
- Verified zero leftover references to `m-pick-face-badge`, `blur_hair`, or `hair_segmenter` in `web-v2/src`.

## 2. Verification Commands & Actual Results

1. `cd /Users/atidc/Works/App/AffiliateVideo/web-v2 && npm test && npm run typecheck && npx vite build`
   - **exit code 0**
   - `vitest run`: **18 test files passed (18), 167 tests passed (167)**
   - `tsc --noEmit`: 0 errors
   - `npx vite build`: passed (`dist/assets/index-D4fB1NrY.js 545.92 kB`, `dist/assets/vision_bundle-DFIaFnVy.js 168.23 kB`, `dist/assets/index-3Wrt6tQp.css 129.12 kB`)
2. `cd /Users/atidc/Works/App/AffiliateVideo/backend && CGO_ENABLED=0 go test -count=1 ./... && go vet ./...` (unsandboxed for `httptest.NewServer` loopback tests)
   - **exit code 0**
   - All 16 test packages passed (`cmd/api`, `internal/adapter/{llm,payment,statestore,video}`, `internal/domain`, `internal/platform/logger`, `internal/pricing`, `internal/server`, `internal/usecase/{character,editor,generation,payment,project,prompt,wallet}`), `go vet ./...` reported 0 issues
3. `node --test worker/test/*.test.mjs`
   - **exit code 0** — **23/23 tests passed**
4. `grep -n 'm-pick-face-badge\|blur_hair\|hair_segmenter' web-v2/src/features/create_project/faceHideProcessor.ts web-v2/src/features/create_project/CreateProjectScreen.tsx web-v2/src/features/create_project/components/ShopeeSyncCard.tsx web-v2/src/styles/mobile-app.css`
   - Result: clean (`NONE FOUND`)

## 3. Manual QA Checklist & Notes

- **Step 1 (`สินค้า`):** Select Shopee model photos and confirm thumbnails and lightbox always show **original** images with no `ซ่อนหน้า` badge and no cropping/blurring.
- **Step 2 (`สไตล์`) — `AI สร้างให้`:** Confirm `ลักษณะตัวละคร (ไม่บังคับ)` input accepts up to 300 chars, Auto Face Hide status strip stays hidden, and submitted `productImages` are original URLs (no `productImageEdits`).
- **Step 2 (`สไตล์`) — `saved` / `upload` Character:**
  - Confirm `ใบหน้า` / `ทรงผม` / `รูปร่าง` default to all 3 active and prevent unchecking the last remaining chip.
  - With `ใบหน้า + ทรงผม` (+ optional `รูปร่าง`): verify status strip shows and preview uses `crop_head` (when upper-half) or `blur_face`.
  - With `ใบหน้า` only or `ใบหน้า + รูปร่าง`: verify preview uses **`blur_face` only** (never `crop_head`).
  - With `รูปร่าง` only: verify preview uses `original` (no auto crop/blur) while prompt locks `body shape and proportions`.
  - Tap `ปรับรายรูป ›` to test per-image override (`ตัดหัวออก` / `เบลอหน้า` / `ต้นฉบับ`) and confirm the uploaded image and `productImageEdits` in backend logs match.
- **Backend note:** JS checks `visualTraits.trim().length > 300` (UTF-16 code units matching `maxLength={300}`), whereas Go checks runes (`utf8.RuneCountInString`). Matches identically for Thai/ASCII; astral emojis are slightly stricter client-side.
- **Existing Vite warning:** `dist/assets/index-D4fB1NrY.js` is >500 kB minified (pre-existing).

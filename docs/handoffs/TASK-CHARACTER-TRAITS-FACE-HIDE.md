# TASK-CHARACTER-TRAITS-FACE-HIDE — Intent-First Character Traits, AI Character Visual Brief & Conditional Auto Face Hide

- **Status:** `READY_FOR_CODING`
- **Supersedes:** [TASK-AUTO-FACE-HIDE.md](file:///Users/atidc/Works/App/AffiliateVideo/docs/handoffs/TASK-AUTO-FACE-HIDE.md) (UX timing, trigger gate, and static prompt rules)
- **Target Apps:** `web-v2/` + `backend/` (**FORBIDDEN: `web/`, `app/`**)
- **Related Evidence & Contracts:**
  - [happywan-prompt-guide.md](file:///Users/atidc/Works/App/AffiliateVideo/contracts/provider/happywan-prompt-guide.md)
  - [HappyWan.md](file:///Users/atidc/Works/App/AffiliateVideo/docs/archive/HappyWan.md) (official guide does not prescribe cropping/blurring; recommends explicit Retain/Ignore, local element targeting, Composition Reference, and describing body proportions explicitly)
  - [TASK-CAST-VOICE-UX.md](file:///Users/atidc/Works/App/AffiliateVideo/docs/handoffs/TASK-CAST-VOICE-UX.md) (v2.4 `cast[]` + `clipAudio` model)

## Context & Problem Statement

1. **Premature Auto Face Hide in Step 1:** Current `TASK-AUTO-FACE-HIDE` calls `triggerFaceDetection` inside `toggleImage` and `handleFilesSelected` in Step 1 (`สินค้า`) and immediately mutates `ShopeeSyncCard` thumbnails (`processedPreviewByUrl` + `ซ่อนหน้า` badge) **before** knowing what `cast[]` or traits the user wants in Step 2 (`สไตล์`). Worse, `handleSubmit` still uploads cropped/blurred JPEGs even when `cast` is `ai`, `offscreen`, or empty (`unboxing-asmr`).
2. **Real Case — Body Shape Mismatch (`run-1798391108314884000-0001`):**
   - Project `proj-1798388640207953000-0001` (`Rosie` off-shoulder striped crop top, `@Image1–@Image4`) + Character `char-1798374030662705000-0001` (`"สาวอวบ"`, `@Image5`).
   - User wrote `userNote`: `"ไม่เอา รูปร่าง และ ใบหน้า จาก image 1-4 มาใช้\n รูปร่าง และ ใบหน้า image 5"`.
   - Proves the backend prompt must explicitly lock `body` shape/proportions alongside `face`/`hair` when selected — `crop_head`/`blur_face` alone cannot remove a slim store model's body proportions.
3. **Real Case — Over-aggressive Scene/Props Rejection (`proj-1798652367302212000-0001`):**
   - `playbooks.go`'s unconditional `ignore ... store backgrounds`, `No Stray Props`, and `Raw Smartphone UGC` forced the LLM to drop the product photo's setting/styling and invent a bedroom scene even when a user brief wants to preserve the reference look/scene.
4. **Explicit Scope Decisions (Product Owner Approved):**
   - **NO `blur_hair` and NO `hair_segmenter` / new MediaPipe model.** Reuse only the existing MediaPipe `FaceDetector` (`blaze_face_full_range`), `crop_head`, and `blur_face` in `faceHideProcessor.ts`.
   - **AI Character (`visualSource === 'ai'`) MUST allow optional `visualTraits`** (mirroring `voiceTraits`), and **Auto Face Hide is OFF 100%** when there is no on-screen image-backed cast (`saved` / `upload`).
   - **Single Source of Truth:** User specifies which traits to pull from a `saved`/`upload` character image (`face`, `hair`, `body`), and the system derives both image processing (`crop_head` / `blur_face` / `original`) and dynamic backend prompt instructions from those traits.

---

## 1. Domain & API Contract (`backend/` & `web-v2/`)

### 1.1 `CastMemberSpec` Extensions
Update `backend/internal/domain/prompt.go` and `web-v2/src/features/prompt_studio/videoPromptPlan.ts`:

- **`visualTraits`** (`VisualTraits string` / `json:"visualTraits,omitempty"` in Go; `visualTraits?: string` in TS):
  - Optional appearance brief used when `visualSource === "ai"`.
  - Trim whitespace; max **300 runes/characters**.
- **`referenceTraits`** (`ReferenceTraits []string` / `json:"referenceTraits,omitempty"` in Go; `referenceTraits?: CharacterReferenceTrait[]` in TS):
  - Type: `export type CharacterReferenceTrait = 'face' | 'hair' | 'body';`
  - Used when `visualSource === "saved" | "upload"`.
- **Backend validation (`domain.ValidateCastAndClipAudio`):**
  - `ReferenceTraits`: optional/empty allowed for backward compatibility with older D1 payloads and legacy callers. When present, every element (lowercased/trimmed) must be one of `face`, `hair`, or `body` (reject invalid values with a clear error).
  - `VisualTraits`: if `utf8.RuneCountInString(strings.TrimSpace(c.VisualTraits)) > 300`, return a validation error (`"cast visualTraits must not exceed 300 characters"`).

### 1.2 `ProductImageEdits` Metadata
Add `export type ProductImageEditMode = 'none' | 'crop_head' | 'blur_face';` and wire `productImageEdits` through the full prompt pipeline so LLMs know **exact** edits applied per `@ImageN` (never guessing):

- **Backend:**
  - `backend/internal/domain/prompt.go`: add `ProductImageEdits []string` (`json:"productImageEdits,omitempty"`) to `VideoPromptPlan`.
  - `backend/internal/server/server.go`: add `ProductImageEdits []string` (`json:"productImageEdits"`) to `generatePromptRequest`. Validate optional values: every entry (trimmed/lowercased) must be `""`, `"none"`, `"crop_head"`, or `"blur_face"`; otherwise return HTTP `400 invalid_request`. Pass into `llm.PromptRequest`.
  - `backend/internal/adapter/llm/client.go`: add `ProductImageEdits []string` to both `PromptRequest` and `CompileRequest`.
  - `backend/internal/usecase/prompt/service.go`: persist `plan.ProductImageEdits` across `Generate`, `RefineWithOptions`, and `Compile` (same pattern as `plan.Cast` and `plan.ClipAudio`) and forward it to `llm.PromptRequest` / `llm.CompileRequest`.
- **Frontend (`web-v2/`):**
  - `src/features/prompt_studio/videoPromptPlan.ts`: add `CharacterReferenceTrait`, `ProductImageEditMode`, parse `visualTraits` & `referenceTraits` in `parseCast`, and add/parse `productImageEdits: ProductImageEditMode[]` on `VideoPromptPlan` & `emptyVideoPromptPlan`.
  - `src/features/prompt_studio/promptRepository.ts`: add `productImageEdits?: ProductImageEditMode[]` to `GeneratePromptInput` and include it in the `POST /v1/projects/${projectId}/prompt` body when non-empty.

---

## 2. Pure Auto Face Hide Derivation (`web-v2/src/features/create_project/`)

> **STRICT CONSTRAINT:** Do **NOT** implement `blur_hair`, do **NOT** load `hair_segmenter.tflite`, and do **NOT** add any new npm dependency. Reuse existing `FaceDetector` (`blaze_face_full_range`), `crop_head`, and `blur_face` in `faceHideProcessor.ts`.

### 2.1 `faceHideProcessor.ts`
Export two pure, unit-testable functions (keep `computeFaceHidePlan`, `detectFacesInImageUrl`, and `renderFaceHiddenBlob` intact):

```ts
export interface FaceHideCastRef {
  visualSource: VisualSource;
  imageUrl?: string | null;
  referenceTraits?: CharacterReferenceTrait[];
}

export function deriveAutoFaceHideMode(
  plan: FaceHidePlan | undefined,
  cast: FaceHideCastRef[],
): FaceHideMode
```
Rules for `deriveAutoFaceHideMode`:
1. If `!plan || plan.faces.length === 0` → `'none'`.
2. Filter on-screen image-backed cast members: `(m.visualSource === 'saved' || m.visualSource === 'upload') && Boolean(m.imageUrl?.trim())`.
3. If none exist (`ai`, `offscreen`, `cast: []`) → `'original'` (Auto Face Hide OFF 100%).
4. Compute union of traits across all image-backed cast members (when `m.referenceTraits` is `undefined`, default to `['face', 'hair', 'body']`):
   - `!usesFace` (e.g. `body` only or `hair` only) → `'original'`.
   - `usesFace && usesHair` → `plan.canCropHead ? 'crop_head' : 'blur_face'`.
   - `usesFace && !usesHair` (`face` only or `face + body`) → `'blur_face'` (**NEVER** `crop_head`, to preserve hairstyle, headroom, and upper background).

```ts
export function resolveEffectiveFaceHideMode(
  url: string,
  plans: Record<string, FaceHidePlan>,
  cast: FaceHideCastRef[],
  overrides: Record<string, FaceHideMode>,
): FaceHideMode
```
Rules for `resolveEffectiveFaceHideMode`:
1. Check `plan = plans[url]`. If `!plan || plan.faces.length === 0` → `'none'`.
2. Check if any on-screen image-backed cast member exists (`saved` or `upload` with non-empty `imageUrl`). If none → `'original'` (ignore any stale overrides!).
3. If `overrides[url]` exists: if `overrides[url] === 'crop_head' && !plan.canCropHead`, downgrade to `'blur_face'`; otherwise return `overrides[url]`.
4. Otherwise return `deriveAutoFaceHideMode(plan, cast)`.

### 2.2 `createProjectRules.ts`
- Export `DEFAULT_CHARACTER_REFERENCE_TRAITS: CharacterReferenceTrait[] = ['face', 'hair', 'body'];`.
- Add `visualTraits: string` (default `''`) and `referenceTraits: CharacterReferenceTrait[]` (default `[...DEFAULT_CHARACTER_REFERENCE_TRAITS]`) to `DraftCastMember` and `createDefaultCastMember`.
- Export `hasImageBackedCast(cast: DraftCastMember[]): boolean` helper (true when any member has `(visualSource === 'saved' || visualSource === 'upload') && Boolean(imageUrl?.trim())`).
- In `validateCastAndClipAudioSubmission`:
  - When `(member.visualSource === 'saved' || member.visualSource === 'upload') && member.imageUrl` and `member.referenceTraits.length === 0`, return Thai error: `'กรุณาเลือกอย่างน้อย 1 ส่วนที่ต้องการใช้จากรูปตัวละคร (ใบหน้า / ทรงผม / รูปร่าง)'`.
  - When `member.visualSource === 'ai'` and `member.visualTraits.trim().length > 300`, return Thai error: `'คำอธิบายลักษณะตัวละครต้องไม่เกิน 300 ตัวอักษร'`.

---

## 3. UX/UI Integration (`web-v2/src/features/create_project/` & `mobile-app.css`)

### 3.1 `ShopeeSyncCard.tsx` (STRICT MINIMAL EDIT)
- Always render original `image` inside tile `<img src={image} ... />`.
- Remove the `.m-pick-face-badge` (`ซ่อนหน้า`) badge from Step 1 tiles.
- Remove or stop using `processedPreviewByUrl` / `faceHiddenUrls` props from `ShopeeSyncCard`.
- **FORBIDDEN inside `ShopeeSyncCard.tsx`:**
  - Do **NOT** edit any text inside `.m-section-head`!
  - Do **NOT** reorder the images/videos sections!
  - Do **NOT** alter the horizontal scrollable 3-row image / 1-row video grids!

### 3.2 `CreateProjectScreen.tsx`
- **Step 1 (`สินค้า`):**
  - Always display 100% original images in both the tile grid and `ImageGallery` (when opened from Step 1, do **NOT** show `.m-gallery-face-bar` and display original `resolveGalleryImageSrc(currentUrl)`).
  - Keep read-only background `detectFacesInImageUrl(url)` calls on `toggleImage` and `handleFilesSelected` to populate `facePlansByUrl` / `facePlansRef` **ONLY** — do **NOT** call `applyFacePreview` during Step 1.
  - Retain the `Promise<FaceHidePlan>` lookup per URL (from `detectFacesInImageUrl` cache) so Step 2 / submit can await any in-flight detection cleanly.
- **Step 2 (`สไตล์`) — Per-Character Bottom Sheet (`1. ตัวตน`):**
  - When `editingCast.visualSource === 'ai'`:
    - Render optional text input (matching `voiceTraits` styling):
      - Label: `ลักษณะตัวละคร (ไม่บังคับ)`
      - `maxLength={300}`
      - Placeholder: `เช่น หญิงไทยวัย 25 หุ่นอวบ ผมประบ่า ลุคสบาย ๆ เป็นกันเอง (เว้นว่างให้ AI ออกแบบเอง)`
  - When `editingCast.visualSource === 'saved' || editingCast.visualSource === 'upload'`:
    - Render label `ใช้จากรูปตัวละครนี้` + 3 multi-select toggle chips (`role="group"` / `aria-pressed`):
      - `ใบหน้า` (`face`)
      - `ทรงผม` (`hair`)
      - `รูปร่าง` (`body`)
    - Default all 3 active. Clicking toggles a trait, **preventing** turning off the last remaining active chip (always keep at least 1 selected).
- **Step 2 (`สไตล์`) — Compact 1-Line Status Strip below `.m-cast-box`:**
  - Visible **ONLY** when `hasImageBackedCast(state.cast)` is `true` AND at least 1 selected product image has detected faces (`plan.faces.length > 0`).
  - Hidden completely when `hasImageBackedCast` is `false` (`ai` / `offscreen` / `[]`).
  - Use a `useEffect` (keyed on selected product image URLs, `facePlansByUrl`, `state.cast`, and `faceModeByUrl`) to lazily render `processedPreviewByUrl` for selected product images whose `resolveEffectiveFaceHideMode(...)` is `'crop_head'` or `'blur_face'`, and revoke/delete preview object URLs whenever effective mode switches back to `'original'` / `'none'`.
  - Copy (1 concise line):
    - When `hiddenCount > 0`: `ซ่อนหน้านางแบบบนรูปสินค้า ${hiddenCount} รูปตามการตั้งค่าตัวละคร`
    - When `hiddenCount === 0`: `พบบุคคลบนรูปสินค้า ${detectedCount} รูป (ใช้ต้นฉบับ)`
    - Right-side action button: `ปรับรายรูป ›` — opens `ImageGallery` in Step 2 override mode (filtered to selected images, jumping to the first selected image with detected faces, showing the bottom 1-tap `ตัดหัวออก` [when `plan.canCropHead`] / `เบลอหน้า` / `ต้นฉบับ` bar).
- **`handleSubmit` Race Guard & Payload:**
  - Track `detectingFaces` state (display submit button label `กำลังตรวจใบหน้าในรูป...` while awaiting).
  - If `hasImageBackedCast(current.cast)` AND at least one on-screen image-backed cast member has `'face'` in `referenceTraits`:
    - Await any in-flight `detectFacesInImageUrl(url)` for `chosenImages` bounded by a 4-second `Promise.race` timeout; update `facePlansRef` with completed plans and fall back gracefully to original on timeout/error (never block submission).
  - Resolve `effectiveMode = resolveEffectiveFaceHideMode(url, facePlansRef.current, current.cast, faceModeRef.current)` per chosen image:
    - Upload processed JPEG only when `effectiveMode === 'crop_head' || effectiveMode === 'blur_face'` (keeping `uploadedUrlsRef` keyed by `${url}#${effectiveMode}` so bare `url` is never overwritten).
    - Build `productImageEdits: ProductImageEditMode[]` aligned 1:1 with `resolvedImages` (`'crop_head'`, `'blur_face'`, or `'none'` if original/unprocessed/fallback).
  - On `resolvedCast`:
    - Include `visualTraits: member.visualTraits.trim()` when `member.visualSource === 'ai'` and non-empty.
    - Include `referenceTraits: [...member.referenceTraits]` when `member.visualSource === 'saved' || member.visualSource === 'upload'`.
  - Pass `productImageEdits` into `generateVideoPrompt(...)` (omit if all entries are `'none'` or pass aligned array consistently).

### 3.3 `web-v2/src/styles/mobile-app.css`
- Add minimal dark-theme styles for:
  - `.m-trait-chips` & `.m-trait-chip` (matching `.m-voice-src-pill` styling with active yellow accent `#ffc400`)
  - `.m-face-status-strip` (subtle 1-line dark row below `.m-cast-box` with truncated label + yellow `ปรับรายรูป ›` button)
- Remove unused `.m-pick-face-badge` rules once removed from `ShopeeSyncCard.tsx`.

---

## 4. Backend Prompt Updates (`backend/internal/adapter/llm/`)

### 4.1 `playbooks.go`
1. **Remove** the unconditional hardcoded line:
   `- Ignore any cropped or blurred face regions on product reference images; anchor the character's actual face strictly to the cast character reference image.`
   from both `creativeCorePrompt` (line 101) and `compilerCorePrompt` (line 349).
2. **Soften blanket scene/prop/UGC overrides** so user brief intent is respected:
   - `creativeCorePrompt` line 100 (`@ImageN`): ignore Shopee promo text, discount badges, price tags, watermarks, overlays; ignore store backgrounds **by default unless the user brief asks to preserve the setting/look/composition from the product reference image**.
   - `creativeCorePrompt` line 108 (`No Stray Props`): keep product-focused **unless the user brief explicitly asks to retain the reference photo's full styling/accessories/scene**.
   - `compilerCorePrompt` line 296 (`referenceMappings` example): adjust `ignore` hint to match conditional default.
   - `visual_proof` / `tryon-fit` / `before-after` (`playbooks.go` lines 118–137, 360) and `prompt_templates.go` (`Style lock` lines 97–99): keep `Raw Smartphone UGC` as the default look **unless the user brief explicitly asks to match the setting, lighting, or lookbook composition of the product reference image**.

### 4.2 `prompt_templates.go`
1. In `castAndClipAudioLines(productImages, cast, ca)` (line 303+):
   - When `visualSource == "ai"` and `strings.TrimSpace(c.VisualTraits) != ""`:
     - Append ` (requested appearance: <VisualTraits>)` to `visualDesc`.
   - When `visualSource == "saved" || visualSource == "upload"` and bound to `@ImageC`:
     - Normalize `ReferenceTraits` (default `["face", "hair", "body"]` when empty).
     - Explicitly list which traits are anchored to `@ImageC` (`face` → facial structure and identity, `hair` → hairstyle and hair color, `body` → real body shape and proportions).
     - Explicitly instruct to **ignore those exact conflicting traits on any store models in `@Image1..@ImageP`** (calling out **body shape/proportions** whenever `body` is selected — fixing `run-1798391108314884000-0001`), while allowing **unselected** traits to adapt naturally to the product photo/scene.
2. Add helper `productImageEditLines(productImages, edits, cast)` called from `buildUserPrompt` and `buildCompileUserPrompt`:
   - Only emit instructions when an on-screen image-backed cast member exists (`domain.CountCastImageRefs(cast) > 0`).
   - For each index `i` where `edits[i]` is `"crop_head"` or `"blur_face"`, emit a targeted line naming `@Image{i+1}`:
     - `"crop_head"`: `@ImageN has its top/head region intentionally cropped to avoid model face/hair leakage — ignore the cropped edge and anchor identity to the cast character reference image(s).`
     - `"blur_face"`: `@ImageN has its model face intentionally blurred to prevent face leakage — ignore the blurred face region and anchor facial identity to the cast character reference image(s).`
   - Never emit cropped/blurred face instructions when no image was edited or when `cast` is AI/offscreen/empty.

---

## 5. Unit Tests & Mandatory Verification

### Frontend Unit Tests (`web-v2/`)
1. `src/features/create_project/faceHideProcessor.test.ts`:
   - `deriveAutoFaceHideMode`:
     - Empty/no faces → `'none'`
     - `ai` / `offscreen` / `[]` cast → `'original'`
     - `saved`/`upload` with `['face', 'hair', 'body']` + `canCropHead: true` → `'crop_head'`; `canCropHead: false` → `'blur_face'`
     - `['face', 'hair']` + `canCropHead: true` → `'crop_head'`
     - `['face']` or `['face', 'body']` + `canCropHead: true` → **`'blur_face'`** (never `'crop_head'`)
     - `['body']` or `['hair']` (no `'face'`) → `'original'`
     - Multiple image-backed cast members → union of traits (`['face']` + `['hair']` → `crop_head` when `canCropHead`)
     - Undefined `referenceTraits` defaults to `['face', 'hair', 'body']`
   - `resolveEffectiveFaceHideMode`:
     - Ignores stale user overrides when no image-backed cast exists
     - Honors `'original'` / `'blur_face'` / `'crop_head'` overrides when image-backed cast exists
     - Downgrades `'crop_head'` override → `'blur_face'` when `!plan.canCropHead`
2. `src/features/create_project/createProjectRules.test.ts`:
   - `validateCastAndClipAudioSubmission` rejects empty `referenceTraits` on `saved`/`upload` cast with image
   - Rejects `visualTraits` > 300 chars on `ai` cast
   - Accepts valid `visualTraits` on `ai` cast and valid `referenceTraits` on `saved`/`upload` cast
   - `createDefaultCastMember` initializes `visualTraits: ''` and `referenceTraits: ['face', 'hair', 'body']`
3. `src/features/prompt_studio/videoPromptPlan.test.ts`:
   - Parses `visualTraits`, `referenceTraits`, and `productImageEdits` cleanly (and remains backward-compatible when omitted)

### Backend Unit Tests (`backend/`)
1. `internal/domain/prompt_test.go`:
   - `ValidateCastAndClipAudio` accepts valid `visualTraits` / `referenceTraits` / empty legacy payloads
   - Rejects invalid `referenceTraits` values and `visualTraits` > 300 runes (including multi-byte Thai text)
2. `internal/adapter/llm/openai_compat_test.go`:
   - `creativeCorePrompt` and `compilerCorePrompt` no longer unconditionally anchor faces to a cast character reference image
   - `buildUserPrompt` includes `requested appearance` for `ai` cast with `visualTraits`
   - `buildUserPrompt` emits trait-specific Retain/Ignore guidance for `saved`/`upload` cast (`face`, `hair`, `body`, including explicit body proportions wording when `body` is selected)
   - `buildUserPrompt` and `buildCompileUserPrompt` emit cropped/blurred instructions ONLY for edited `@ImageN` indices when an image-backed cast exists (silent otherwise)
   - Softened `store backgrounds` / `No Stray Props` / `Raw Smartphone UGC` wording allows user brief override
3. `internal/server/prompt_test.go`:
   - Validates `productImageEdits` values (accepts `none`/`crop_head`/`blur_face`/empty; rejects invalid strings with HTTP 400)
   - Validates `cast[].referenceTraits` and `cast[].visualTraits` length
4. `internal/usecase/prompt/service_test.go`:
   - Persists `plan.ProductImageEdits` and passes it to `Generate`, `RefineWithOptions`, and `Compile`

### Mandatory Commands
```bash
cd /Users/atidc/Works/App/AffiliateVideo/web-v2 && npm test && npm run typecheck && npx vite build
cd /Users/atidc/Works/App/AffiliateVideo/backend && CGO_ENABLED=0 go test -count=1 ./... && go vet ./...
cd /Users/atidc/Works/App/AffiliateVideo && node --test worker/test/*.test.mjs
```

---

## 6. Allowed / Forbidden Files

- **Allowed (`web-v2/`):**
  - `web-v2/src/features/prompt_studio/videoPromptPlan.ts`
  - `web-v2/src/features/prompt_studio/videoPromptPlan.test.ts`
  - `web-v2/src/features/prompt_studio/promptRepository.ts`
  - `web-v2/src/features/create_project/faceHideProcessor.ts`
  - `web-v2/src/features/create_project/faceHideProcessor.test.ts`
  - `web-v2/src/features/create_project/createProjectRules.ts`
  - `web-v2/src/features/create_project/createProjectRules.test.ts`
  - `web-v2/src/features/create_project/CreateProjectScreen.tsx`
  - `web-v2/src/features/create_project/components/ShopeeSyncCard.tsx` (**only** revert `<img>` to original `image` and remove `.m-pick-face-badge` / unused face-hide props — preserve all `.m-section-head` text, section order, and horizontal grids verbatim!)
  - `web-v2/src/styles/mobile-app.css`
- **Allowed (`backend/`):**
  - `backend/internal/domain/prompt.go`
  - `backend/internal/domain/prompt_test.go`
  - `backend/internal/adapter/llm/client.go`
  - `backend/internal/adapter/llm/playbooks.go`
  - `backend/internal/adapter/llm/prompt_templates.go`
  - `backend/internal/adapter/llm/openai_compat_test.go`
  - `backend/internal/usecase/prompt/service.go`
  - `backend/internal/usecase/prompt/service_test.go`
  - `backend/internal/server/server.go`
  - `backend/internal/server/prompt_test.go`
- **Forbidden (DO NOT MODIFY):**
  - `web/` (original app at `:8081`)
  - `app/` (Flutter)
  - `worker/` (no worker changes required)
  - Any `.m-section-head` text, section order, or horizontal grids inside `web-v2/src/features/create_project/components/ShopeeSyncCard.tsx`
  - Adding any new npm or Go dependency (specifically **NO** `hair_segmenter` / `blur_hair`)

# TASK-LEAN-STAGE1-AND-GRID-SPEED — Lean Stage 1 Creative Schema (UI v2) & Storyboard Grid Latency Optimization

- **Status:** `READY_FOR_IMPLEMENTATION`
- **Target Apps:** `backend/`, `worker/`, `web-v2/`, `contracts/`
- **Forbidden:** `web/`, `app/`, `extension/`
- **Core Non-Negotiable Principles:**
  - **100% D1 Backward Compatibility:** plan เดิมใน D1 ทั้ง `schemaVersion "1.4"` และ `v2.0` แบบเต็มต้องยังคง load, validate, edit (`EditComponent`), refine (`Refine`) และ compile (`Compile`) ได้ปกติโดยไม่ต้องทำ migration
  - **Zero HappyWan Output Quality Regression:** Stage 2 Compiler (`LLM_COMPILER`) ยังต้องสร้าง English film-grade prompt ที่มี `performanceDirection`, `soundPolicy`, `cameraGrammar`, `ending`, `objectInventory`, `referenceMappings`, `characters[]` และ `shots[].beats[]` ครบ 100%
  - **Keep Timeout Guardrails Intact:** ห้ามเพิ่ม `DefaultTotalTimeout` (`180s`), `DefaultIdleTimeout` (`45s`), `LLM_TIMEOUT_SECONDS` หรือ `LLM_IDLE_TIMEOUT_SECONDS`
  - **Keep `plan.VideoPrompt` Assembled & `componentContents` Intact:** ห้ามทำให้ `validateV2()`, `canConfirm` ใน `PromptStudioScreen` หรือ `TestComponentHistory` พัง

## Related Files

- [playbooks.go](file:///Users/atidc/Works/App/AffiliateVideo/backend/internal/adapter/llm/playbooks.go)
- [prompt_templates.go](file:///Users/atidc/Works/App/AffiliateVideo/backend/internal/adapter/llm/prompt_templates.go)
- [openai_compat.go](file:///Users/atidc/Works/App/AffiliateVideo/backend/internal/adapter/llm/openai_compat.go)
- [openai_compat_test.go](file:///Users/atidc/Works/App/AffiliateVideo/backend/internal/adapter/llm/openai_compat_test.go)
- [sanitizer.go](file:///Users/atidc/Works/App/AffiliateVideo/backend/internal/usecase/prompt/sanitizer.go)
- [sanitizer_test.go](file:///Users/atidc/Works/App/AffiliateVideo/backend/internal/usecase/prompt/sanitizer_test.go)
- [service.go](file:///Users/atidc/Works/App/AffiliateVideo/backend/internal/usecase/prompt/service.go)
- [service_test.go](file:///Users/atidc/Works/App/AffiliateVideo/backend/internal/usecase/prompt/service_test.go)
- [storyboard_grid.go](file:///Users/atidc/Works/App/AffiliateVideo/backend/internal/usecase/prompt/storyboard_grid.go)
- [storyboard_grid_test.go](file:///Users/atidc/Works/App/AffiliateVideo/backend/internal/usecase/prompt/storyboard_grid_test.go)
- [server.go](file:///Users/atidc/Works/App/AffiliateVideo/backend/internal/server/server.go)
- [provider_config.go](file:///Users/atidc/Works/App/AffiliateVideo/backend/internal/adapter/statestore/provider_config.go)
- [main.go](file:///Users/atidc/Works/App/AffiliateVideo/backend/cmd/api/main.go)
- [provider_config.js](file:///Users/atidc/Works/App/AffiliateVideo/worker/src/provider_config.js)
- [wrangler.toml](file:///Users/atidc/Works/App/AffiliateVideo/worker/wrangler.toml)
- [creative-plan.schema.json](file:///Users/atidc/Works/App/AffiliateVideo/contracts/creative-plan.schema.json)
- [uploadApi.ts](file:///Users/atidc/Works/App/AffiliateVideo/web-v2/src/features/create_project/uploadApi.ts)
- [faceHideProcessor.ts](file:///Users/atidc/Works/App/AffiliateVideo/web-v2/src/features/create_project/faceHideProcessor.ts)
- [CreateProjectScreen.tsx](file:///Users/atidc/Works/App/AffiliateVideo/web-v2/src/features/create_project/CreateProjectScreen.tsx)
- [PromptStudioScreen.tsx](file:///Users/atidc/Works/App/AffiliateVideo/web-v2/src/features/prompt_studio/PromptStudioScreen.tsx)
- [StoryboardGridCard.tsx](file:///Users/atidc/Works/App/AffiliateVideo/web-v2/src/features/prompt_studio/components/StoryboardGridCard.tsx)

---

## 1. Problem Statement & Measured Baseline

สาเหตุหลักที่ปุ่ม **“ให้ AI เขียนบท”** และ **Storyboard Grid Image Generation** ทำงานช้า (ยืนยันจาก code และ `/tmp/affiliate-video-backend.log`):

1. **Stage 1 (`LLM_CREATIVE`) Output Bloat (UI v1 Legacy):** ปัจจุบันบังคับ return 12 top-level Thai fields (ขนาด plan JSON ใน D1 ประมาณ **29–36 KB**) ทั้งที่ UI v2 (`web-v2`) แสดงผลและแก้ไขจริงเฉพาะ `overview`, `shots[].beats[]`, `voiceDirection` (ใน Advanced sheet), `characters[].name` (speaker suggestions) และ `referenceMappings` (ใน Manage sheet โดย `@Image*` จะถูกแทนที่ด้วย `@Image1` เดียวเมื่อใช้ Storyboard Grid)
2. **Stage 1 Reasoning Overhead:** `worker/wrangler.toml` ตั้ง `LLM_REASONING_EFFORT = "low"` และ `LLM_MAX_THINKING_TOKENS = "2048"` กับ `deepseek-ai/deepseek-v4.1-flash-1214` ใน Stage 1 ทุก call ทั้งที่ `Refine` ใช้ `reasoning_effort = "none"` อยู่แล้วและทำงานได้เร็วกว่าชัดเจน
3. **Synchronous Blocking หลัง LLM จบใน `POST /v1/projects/{id}/prompt`:** Backend รอ D1 `SavePlan` รอบที่ 1 -> synchronous Higgsfield `imageGen.Submit` (timeout สูงสุด `12s`) -> D1 `SavePlan` รอบที่ 2 -> `syncProjectLatest` (2–3 D1 round-trips) ก่อนส่ง HTTP `201` กลับให้ UI
4. **Storyboard Grid Heavy Request & Double-Polling:** `meta/muse-image-2.0/edit` รับ `image_urls` ได้สูงสุด 10 รูป (รวม Character PNG ที่ไม่ถูก resize 1.5–3.4 MB), prompt ยาวได้สูงสุด `2800` runes, และโดน `poll` ซ้ำทั้งจาก backend goroutine (`3s`) และ frontend `setInterval` (`3.5s`) ทำให้ `SyncStoryboardGrid` ต้องอ่าน JSON ~35 KB จาก D1 ซ้ำทุกครั้ง แม้รอบนั้นจะถูก throttle
5. **Frontend Sequential Upload Waterfall:** `web-v2` `CreateProjectScreen.tsx` ทำ upload รูปสินค้า, cast image/audio, narrator audio, BGM, video refs และ scene image เรียงต่อกันทีละขั้นโดยไม่ resize/compress รูปก่อน upload

---

## 2. Phase 1 — Lean Stage 1 Creative Schema (Backend LLM + Sanitizer + Contract)

### 2.1 `backend/internal/adapter/llm/playbooks.go`
- ลด Stage 1 JSON schema template ใน `creativeCorePrompt` ให้เหลือ **6 keys เท่านั้น**:
  - `"schemaVersion": "2.0"`
  - `"overview"`: สรุปคอนเซ็ปต์และอารมณ์คลิป 1–2 ประโยคภาษาไทย
  - `"visualDirection"`: 1 ประโยคสั้นภาษาไทย (สถานที่, แหล่งกำเนิดแสง, โทนสี, บรรยากาศ)
  - `"voiceDirection"`: 1 ประโยคสั้นภาษาไทย (น้ำเสียง, จังหวะ, สำเนียง; เมื่อ `voiceMode == "none"` ให้ระบุชัดว่าไม่มีเสียงคนพูด)
  - `"characters"`: array แบบกระชับ `[{"name": "...", "onScreen": true, "voice": "...", "appearance": "(ใส่เฉพาะ AI on-screen character เท่านั้น เว้นว่าง/omit สำหรับ image-backed หรือ off-screen)"}]`
  - `"shots"`: `[{"index": 1, "startSec": 0, "endSec": 5, "tag": "BEAT_LABEL", "beats": [{"type": "direction"|"line", ...}]}]`
- เพิ่ม 7 dropped fields ลงใน `FORBIDDEN fields` ของ Stage 1 อย่างชัดเจน (รวมกับ legacy v1 forbidden fields เดิม):
  - `character`, `referenceMappings`, `objectInventory`, `performanceDirection`, `soundPolicy`, `cameraGrammar`, `ending`
- ตัดย่อหน้าอธิบาย format ของ `referenceMappings` ออกจาก `creativeCorePrompt` แต่ **ต้องคงคุณภาพด้าน Screenplay/Safety Rules เดิมทั้งหมด**:
  - Chronological 2-type beats (`direction` + `line`)
  - 7–10 Thai base chars/sec + breath-pause spaces
  - Pacing formula (`2–10s`, `11–15s`, `16–20s`, `21–30s`, `31–45s`)
  - Dynamic per-shot speech mode
  - Strict factuality & untrusted data
  - No stray props, no on-frame text, NSFW-safe phrasing
- อัปเดต `compilerCorePrompt`: ระบุให้ชัดว่า Stage 1 input storyboard เป็นแบบ lean และอาจไม่มี `performanceDirection`, `soundPolicy`, `cameraGrammar`, `ending`, `objectInventory` และ `referenceMappings` — Stage 2 Compiler **ต้อง synthesize fields เหล่านี้ทั้งหมดเป็น pure English** จาก `overview`, `visualDirection`, `voiceDirection`, `characters`, `shots`, `cast`/`clipAudio` และ reference media ที่แนบมา

### 2.2 `backend/internal/adapter/llm/prompt_templates.go`
- ปรับ `castAndClipAudioLines` และ `videoRefLines` (เช่น เพิ่ม parameter `forCompiler bool` หรือแยก helper ให้ชัดเจน):
  - **Stage 1 (`buildUserPrompt`):** ตัดข้อความสั่งเขียน `referenceMappings` ออก (เช่น `"in referenceMappings for @ImageN: Retain MUST..."`, `"Include @VideoN in referenceMappings..."`, `"Include EVERY assigned @AudioN in referenceMappings..."`) แต่คงการผูก `@ImageN` / `@VideoN` / `@AudioN` และ `referenceTraits` rules สำหรับการเขียน `shots[].beats[]` และ `voiceDirection`
  - **Stage 2 (`buildCompileUserPrompt`):** คงคำสั่ง `referenceMappings` เดิมไว้ครบเมื่อ **ไม่ได้** อยู่ใน Storyboard Grid mode
- อัปเดตบรรทัดท้ายสุดของ `buildUserPrompt` ให้สอดคล้องกับ lean Stage 1 schema (ระบุ 6 keys, ไม่มี `videoPrompt` / legacy fields / dropped Stage 2 fields)

### 2.3 `backend/internal/usecase/prompt/sanitizer.go` & `service.go`
- ใน `SanitizePlan(p *domain.VideoPromptPlan)`:
  1. **Deterministic `p.Character` backfill** เมื่อว่าง:
     - ลำดับที่ 1: `summarizeCharacters(p.Characters)`
     - ลำดับที่ 2: สร้างสรุปจาก `p.Cast` (`name` + `visualSource`)
     - ลำดับที่ 3 (fallback): `"เน้นสินค้า / มือสาธิต (ไม่มีพิธีกรในจอ)"` เมื่อ `p.Stage == domain.PromptStageStoryboard` หรือ `"Product-focused / hands-only (no on-screen presenter)"` สำหรับ stage อื่น
     - เป้าหมาย: `validateV2()` ต้องผ่านเสมอโดยไม่บังคับ Stage 1 สร้าง field `character`
  2. **Deterministic `p.Characters[].ImageRef` / `AudioRef` backfill** เมื่อมี `p.Cast` และ field ยังว่าง (อิงลำดับ `@ImageN` / `@AudioN` จริงจาก `cast` และ `orderedAudioRefs(*p)` — เคารพ `visualSource == "offscreen"` และ `noSpeech`)
  3. **เพิ่ม `populateDefaultImageMappings(p *domain.VideoPromptPlan)`:**
     - ทำงานเฉพาะเมื่อ `p.ReferenceCount > 0 && !p.CompiledWithStoryboardGrid`
     - คำนวณ `productCount = p.ReferenceCount - castImgCount - sceneImgCount` (clamp `>= 0`)
     - สำหรับ `@Image1..productCount` ที่ยังไม่มีอยู่ใน `p.ReferenceMappings` ให้เติม entry แบบ deterministic (ภาษาไทยเมื่อ `Stage == PromptStageStoryboard`, English มิฉะนั้น) และแทรก ignore note สำหรับ `ProductImageEdits[i]` เมื่อเป็น `crop_head` หรือ `blur_face`
     - หาก `strings.TrimSpace(p.SceneImageURL) != ""` และยังไม่มี mapping ของ `@ImageS` (scene index = `productCount + castImgCount + 1`) ให้เติม deterministic scene mapping
     - **ห้าม overwrite** entry ที่มีอยู่แล้ว (รักษาผลจาก full v2.0 plans และ `EditComponent("reference_mapping")`)
     - เรียก `EnforceCastTraitMappings`, `sanitizeVideoMappings` และ `sanitizeAudioMappings` ต่อจากขั้นนี้ตามลำดับเดิมเพื่อให้ UI v2 “จัดการ ›” sheet และ `EditComponent("reference_mapping")` มี `@Image`/`@Video`/`@Audio` ครบ
- ใน `service.go`:
  - คง `slimPlanJSON(p)` ให้ส่งเฉพาะ non-empty Stage 1 fields (`omitempty`) ตอน `Refine`
  - คง `scenesFromShots`, `AssembleHappyWanPrompt` และ `componentContents` ไว้ครบเพื่อ backward compatibility

### 2.4 `contracts/creative-plan.schema.json`
- อัปเดต `description` ของ contract เพื่อระบุว่า Stage 1 `LLM_CREATIVE` return lean subset (`overview`, `visualDirection`, `voiceDirection`, `characters`, `shots`) แล้ว Go backend ทำ deterministic backfill สำหรับ `character`, `referenceMappings` และ `videoPrompt` ก่อน validate และ persist ลง D1

---

## 3. Phase 2 — Non-Blocking `POST /prompt`, Storyboard Grid Speed & Stage 1 Reasoning Tuning (Backend + Worker)

### 3.1 Non-Blocking Storyboard Grid Submit & Async Project Sync (`service.go`, `server.go`)
- ใน `Service.Generate()`:
  - เมื่อ `s.imageGen != nil && len(plan.Shots) > 0` ให้สร้าง `gridReq := BuildStoryboardGridRequest(plan, req.ProductImages, req.CharacterImageURL)`
  - ถ้า `len(gridReq.ImageURLs) > 0`:
    - ตั้ง `plan.StoryboardGridStatus = domain.StoryboardGridGenerating`, `plan.StoryboardGridModel = s.imageGen.ModelName()`, `plan.StoryboardGridError = ""` **ก่อน** เรียก `s.store.SavePlan(plan, components)` **เพียงครั้งเดียว**
    - Lock `s.gridMu` แล้วตั้ง `s.gridAsyncActive[projectID] = true`
    - Launch `go s.submitAndPollStoryboardGridAsync(projectID, gridReq)` แล้ว return `plan` ทันที (0ms wait บน Higgsfield)
  - Inside `submitAndPollStoryboardGridAsync(projectID, gridReq)`:
    1. `defer` ลบ `s.gridAsyncActive[projectID]` ภายใต้ `s.gridMu`
    2. เรียก `s.imageGen.Submit(submitCtx, gridReq)` ด้วย timeout `12s`
    3. หาก `Submit` error หรือไม่มี `ProviderJobID`: อัปเดตลง `latest` plan ภายใต้ `s.gridMu` **เฉพาะเมื่อ** `latest.StoryboardGridStatus == domain.StoryboardGridGenerating && strings.TrimSpace(latest.StoryboardGridJobID) == ""` เป็น `StoryboardGridFailed` พร้อม `error` message (ไม่ทับ concurrent edits ของ user)
    4. หาก `Submit` สำเร็จ: บันทึก `latest.StoryboardGridJobID = job.ProviderJobID` ลง `latest` plan ภายใต้ `s.gridMu` (ไม่ทับ concurrent edits) จากนั้นวน `poll` Higgsfield ทุก `gridPollInterval` (`3s`) จนได้ `succeeded`/`failed` หรือเกิน `gridAsyncTimeout` (`120s`) โดยใช้ `applyStoryboardGridOutcome` (และต้อง poll ผ่าน helper ที่ไม่โดน block ด้วย `gridAsyncActive`)
- ใน `server.go` (`handleGeneratePrompt`):
  - รัน `s.syncProjectLatest(context.WithoutCancel(r.Context()), userID, projectID, plan.Revision, "", "")` ใน background goroutine เพื่อไม่ให้ D1 project sync มาหน่วง HTTP `201` response

### 3.2 Eliminate Double-Polling (`service.go`)
- เพิ่ม fields บน `Service`:
  - `gridAsyncActive map[string]bool`
  - `gridPollLastByProject map[string]time.Time` (initialize ใน `NewServiceWithStore`)
- ใน `SyncStoryboardGrid(ctx, projectID)`:
  - ภายใต้ `s.gridMu`: หาก `s.gridAsyncActive[projectID]` เป็น `true` ให้ **ข้าม** การเรียก Higgsfield `Poll()` ทันที และอ่านคืนเฉพาะ `s.Plan(projectID, 0)` (ให้ background goroutine เป็น single poller)
  - หาก `s.gridAsyncActive[projectID]` เป็น `false` (เช่นหลัง backend restart ขณะ job ยัง `generating`): ทำงานตามเดิมคืออ่าน `s.Plan(projectID, 0)` แล้วคืนทันทีถ้า `StoryboardGridStatus != generating || StoryboardGridJobID == ""` มิฉะนั้น throttle Higgsfield `Poll()` ผ่าน `gridPollLast[jobID]` / `gridPollLastByProject[projectID]`
  - หมายเหตุ: `handleGetPrompt` ยังต้อง return `plan` จาก `s.Plan(projectID, 0)` จึงยังมีการอ่าน D1 1 ครั้งต่อ GET แต่การตัด Higgsfield `Poll()` ซ้ำซ้อนจะกำจัด contention และ double-polling ลงทั้งหมด

### 3.3 Faster Storyboard Grid Request (`storyboard_grid.go`)
- เพิ่ม constant `MaxGridProductImages = 3`
- ใน `BuildStoryboardGridRequest`:
  - Reserve character slots และ scene slot ก่อนเสมอตามเดิม (ห้าม evict character หรือ scene)
  - จำกัดจำนวน product images ที่ส่งเข้า Grid เป็น `min(MaxGridProductImages, maxProducts)` และคง `codeMap` สำหรับ remap `@Image4+` กลับเป็น `@Image1`
- ลด prompt length budgets โดยยังรักษา character/body/product/scene/no-text locks ครบถ้วน:
  - `maxGridPromptRunes = 1800` (จาก `2800`)
  - `maxGridPanelDescRunes = 160` (จาก `240`)
  - `maxGridStyleFieldRunes = 150` (จาก `220`)
  - กระชับข้อความ header ให้สั้นลงโดยไม่ตัดกฎสำคัญ

### 3.4 Per-Stage Reasoning Effort Config (`main.go`, `provider_config.go`, `openai_compat.go`, `worker/src/provider_config.js`, `worker/wrangler.toml`)
- เพิ่ม optional env / config fields สำหรับ Stage 1 creative:
  - Env: `LLM_CREATIVE_REASONING_EFFORT`, `LLM_CREATIVE_MAX_THINKING_TOKENS`
  - Worker `/provider-config`: `llm.creativeReasoningEffort`, `llm.creativeMaxThinkingTokens`
  - Fallback เป็น `LLM_REASONING_EFFORT` / `LLM_MAX_THINKING_TOKENS` เมื่อไม่ได้ตั้งค่าเฉพาะ creative
- Apply กับ `creativeClient` ใน `backend/cmd/api/main.go` และเก็บใน `statestore.ProviderConfig`
- Guard ใน `openai_compat.go`:
  - ห้ามส่ง `reasoning_effort: "none"` ให้ model ที่ขึ้นต้นด้วย `"zai-org/"` (ให้ clamp เป็น `"low"`)
  - เมื่อ `payload.ReasoningEffort == "none"` ให้บังคับ `payload.MaxThinkingTokens = 0` เสมอ (ไม่ส่ง thinking budget ไปขัดกัน)
- อัปเดต `worker/wrangler.toml`:
  - เพิ่ม `LLM_CREATIVE_REASONING_EFFORT = "none"`
  - ปรับ `LLM_MAX_THINKING_TOKENS = "1024"` (สำหรับ Compiler / reasoning calls)
  - คง `LLM_REASONING_EFFORT = "low"`, `LLM_TIMEOUT_SECONDS = "180"`, `LLM_IDLE_TIMEOUT_SECONDS = "45"`

---

## 4. Phase 3 — Frontend `web-v2` Upload & Polling Optimizations

### 4.1 Client-Side Image Optimization (`uploadApi.ts`, `faceHideProcessor.ts`)
- เพิ่ม helper `optimizeImageForUpload(file: Blob | File, contentType: string)` ใน `web-v2/src/features/create_project/uploadApi.ts` (หรือแยก `imageUploadOptimizer.ts` ถ้าสะอาดกว่า):
  - ถ้าอยู่ใน browser (`typeof createImageBitmap !== 'undefined'` หรือ fallback `Image` + canvas) และ **(ด้านยาวสุด > `1280px` หรือ `file.size > 400_000`)** ให้ resize แบบรักษา aspect ratio ให้ด้านยาวสุดไม่เกิน `1280px` แล้ว encode เป็น `image/jpeg` quality `0.85`
  - ถ้า error หรือไม่อยู่ใน browser/test runtime ให้ fallback คืน `{ blob: file, contentType }` เดิมอย่างปลอดภัย
- เรียกใช้ `optimizeImageForUpload` ภายใน `uploadImageViaPresignedUrl` เพื่อให้ product images, character images, scene images และรูปที่เพิ่มใน PromptStudio ได้ประโยชน์อัตโนมัติจากจุดเดียว
- ใน `web-v2/src/features/create_project/faceHideProcessor.ts`:
  - ลด `MAX_OUTPUT_DIMENSION` จาก `1600` -> `1280`
  - ลด `JPEG_QUALITY` จาก `0.92` -> `0.85`

### 4.2 Parallel Pre-Submit Uploads (`CreateProjectScreen.tsx`)
- Refactor ช่วง upload ใน `handleSubmit()` ให้ independent uploads ทำงานพร้อมกันผ่าน `Promise.all` แทน sequential `for`/`await` waterfall:
  - Product images batch
  - Cast members (`Promise.all` รายคน: upload รูป+เสียงของคนนั้นพร้อมกัน แล้วค่อยเรียก `createCharacter` ของคนนั้น)
  - Narrator audio
  - BGM audio
  - Video references batch
  - Scene image
- รักษา exact Thai error messages, blob-to-URL caching refs และ deterministic ordering ของ `resolvedCast` / `resolvedImages` / `resolvedVideoReferences`

### 4.3 PromptStudio Polling & Rendering Polish (`PromptStudioScreen.tsx`, `StoryboardGridCard.tsx`)
- ใน `PromptStudioScreen.tsx`: ตั้ง `checkedProjectKeyRef.current = `${routeProjectId}:${latestPlan.revision}:${latestPlan.stage}:${latestPlan.storyboardGridStatus}`` ทันทีหลัง hydration เรียก `preview.loadPlan(...)` เพื่อไม่ให้ secondary sync `useEffect` ยิง `GET /prompts/latest` ซ้ำอีกรอบทันที
- ใน `StoryboardGridCard.tsx`: ลบ `loading="lazy"` ออกจาก ready grid `<img>` เพื่อให้ browser โหลดและแสดงภาพ Storyboard Grid ทันทีเมื่อพร้อม

---

## 5. Allowed Files / Scope

**Allowed:**
- `backend/internal/adapter/llm/playbooks.go`
- `backend/internal/adapter/llm/prompt_templates.go`
- `backend/internal/adapter/llm/openai_compat.go`
- `backend/internal/adapter/llm/openai_compat_test.go`
- `backend/internal/usecase/prompt/sanitizer.go`
- `backend/internal/usecase/prompt/sanitizer_test.go`
- `backend/internal/usecase/prompt/service.go`
- `backend/internal/usecase/prompt/service_test.go`
- `backend/internal/usecase/prompt/storyboard_grid.go`
- `backend/internal/usecase/prompt/storyboard_grid_test.go`
- `backend/internal/server/server.go`
- `backend/internal/adapter/statestore/provider_config.go`
- `backend/cmd/api/main.go`
- `worker/src/provider_config.js`
- `worker/wrangler.toml`
- `contracts/creative-plan.schema.json`
- `web-v2/src/features/create_project/uploadApi.ts`
- `web-v2/src/features/create_project/uploadApi.test.ts` (new, optional if needed for optimizer test)
- `web-v2/src/features/create_project/faceHideProcessor.ts`
- `web-v2/src/features/create_project/CreateProjectScreen.tsx`
- `web-v2/src/features/prompt_studio/PromptStudioScreen.tsx`
- `web-v2/src/features/prompt_studio/components/StoryboardGridCard.tsx`
- Matching existing `*_test.go` / `*.test.ts` files only when updating assertions impacted by this task

**Forbidden:**
- `web/`
- `app/`
- `extension/`

---

## 6. Testing & Acceptance Criteria

### 6.1 Required Tests
- **`backend/internal/adapter/llm/openai_compat_test.go`:**
  - ตรวจ `creativeCorePrompt` ว่ามี lean 6 keys ครบ และ 7 dropped fields อยู่ใน `FORBIDDEN fields`
  - ตรวจ `zai-org/` model ไม่ได้รับ `reasoning_effort: "none"` (clamp เป็น `"low"`)
  - ตรวจ DeepSeek เมื่อ `reasoning_effort == "none"` จะบังคับ `max_thinking_tokens == 0`
  - ตรวจ Stage 1 (`buildUserPrompt`) ไม่มีคำสั่งเขียน `referenceMappings` ขณะที่ Stage 2 (`buildCompileUserPrompt`) ยังคงมีเมื่อไม่ได้ใช้ Storyboard Grid
- **`backend/internal/usecase/prompt/sanitizer_test.go`:**
  - ทดสอบ lean Stage 1 plan (ไม่มี `character`, `referenceMappings`, `objectInventory`, `performanceDirection`, `soundPolicy`, `cameraGrammar`, `ending`) ผ่าน `SanitizePlan` + `EnforceCastTraitMappings` + `Validate()`
  - ยืนยัน auto-populate `Character`, `Characters[].ImageRef`/`AudioRef` และ default `@Image1..N` / scene mappings (รวม `blur_face` / `crop_head` ignore hints)
  - ยืนยันไม่ overwrite `referenceMappings` ที่ user หรือ full v2.0 plan มีอยู่แล้ว
- **`backend/internal/usecase/prompt/service_test.go`:**
  - อัปเดต `TestStoryboardGridAutoTriggerOnceAndPreservedAcrossEdits` และ `TestStoryboardGridSubmitFailureIsNonFatalAndConcurrentEditPreserved` สำหรับ async submit: ยืนยัน `Generate()` return ทันทีพร้อม `StoryboardGridStatus == "generating"` แม้ `imageGen.Submit` block อยู่บน channel และ converge เป็น `ready`/`failed` โดยไม่ทับ concurrent edits
  - เพิ่ม test ยืนยัน `SyncStoryboardGrid` ไม่ `poll` Higgsfield ซ้ำขณะที่ `gridAsyncActive` เป็น `true` และยัง fallback ไป `poll` ได้เมื่อ `gridAsyncActive` เป็น `false`
- **`backend/internal/usecase/prompt/storyboard_grid_test.go`:**
  - ทดสอบ `MaxGridProductImages = 3` cap (character + scene slots ยังถูก reserve ก่อน, `@Image` remapping ถูกต้อง, prompt length `<= 1800` runes)
- **`web-v2`:**
  - เพิ่ม unit test สำหรับ `optimizeImageForUpload` (fallback / resize path) และ `uploadImageViaPresignedUrl`
  - ยืนยัน existing tests ใน `web-v2` ผ่านทั้งหมด

### 6.2 Mandatory Verification Commands
```bash
cd backend && CGO_ENABLED=0 go test ./...
cd backend && go vet ./...
cd web-v2 && npm test
cd web-v2 && npm run typecheck
cd web-v2 && npm run build
node --test worker/test/*.test.mjs
```

### 6.3 Handoff Report
- เมื่อทำเสร็จ ให้ Copilot เขียนรายงานส่งมอบที่ `docs/handoffs/reports/TASK-LEAN-STAGE1-AND-GRID-SPEED-report.md` โดยระบุสถานะ `READY_FOR_TEST` (หรือ `BLOCKED`), รายการ file ที่แก้/เพิ่ม, ผลรันคำสั่งตรวจสอบจริงทั้งหมด และข้อควรระวัง (ถ้ามี)

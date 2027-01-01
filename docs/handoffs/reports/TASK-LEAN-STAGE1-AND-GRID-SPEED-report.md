# TASK-LEAN-STAGE1-AND-GRID-SPEED Report

- **Status:** `READY_FOR_TEST`
- **Date:** 2027-01-01
- **Task Spec:** [TASK-LEAN-STAGE1-AND-GRID-SPEED.md](file:///Users/atidc/Works/App/AffiliateVideo/docs/handoffs/TASK-LEAN-STAGE1-AND-GRID-SPEED.md)

---

## 1. Summary of Changes

ดำเนินการครบทั้ง 3 Phases ตาม spec โดยรักษา D1 backward compatibility (`schemaVersion "1.4"` และ full `"2.0"`), Stage 2 HappyWan English output quality และ timeout guardrails (`DefaultTotalTimeout = 180s`, `DefaultIdleTimeout = 45s`, `LLM_TIMEOUT_SECONDS = 180`, `LLM_IDLE_TIMEOUT_SECONDS = 45`) ไว้ครบทั้งหมด และไม่ได้แก้ไข `web/`, `app/` หรือ `extension/`

### Phase 1 — Lean Stage 1 Creative Schema & Deterministic Backfill
- [playbooks.go](file:///Users/atidc/Works/App/AffiliateVideo/backend/internal/adapter/llm/playbooks.go)
  - ลด Stage 1 JSON template ใน `creativeCorePrompt` เหลือ 6 top-level keys: `schemaVersion`, `overview`, `visualDirection`, `voiceDirection`, `characters`, `shots`
  - เพิ่ม 7 dropped fields (`character`, `referenceMappings`, `objectInventory`, `performanceDirection`, `soundPolicy`, `cameraGrammar`, `ending`) ใน `FORBIDDEN fields`
  - ตัดย่อหน้าอธิบาย `referenceMappings` ออกจาก `creativeCorePrompt` แต่คง rules ด้าน screenplay, pacing, safety, factuality, no stray props (พร้อม user brief override), และ no on-frame text ครบ
  - ปรับ `creativeFormatExemplar` (เปลี่ยน `soundPolicy` เป็น `voiceDirection` ใน `visual_rhythm` exemplar และตัด `role` ออกจาก `dialogue_skit` exemplar)
  - เพิ่ม rule ใน `compilerCorePrompt` บังคับ Stage 2 Compiler synthesize technical fields ทั้งหมดเป็น pure English จาก lean Stage 1 input
- [prompt_templates.go](file:///Users/atidc/Works/App/AffiliateVideo/backend/internal/adapter/llm/prompt_templates.go)
  - ปรับ `castAndClipAudioLines(productImages, cast, ca, includeImageRefMappings, includeAudioRefMappings)`, `videoRefLines(refs, forCompiler)`, และ `audioRefLines(primaryURL, secondaryURL, voiceMode, forCompiler)` ให้ตัดคำสั่งเขียน `referenceMappings` ใน Stage 1 (และตัด `@ImageN` mapping clause ใน Stage 2 Storyboard Grid mode) แต่คงไว้ครบใน Stage 2 non-grid compile
  - อัปเดตบรรทัดท้ายของ `buildUserPrompt` ทั้ง fresh และ feedback branch ให้ระบุ lean 6-key schema
- [sanitizer.go](file:///Users/atidc/Works/App/AffiliateVideo/backend/internal/usecase/prompt/sanitizer.go)
  - เพิ่ม deterministic `p.Character` backfill เมื่อว่าง: `summarizeCharacters` -> `summarizeCast` -> hands-only fallback (TH/EN ตาม stage)
  - เพิ่ม `backfillCharacterRefsFromCast` เพื่อเติม `Characters[].ImageRef` / `AudioRef` ที่ยังว่างตามลำดับ `@ImageN` / `@AudioN` จริง (เคารพ `offscreen` และ `noSpeech`, ไม่ทับค่าที่มีอยู่แล้ว)
  - เพิ่ม `populateDefaultImageMappings` (ทำงานเมื่อ `ReferenceCount > 0 && !CompiledWithStoryboardGrid`) เติม default `@Image1..productCount` พร้อม ignore hint สำหรับ `crop_head` / `blur_face` และ default scene mapping โดยไม่ overwrite entry ที่มีอยู่แล้ว
- [creative-plan.schema.json](file:///Users/atidc/Works/App/AffiliateVideo/contracts/creative-plan.schema.json)
  - อัปเดต `description` อธิบาย lean Stage 1 output, deterministic Go backend backfill และ Stage 2 synthesis

### Phase 2 — Non-Blocking `POST /prompt`, Storyboard Grid Speed & Per-Stage Reasoning Config
- [service.go](file:///Users/atidc/Works/App/AffiliateVideo/backend/internal/usecase/prompt/service.go)
  - เพิ่ม `gridAsyncActive` และ `gridPollLastByProject` บน `Service`
  - ใน `Generate()` ตั้ง `StoryboardGridStatus = "generating"` และ `StoryboardGridModel` ก่อน `SavePlan` เพียงครั้งเดียว แล้ว launch `submitAndPollStoryboardGridAsync` ใน background goroutine โดย return `plan` ทันที (0ms wait บน Higgsfield)
  - `submitAndPollStoryboardGridAsync` ทำ `Submit` (timeout `12s`), บันทึก `StoryboardGridJobID` หรือ `StoryboardGridFailed` เฉพาะเมื่อ `latest.StoryboardGridStatus == "generating" && latest.StoryboardGridJobID == ""` (ไม่ทับ concurrent edits), จากนั้น poll ผ่าน `pollStoryboardGridLoop` / `pollStoryboardGridOnce`
  - `SyncStoryboardGrid` ข้ามการ poll Higgsfield ทันทีเมื่อ `gridAsyncActive[projectID]` เป็น `true` และ fallback ไป poll (throttled ทั้ง per-job และ per-project) เมื่อ `false`
- [server.go](file:///Users/atidc/Works/App/AffiliateVideo/backend/internal/server/server.go)
  - รัน `syncProjectLatest` ใน background goroutine ด้วย `context.WithoutCancel(r.Context())` เพื่อไม่ให้ D1 sync หน่วง HTTP `201`
- [storyboard_grid.go](file:///Users/atidc/Works/App/AffiliateVideo/backend/internal/usecase/prompt/storyboard_grid.go)
  - เพิ่ม `MaxGridProductImages = 3` (ยังคง reserve character และ scene slots ก่อน และ remap `@Image` index อัตโนมัติ)
  - ลด prompt length budgets: `maxGridPromptRunes = 1800`, `maxGridPanelDescRunes = 160`, `minGridPanelDescRunes = 70`, `maxGridStyleFieldRunes = 150` พร้อม compact fallback ให้ทุก panel อยู่ครบใน `1800` runes
- [openai_compat.go](file:///Users/atidc/Works/App/AffiliateVideo/backend/internal/adapter/llm/openai_compat.go)
  - เพิ่ม `applyReasoningGuards(model, &payload)` เรียกใน `GenerateVideoPromptPlan`, `CheckPromptQA`, และ `CompileHappyWanPrompt`: clamp `reasoning_effort: "none"` -> `"low"` สำหรับ `zai-org/*` และบังคับ `max_thinking_tokens = 0` เมื่อ `reasoning_effort == "none"`
- [provider_config.go](file:///Users/atidc/Works/App/AffiliateVideo/backend/internal/adapter/statestore/provider_config.go), [main.go](file:///Users/atidc/Works/App/AffiliateVideo/backend/cmd/api/main.go), [provider_config.js](file:///Users/atidc/Works/App/AffiliateVideo/worker/src/provider_config.js), [wrangler.toml](file:///Users/atidc/Works/App/AffiliateVideo/worker/wrangler.toml)
  - เพิ่ม config `LLM_CREATIVE_REASONING_EFFORT` (`creativeReasoningEffort`) และ `LLM_CREATIVE_MAX_THINKING_TOKENS` (`creativeMaxThinkingTokens`) พร้อม fallback ไป global vars
  - ตั้งค่า `LLM_CREATIVE_REASONING_EFFORT = "none"` และปรับ `LLM_MAX_THINKING_TOKENS = "1024"` ใน `worker/wrangler.toml` (คง `LLM_REASONING_EFFORT = "low"`, `LLM_TIMEOUT_SECONDS = "180"`, `LLM_IDLE_TIMEOUT_SECONDS = "45"`)

### Phase 3 — Frontend `web-v2` Upload & Polling Optimizations
- [uploadApi.ts](file:///Users/atidc/Works/App/AffiliateVideo/web-v2/src/features/create_project/uploadApi.ts)
  - เพิ่ม `optimizeImageForUpload(file, contentType)`: ถ้าอยู่ใน browser และด้านยาวสุด > `1280px` หรือ size > `400_000` bytes จะ resize รักษา aspect ratio และ encode เป็น `image/jpeg` quality `0.85` (รองพื้นขาวกัน PNG โปร่งใสดำ) พร้อม safe fallback
  - เรียกใช้ใน `uploadImageViaPresignedUrl` เพื่อให้ทุก flow การ upload รูปได้ประโยชน์จากจุดเดียว
- [faceHideProcessor.ts](file:///Users/atidc/Works/App/AffiliateVideo/web-v2/src/features/create_project/faceHideProcessor.ts)
  - ลด `MAX_OUTPUT_DIMENSION` จาก `1600` -> `1280` และ `JPEG_QUALITY` จาก `0.92` -> `0.85`
- [CreateProjectScreen.tsx](file:///Users/atidc/Works/App/AffiliateVideo/web-v2/src/features/create_project/CreateProjectScreen.tsx)
  - Refactor `handleSubmit()` ให้ upload ทั้ง 6 กลุ่ม (product images, cast members [image+audio ต่อคนขนานกันแล้วค่อย `createCharacter`], narrator audio, BGM audio, video refs, scene image) ทำงานพร้อมกันด้วย `Promise.all` โดยคง Thai error messages, cache refs และลำดับ array เดิม
- [PromptStudioScreen.tsx](file:///Users/atidc/Works/App/AffiliateVideo/web-v2/src/features/prompt_studio/PromptStudioScreen.tsx)
  - ตั้ง `checkedProjectKeyRef.current` ทันทีก่อน `preview.loadPlan(...)` หลัง hydration เพื่อกัน duplicate `GET /prompts/latest`
- [StoryboardGridCard.tsx](file:///Users/atidc/Works/App/AffiliateVideo/web-v2/src/features/prompt_studio/components/StoryboardGridCard.tsx)
  - ลบ `loading="lazy"` ออกจาก ready grid `<img>`

### Tests Added / Updated
- [openai_compat_test.go](file:///Users/atidc/Works/App/AffiliateVideo/backend/internal/adapter/llm/openai_compat_test.go): ตรวจ lean 6 keys + 7 forbidden fields, `zai-org/*` clamp, DeepSeek `none` -> `max_thinking_tokens = 0`, และการแยก `referenceMappings` directive ระหว่าง Stage 1 / Stage 2 / Grid mode
- [sanitizer_test.go](file:///Users/atidc/Works/App/AffiliateVideo/backend/internal/usecase/prompt/sanitizer_test.go): เพิ่ม `TestSanitizePlanLeanStage1Backfill`
- [service_test.go](file:///Users/atidc/Works/App/AffiliateVideo/backend/internal/usecase/prompt/service_test.go): อัปเดต `TestEditComponentReferenceMapping`, `TestStoryboardGridAutoTriggerOnceAndPreservedAcrossEdits`, `TestStoryboardGridSubmitFailureIsNonFatalAndConcurrentEditPreserved` (channel-gated async submit) และเพิ่ม `TestSyncStoryboardGridSkipsPollWhenAsyncActiveAndFallsBackOtherwise`
- [storyboard_grid_test.go](file:///Users/atidc/Works/App/AffiliateVideo/backend/internal/usecase/prompt/storyboard_grid_test.go): อัปเดต Slot cap tests และเพิ่ม `TestBuildStoryboardGridRequestCapsProductImagesAtThreeAndPromptAt1800`
- [state.test.mjs](file:///Users/atidc/Works/App/AffiliateVideo/worker/test/state.test.mjs): ตรวจ `creativeReasoningEffort` และ `creativeMaxThinkingTokens` ใน `/provider-config`
- [uploadApi.test.ts](file:///Users/atidc/Works/App/AffiliateVideo/web-v2/src/features/create_project/uploadApi.test.ts) (new): ทดสอบ `optimizeImageForUpload` (non-DOM fallback, small passthrough, resize+JPEG 0.85, decode error fallback) และ `uploadImageViaPresignedUrl`

---

## 2. Verification Results

1. **Backend (`go test` + `go vet`):**
   - Command: `cd /Users/atidc/Works/App/AffiliateVideo/backend && CGO_ENABLED=0 go test ./... && go vet ./...`
   - Result: **exit code 0** (หมายเหตุ: รอบแรกใน sandbox ติด `dial tcp 127.0.0.1` ของ `httptest` จึงรันซ้ำนอก sandbox; ทุก package ผ่าน รวม `internal/adapter/image` 0.697s, `internal/adapter/llm` 4.767s, `internal/adapter/statestore` 0.703s, `internal/server` 0.800s, `internal/usecase/prompt` cached ok)
2. **Web v2 (`npm test` + `npm run typecheck` + `npm run build`):**
   - Command: `cd /Users/atidc/Works/App/AffiliateVideo/web-v2 && npm test && npm run typecheck && npm run build`
   - Result: **exit code 0**
     - `vitest run`: **22 passed (22)** test files, **200 passed (200)** tests (`2.18s`)
     - `tsc --noEmit`: passed cleanly
     - `tsc -b && vite build`: built in `948ms` (`dist/assets/index-CxNGAbqL.css` 141.99 kB, `dist/assets/vision_bundle-DFIaFnVy.js` 168.23 kB, `dist/assets/index-C917rk7q.js` 579.38 kB; pre-existing >500 kB chunk warning)
3. **Worker (`node --test`):**
   - Command: `cd /Users/atidc/Works/App/AffiliateVideo && node --test worker/test/*.test.mjs`
   - Result: **exit code 0** — **23 passed, 0 failed** (`173.17ms`)

---

## 3. Risks & Notes
- `go test -race ./internal/usecase/prompt/...` ไม่ได้รันต่อเพราะใน macOS sandbox ติด `dyld: missing LC_UUID load command` ของ race binary (แต่ standard `CGO_ENABLED=0 go test ./...` ผ่านครบ)
- `worker/wrangler.toml` และ `worker/src/provider_config.js` ต้อง deploy ขึ้น Cloudflare Worker และ restart Go backend เพื่อให้ `LLM_CREATIVE_REASONING_EFFORT = "none"` และ `LLM_MAX_THINKING_TOKENS = "1024"` มีผลจริงใน environment ที่ใช้งาน
- แนะนำทำ E2E QA เพิ่มเติมก่อนเปลี่ยนสถานะเป็น `DONE`:
  1. สร้างโปรเจกต์ใหม่จาก `web-v2` ที่มีรูปหลายใบ + Cast + Audio + Video Ref + Scene แล้ววัด latency ของปุ่ม “ให้ AI เขียนบท” และ Storyboard Grid
  2. ตรวจ JSON plan ของ Stage 1 ที่ได้จาก Deploy.com ว่าเหลือ lean 6 keys และ backfill `character` / `referenceMappings` แสดงผลครบใน UI v2 “จัดการ ›” sheet
  3. ตรวจ Stage 2 Compiled English prompt ว่ายังมี `performanceDirection`, `soundPolicy`, `cameraGrammar`, `ending`, `objectInventory`, และ `referenceMappings` ครบ

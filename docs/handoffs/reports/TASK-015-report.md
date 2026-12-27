# TASK-015 Handoff Report — HappyWan-Native Schema v2.0, Go Prompt Assembler, Cost/Quality Tuning & 1:1 UI Alignment

- **Task ID:** `TASK-015`
- **Status:** `DONE` (ผ่าน QA หลัง Fix Round 1 โดย Antigravity — 2026-12-26)
- **Date:** 2026-12-26
- **Task File:** `docs/handoffs/TASK-015.md`
- **Prompt Guide Contract:** `contracts/provider/happywan-prompt-guide.md`

---

## 1. Changed Files

### สร้างใหม่ (Create)

| ไฟล์ | สรุป |
|---|---|
| `backend/internal/usecase/creative/assembler.go` | `AssembleHappyWanPrompt(p)` ประกอบ `videoPrompt` แบบ deterministic ตาม guide §3 ครบทั้ง 6 sections (`[OVERVIEW]`, `[REFERENCE MAPPING]`, `[OVERALL SETUP]`, `[SHOT N (s–es) — TAG]`, `[OBJECT & PHYSICS LOCKS]`, `[ACTION-SPEECH LOCK]`, `[NEGATIVE PROMPT]`); `scenesFromShots(shots, fallbackAudio)` mirror shots → legacy `StoryboardScene` (duration round → clamp `[2..45]`, `scene-NN` id) |
| `docs/handoffs/reports/TASK-015-report.md` | รายงานฉบับนี้ |

### แก้ไข (Modified)

| ไฟล์ | สรุป |
|---|---|
| `contracts/creative-plan.schema.json` | `const: "2.0"`; required ลดเหลือ slim core (schemaVersion, projectId, productTitle, revision, product, character, visualDirection, videoPrompt, status, createdAt); เพิ่ม `overview`, `referenceMappings`, `imageAlerts`, `objectInventory`, `shots`, `targetDurationSeconds`, `referenceCount`; legacy fields (`audience/hook/script/audio/cta/rationale/scenes`) เป็น optional + backward-compat note ใน description |
| `backend/internal/domain/creative.go` | `CreativePlanSchemaVersion = "2.0"` + `LegacyCreativePlanSchemaVersion = "1.4"`; structs ใหม่ `ReferenceMapping`, `ImageAlert`, `PromptShot`; `CreativePlan` เพิ่ม 7 fields ใหม่ (`omitempty`); legacy fields เป็น `omitempty` |
| `backend/internal/domain/creative_validate.go` | `Validate()` แยก `validateV2()` (require projectId, revision≥1, status, overview หรือ concept, visual, character, videoPrompt, shots≥1; shot: index≥1, startSec≥0, endSec>startSec, action, camera — **ไม่** require legacy fields) และ `validateLegacy()` (กฎ v1.4 เดิมครบ) |
| `backend/internal/domain/creative_test.go` | fixture `validPlan()` เป็น v2.0 slim + `validLegacyPlan()`; tests ใหม่: `TestLegacyCreativePlanValid`, `TestV2PlanDoesNotRequireLegacyFields`, `TestLegacyCreativePlanValidationErrors`, v2.0 invalid cases (shot timing/index/action/camera); `TestCreativePlanMatchesContractSchema` ผ่านกับ `"2.0"` |
| `backend/internal/adapter/llm/client.go` | `CreativeRequest` เพิ่ม `DurationSeconds`, `CharacterImageURL`, `IsRefine` |
| `backend/internal/adapter/llm/prompt_templates.go` | `systemPrompt` ใหม่ 100% static: slim v2.0 schema + FORBIDDEN fields + HappyWan cheat sheet (One-Job-Per-Reference, timed shots, Thai dialogue ≤4–5 chars/sec, concrete micro-actions, 1 character default, imageAlerts, no on-frame text); `buildUserPrompt`: refine → สั่งแก้เฉพาะจุด, create → `Target duration: Ns (shots)` + `@Image1..N` labels + character sheet label; `suggestedShotCount()` |
| `backend/internal/adapter/llm/openai_compat.go` | `buildUserMessages`: ทุกรูปมี text label `@ImageN (Product reference #N):` นำหน้า + character sheet `@Image{len(ProductImages)+1} (Character sheet reference):` (cap 3 product images คงเดิม); `GenerateCreativePlan`: เมื่อ `IsRefine` → GLM (`zai-org/*`) ใช้ `reasoning_effort: "low"`, อื่น ๆ `"none"` + omit `max_thinking_tokens` |
| `backend/internal/adapter/llm/openai_compat_test.go` | อัปเดต system-prompt assertions เป็น v2.0 + `Target duration: 15s`; `TestOpenAICompatMultimodalImages` ตรวจ labels ครบ 7 parts; เพิ่ม `TestOpenAICompatRefineReasoningSettings` (DeepSeek none / GLM low) และ `TestOpenAICompatUserPromptTargetDuration` (30s → 5-6 shots) |
| `backend/internal/usecase/creative/service.go` | `Generate`: normalize targetDuration (clamp 2–45, default 15), refCount จริง (+1 เมื่อมี character sheet), `normalizePlanVersion` (shots โดยไม่มี schemaVersion → 2.0), mirror `Concept ← Overview`, `Scenes ← scenesFromShots`, **`VideoPrompt = AssembleHappyWanPrompt(plan)` เสมอ**; `Refine`: `slimPlanJSON` (struct เฉพาะ — ตัด videoPrompt/legacy bloat ออกจาก JSON จริง), ส่ง `IsRefine: true` + `DurationSeconds: latest.TargetDurationSec`, preserve `TargetDurationSec`/`ReferenceCount`/`ImageAlerts`, re-assemble videoPrompt; `CheckPromptQA`: `refCount = plan.ReferenceCount` fallback `len(plan.ReferenceMappings)` (แก้บั๊ก `len(plan.Product.Facts)`) |
| `backend/internal/usecase/creative/service_test.go` | fixture v2.0 (2 shots + mappings + alerts + inventory); tests ใหม่: `TestGenerateAssemblesHappyWanPrompt` (ตรวจ section ครบ), `TestGenerateLegacyPlanStillWorks`, `TestRefineSendsSlimCurrentPlanAndReassembles` (captureLLM ตรวจ CurrentPlan ไม่มี bloat + IsRefine + DurationSeconds), `TestCheckPromptQAUsesRealReferenceCount` |
| `backend/internal/server/server.go` | `creativePreviewRequest` เพิ่ม `durationSeconds`, `characterImageUrl` + forward เข้า `llm.CreativeRequest` |
| `worker/wrangler.toml` | `LLM_FREQUENCY_PENALTY = "0.05"`, `LLM_PRESENCE_PENALTY = "0.05"`, `LLM_TEMPERATURE = "0.6"` (vars อื่นจาก TASK-014 คงเดิม) |
| `web/src/features/creative_preview/creativePlan.ts` | types `ReferenceMapping`, `ImageAlert`, `PromptShot`; `CreativePlan` เพิ่ม 7 fields; `creativePlanFromJson` parse ปลอดภัย (fallback `overview ← concept`, default arrays, clamp targetDuration 2–45 ไม่งั้น 0); `mockCreativePlan` เพิ่ม fields เป็นค่าว่าง |
| `web/src/features/creative_preview/creativeRepository.ts` | `GeneratePreviewInput` เพิ่ม `durationSeconds?`, `characterImageUrl?` + ส่งใน body เมื่อ set |
| `web/src/features/creative_preview/CreativePreviewContext.tsx` | `loadPlan`/`completePreview` ใช้ `plan.targetDurationSeconds` (2–45) แทน hardcode 15 |
| `web/src/features/creative_preview/CreativePreviewScreen.tsx` | `effectiveShots`: parsed.shots → plan.shots (map เป็น ParsedShot) → buildShotsFromScenes; Overview prefer `plan.overview → parsed.overview → plan.concept`; `ReferenceMappingBar` รับ `plan.referenceMappings` (preferred) + `imageAlerts`; wire `onAutoFixAll` → `startRefine` รวมทุก issue ในรอบเดียว |
| `web/src/features/creative_preview/components/ReferenceMappingBar.tsx` | prop `imageAlerts?: ImageAlert[]` + warning callout strip (`code`, `issue`, `advice`) เหนือ ref grid |
| `web/src/features/creative_preview/components/PromptPreflightQaCard.tsx` | prop `onAutoFixAll?`; นับ actionable issues (Layer 1 `!== 'info'` + Layer 2 `!== 'pass'`) เมื่อ ≥ 2 แสดงปุ่ม `"ให้ AI แก้ทุกจุดในรอบเดียว"` ใน QA header |
| `web/src/features/creative_preview/creativePlan.test.ts` | tests: parse v2.0 ครบทุก field, parse legacy v1.4 ปลอดภัย, clamp targetDuration |
| `web/src/features/creative_preview/creativeRepository.test.ts` | test ส่ง `durationSeconds` + `characterImageUrl` (spy `api.post`) |
| `web/src/features/creative_preview/parser/happyWanPromptParser.test.ts` | test parse assembled prompt ตาม guide §3 (`parsedOk === true`, `@Image1` retain/ignore, shot dialogue/action/camera/audio ครบ 2 shots) |
| `web/src/features/product_input/ProductInputScreen.tsx` | state `targetDuration` (default 15); duration pill selector (10/15/20/30 วินาที) ใน right aside เหนือปุ่ม "สร้าง Video Prompt"; ส่ง `durationSeconds` + `characterImageUrl` ใน `generatePreview()`; `preview.setGenerationSettings(targetDuration, resolution)` ตอน submit |
| `web/src/styles/product-flow.css` | `.duration-pills` / `.duration-pill` / `.duration-pill--active` (design tokens เดิม) — **ไม่แตะ** `top: 5.5rem` ของ `.product-input-side`/`.sync-card` |
| `web/src/styles/studio.css` | `.studio-image-alerts*` (warning callout) + `.studio-qa__actions` |

---

## 2. Sample Assembled HappyWan `videoPrompt` (จาก unit test จริง)

```text
[OVERVIEW]
9:16 vertical short-form affiliate video (15s total, 2 shots, generate_audio enabled).
โมเมนต์เช้าที่ดูแลตัวเองด้วยเซรั่มอย่างเป็นธรรมชาติ

[REFERENCE MAPPING]
- @Image1:
  Role: Product reference
  Retain: Exact bottle shape, color, and authentic logo
  Ignore: Discount badges and store background

[OVERALL SETUP]
warm bedroom light, cream and green palette, gentle handheld camera
Character Lock: young Thai woman, natural makeup, cream knit top

[SHOT 1 (0.0–5.0s) — HOOK]
- Action: She pulls the curtain open, morning light hits her face, then she picks up the serum bottle from the desk with her right hand
- Camera: Medium close-up, slow push-in
- Dialogue: เช้านี้ผิวดูสดใสขึ้นเยอะ
- Audio: Soft morning ambience with gentle acoustic guitar

[SHOT 2 (5.0–10.0s) — PRODUCT]
- Action: She dispenses one drop of serum onto her fingertip and dabs it on her cheek, bottle label facing the camera
- Camera: Product close-up, gentle pan following the hand
- Dialogue: เนื้อบางเบา ซึมไวมาก
- Audio: Liquid drop SFX, calm BGM continues

[OBJECT & PHYSICS LOCKS]
- 1x serum bottle (@Image1): starts on desk, held in shot 2, ends on desk
- Obey real-world gravity, contact points, weight transfer, and hinge/liquid physics.
- No spawning, duplicating, morphing, or teleporting objects; each shot's end state matches the next shot's start state.
- Maintain identical character face, hair, wardrobe, and product geometry/colors across all shots.

[ACTION-SPEECH LOCK]
- Characters never speak while food, liquid, utensils, or objects cover the mouth.
- Spoken dialogue language: natural Thai matching each shot's Dialogue line (synchronized native audio).

[NEGATIVE PROMPT]
- No on-frame subtitles, captions, UI overlays, watermarks, price tags, promo badges, or invented logos.
- No extra unreferenced characters, distorted hands/limbs, floating objects, or wardrobe swaps.
```

Parser test ยืนยัน output นี้ `parsedOk === true` และดึง dialogue/action/camera/audio ครบทุก shot

---

## 3. Commands Executed & Actual Output

```text
$ cd backend && go build ./... && go vet ./...            → ผ่าน
$ cd backend && CGO_ENABLED=0 go test -count=1 ./...      → ok ทุก 13 packages
$ node --test worker/test/*.test.mjs                      → tests 16, pass 16, fail 0
$ cd web && npm test                                      → Test Files 10 passed, Tests 86 passed
$ cd web && npm run typecheck                             → ผ่าน (tsc --noEmit ไม่มี error)
$ cd web && npm run build                                 → ✓ built in 714ms
$ git diff --stat web/package.json backend/go.mod         → (ว่าง — ไม่มี dependency เปลี่ยน)
$ gofmt -l (ไฟล์ที่แก้ใน task นี้)                         → สะอาด
```

---

## 4. Acceptance Criteria Checklist

1. [x] Guide contract มีอยู่และตรงกับ Go assembler + parser (มี test ครอบ 2 ฝั่ง)
2. [x] LLM ได้ slim v2.0 JSON; Go assemble `videoPrompt` เสมอ (ไม่เชื่อ LLM-written videoPrompt)
3. [x] Plan v1.4 ใน D1 ยัง validate (`validateLegacy`) และ render ได้ (web parse fallback + `TestGenerateLegacyPlanStillWorks`)
4. [x] Multimodal labels `@Image1..N` + character sheet label; duration selector บน `/create` ส่งถึง LLM
5. [x] Refine ส่ง slim CurrentPlan + `reasoning_effort: "none"` (GLM: `"low"`) + omit `max_thinking_tokens`
6. [x] `CheckPromptQA` ใช้ `ReferenceCount` จริง
7. [x] `wrangler.toml` penalties 0.05/0.05 + temperature 0.6
8. [x] UI แสดง `imageAlerts` (฿0), prefer structured `referenceMappings`, ปุ่ม `"ให้ AI แก้ทุกจุดในรอบเดียว"` เมื่อ ≥ 2 issues
9. [x] `top: 5.5rem` คงเดิม, ไม่มี dependency ใหม่

---

## 5. Risks / Edge Cases / Follow-ups

1. **`componentContents` ยังเก็บ legacy component kinds** (`audience`, `hook`, `script`, `cta`) ที่ v2.0 เป็น string ว่าง — component เปล่าถูกเก็บลง store ต่อ (EditComponent ยังใช้ได้ทุก kind เดิม) ถ้า QA อยากซ่อน component เปล่าใน UI ให้เป็น follow-up
2. **`scenesFromShots` ใส่ `OnScreenText: ""` และ `R2VPrompt = action`** — legacy `StoryboardScene` ต้องมีค่า (validate ของ v1.4 ไม่ถูกเรียกกับ plan v2.0 จึงปลอดภัย) แต่ถ้ามี caller ที่อ่าน `R2VPrompt` ต่อ scene จะได้ action text แทน
3. **Image label numbering:** เมื่อผู้ใช้เลือก > 3 รูป LLM เห็นเฉพาะ 3 รูปแรก (vision cap) แต่ label ของ character sheet ใช้ `len(ProductImages)+1` เพื่อให้ `@ImageN` ตรงกับลำดับที่ผู้ใช้เลือก — `referenceMappings` ที่ LLM คืนอาจมี code ถึง `@Image{N+1}` ในขณะที่ vision ได้แค่ 3+1 รูป (ตาม spec 3.3 ที่ระบุไว้)
4. **`Refine` กับ plan v1.4 เก่า** ยังส่ง full JSON แบบเดิม (ไม่ slim) เพราะไม่มี shots — ถ้า LLM ตอบกลับเป็น v2.0 จะถูก normalize ตาม `normalizePlanVersion`
5. **ไม่ได้รัน `wrangler deploy`** (Out of Scope) — ค่า tuning ใหม่มีผลหลังผู้ใช้ deploy เอง; อย่าลืมเช็ค `.env` override ก่อนทดสอบ (Post-QA step 1)
6. **Live E2E กับ DeepSeek จริงยังไม่ได้รัน** (endpoint ใน `.env` เครื่องนี้ตอบ 400 ตามที่รายงานใน TASK-014) — ควรทดสอบตาม Post-QA Manual Steps หลัง deploy worker

---

## 6. QA Fix Round 1 & Sign-off (Antigravity — 2026-12-26)

ตามที่ Product Owner อนุมัติให้ Antigravity ช่วยแก้ issue จาก Code Review โดยตรง แก้ครบทั้ง 3 จุดแล้ว:

### รายการแก้ไข
1. **`QA-BUG-1` — ทำให้ `slimPlanJSON` กระชับจริง + `normalizePlanVersion` & non-blank `refCount` (`backend/internal/usecase/creative/service.go`, `service_test.go`):**
   - ตัด `Concept`, `Product`, และ `Scenes` ออกจาก `slimPlanJSON` ให้ `Refine` ส่งเฉพาะ `schemaVersion`, `overview`, `visualDirection`, `character`, `referenceMappings`, `imageAlerts`, `objectInventory`, `shots`, และ `targetDurationSeconds`
   - ปรับ `refCount` ใน `Generate` ให้นับเฉพาะ non-blank URL ใน `req.ProductImages` (+1 เมื่อมี `CharacterImageURL`)
   - ปรับ `normalizePlanVersion` ให้ infer `1.4` เมื่อไม่มี `schemaVersion` และมีเฉพาะ `Scenes` โดยไม่มี `Shots`
   - เพิ่ม assertion ใน `TestRefineSendsSlimCurrentPlanAndReassembles` ตรวจว่า `CurrentPlan` ไม่มี `"scenes"`, `"concept"`, `"product"`, `"videoPrompt"`
2. **`QA-BUG-2` — Character Sheet `@ImageN` thumbnail & Layer 1 lint false-warning (`promptLint.ts`, `promptLint.test.ts`, `CreativePreviewScreen.tsx`):**
   - เพิ่ม `hasCharacterImage?: boolean` ใน `runPromptLint` เพื่อไม่เตือน `image_tag_bounds` ผิดเมื่อ prompt อ้างถึง character sheet slot (`@Image{productCount+1}`) ขณะที่ `reference_quota` ยังคุม `1..49` รูปสินค้าเหมือนเดิม
   - เพิ่ม `mappingImages` (`useMemo` เหนือ early returns) ต่อ `characterImageUrl` ท้าย `referenceImages` แล้วส่งเข้า `ReferenceMappingBar`
   - เพิ่ม unit test ตรวจ `@Image3` (ผ่าน) และ `@Image4` (เตือน) เมื่อมี 2 รูปสินค้า + 1 character sheet
3. **`QA-BUG-3` — นับเฉพาะ non-blank `ProductImages` สำหรับ label character sheet (`openai_compat.go`, `prompt_templates.go`):**
   - เพิ่ม helper `countNonBlank(req.ProductImages)` แล้วใช้ร่วมกันทั้งใน `buildUserMessages` และ `buildUserPrompt` เพื่อไม่ให้ index `@ImageN` กระโดดเมื่อมี string ว่างปน

### ผลรัน Verification หลังแก้ไข
```text
$ cd backend && CGO_ENABLED=0 go test -count=1 ./... && go vet ./...  → PASS (13 packages ที่มี test + go vet สะอาด)
$ node --test worker/test/*.test.mjs                                   → PASS (16/16)
$ cd web && npm test && npm run typecheck && npm run build             → PASS (10 files, 87/87 tests; built in 657ms)
$ git diff --stat web/package.json backend/go.mod                      → (ว่าง — ไม่มี dependency เปลี่ยน)
```

**QA Verdict:** `DONE` (พร้อมให้ User ทำ Post-QA manual steps ใน `TASK-015.md` §8: ตรวจ `.env`, `cd worker && npx wrangler deploy`, restart Backend และ test generate จริง)

# TASK-015 — HappyWan-Native Schema v2.0, Go Prompt Assembler, Cost/Quality Tuning & 1:1 UI Alignment

- **Status:** `DONE`
- **Owner:** GitHub Copilot (Implementation Engineer)
- **Reviewer:** Antigravity (PM / BA / SA / UX-UI / QA)
- **Depends on:** `TASK-014` (`DONE`)
- **Report path:** `docs/handoffs/reports/TASK-015-report.md`
- **Prompt Guide contract:** `contracts/provider/happywan-prompt-guide.md`
- **Provider contracts:** `contracts/provider/higgsfield.md`, `contracts/provider/deploy.md`
- **Logging reference:** `docs/LOGGING.md` (`source` + human-readable `msg`, no `event` field)

---

## 1. Objective

Observed issues on real DeepSeek V4.1 Flash output:
1. **Prompt format mismatch:** `videoPrompt` had zero `@Image1..N` tags, no timestamps (`S1 (hook):`), and suppressed spoken Thai dialogue (`characters never speak on camera`) despite HappyWan `generate_audio: true`.
2. **Severe output bloat (~60% wasted):** Legacy schema `1.4` forced the LLM to write 9 unused/duplicated fields (`audience`, `hook`, `script`, `cta`, `rationale`, `product.facts/unknowns`, `onScreenText`, `r2vPrompt`) AND rewrite all shots inside `videoPrompt`.
3. **Thai spelling corruption:** `LLM_FREQUENCY_PENALTY = "0.3"` penalized common Thai tokens (`"พอร์ทิป"`, `"คล้ำคอ"`, `"ยือทั้งเตียง"`, `"พนังพิง"`).
4. **Missing duration & image labels:** Neither `durationSeconds` nor `@Image1..N` image labels were passed to the LLM; `CheckPromptQA` passed `len(plan.Product.Facts)` instead of the real image count.
5. **Refine waste:** `Refine` re-sent the full bloated JSON with `reasoning_effort=low` + `max_thinking_tokens`.

This task moves the system to **HappyWan-Native Schema v2.0** where the LLM outputs one slim JSON matching the UI 1:1, **Go deterministically assembles `videoPrompt`** per `contracts/provider/happywan-prompt-guide.md`, and the Web UI exposes `durationSeconds`, `imageAlerts`, `referenceMappings`, and batch `"ให้ AI แก้ทุกจุดในรอบเดียว"`.

---

## 2. Allowed Files / Scope

### Modify
- `contracts/creative-plan.schema.json`
- `backend/internal/domain/creative.go`
- `backend/internal/domain/creative_validate.go`
- `backend/internal/domain/creative_test.go`
- `backend/internal/adapter/llm/client.go`
- `backend/internal/adapter/llm/prompt_templates.go`
- `backend/internal/adapter/llm/openai_compat.go`
- `backend/internal/adapter/llm/openai_compat_test.go`
- `backend/internal/usecase/creative/service.go`
- `backend/internal/usecase/creative/service_test.go`
- `backend/internal/server/server.go`
- `backend/internal/server/creative_test.go` (only if fixture updates are needed)
- `worker/wrangler.toml`
- `web/src/features/creative_preview/creativePlan.ts`
- `web/src/features/creative_preview/creativePlan.test.ts`
- `web/src/features/creative_preview/creativeRepository.ts`
- `web/src/features/creative_preview/creativeRepository.test.ts`
- `web/src/features/creative_preview/CreativePreviewContext.tsx`
- `web/src/features/creative_preview/CreativePreviewScreen.tsx`
- `web/src/features/creative_preview/components/ReferenceMappingBar.tsx`
- `web/src/features/creative_preview/components/PromptPreflightQaCard.tsx`
- `web/src/features/creative_preview/parser/happyWanPromptParser.test.ts`
- `web/src/features/product_input/ProductInputScreen.tsx`
- `web/src/styles/product-flow.css`
- `web/src/styles/studio.css`

### Create
- `backend/internal/usecase/creative/assembler.go`
- `docs/handoffs/reports/TASK-015-report.md`

### Out of Scope (DO NOT modify)
- `extension/`
- `app/`
- `backend/go.mod`, `backend/go.sum`
- `web/package.json`, `web/package-lock.json`
- `worker/src/` (no Worker code changes needed; only `worker/wrangler.toml` `[vars]`)
- `.env` (do NOT read/edit/commit)
- Do **NOT** rename `name` or `binding = "STATE_DB"` in `worker/wrangler.toml`
- Do **NOT** run `wrangler deploy`

---

## 3. Technical Specification

### 3.1 `backend/internal/domain/creative.go` & `creative_validate.go`
- Bump `CreativePlanSchemaVersion = "2.0"` and add `LegacyCreativePlanSchemaVersion = "1.4"`.
- Add new structs:
  ```go
  type ReferenceMapping struct {
      Code   string `json:"code"`
      Role   string `json:"role,omitempty"`
      Retain string `json:"retain"`
      Ignore string `json:"ignore,omitempty"`
  }

  type ImageAlert struct {
      Code   string `json:"code"`
      Issue  string `json:"issue"`
      Advice string `json:"advice,omitempty"`
  }

  type PromptShot struct {
      Index    int     `json:"index"`
      StartSec float64 `json:"startSec"`
      EndSec   float64 `json:"endSec"`
      Tag      string  `json:"tag,omitempty"`
      Action   string  `json:"action"`
      Camera   string  `json:"camera"`
      Dialogue string  `json:"dialogue,omitempty"`
      Audio    string  `json:"audio,omitempty"`
  }
  ```
- Extend `CreativePlan` with backward-compatible fields (`omitempty` on legacy-only or optional fields where appropriate):
  - `Overview string` (`json:"overview,omitempty"`)
  - `ReferenceMappings []ReferenceMapping` (`json:"referenceMappings,omitempty"`)
  - `ImageAlerts []ImageAlert` (`json:"imageAlerts,omitempty"`)
  - `ObjectInventory []string` (`json:"objectInventory,omitempty"`)
  - `Shots []PromptShot` (`json:"shots,omitempty"`)
  - `TargetDurationSec int` (`json:"targetDurationSeconds,omitempty"`)
  - `ReferenceCount int` (`json:"referenceCount,omitempty"`)
- Update `Validate()`:
  - **When `p.SchemaVersion == "2.0"`:** require `ProjectID`, `Revision >= 1`, `Status` (`draft|approved`), `strings.TrimSpace(p.Overview) != ""` (or `p.Concept != ""`), `Visual`, `Character`, `VideoPrompt`, and `len(p.Shots) >= 1`. Each shot must have `Index >= 1`, `EndSec > StartSec`, `StartSec >= 0`, `Action != ""`, `Camera != ""`. Do **NOT** require legacy fields (`audience`, `hook`, `script`, `cta`, `rationale`, `onScreenText`, `r2vPrompt`).
  - **When `p.SchemaVersion == "1.4"`:** keep existing legacy validation intact so old plans stored in D1 continue to load and validate cleanly.
- Update `contracts/creative-plan.schema.json` to `const: "2.0"` (documenting the v2.0 slim shape while keeping backward compatibility notes in description) and ensure `TestCreativePlanMatchesContractSchema` passes.

### 3.2 `backend/internal/usecase/creative/assembler.go` (NEW)
- Implement `AssembleHappyWanPrompt(p domain.CreativePlan) string` strictly matching `contracts/provider/happywan-prompt-guide.md` §3:
  - `[OVERVIEW]` (`9:16 vertical short-form affiliate video (<total>s total, <N> shots, generate_audio enabled).` + `overview`)
  - `[REFERENCE MAPPING]` (`- @Image1:\n  Role: ...\n  Retain: ...\n  Ignore: ...`)
  - `[OVERALL SETUP]` (`visualDirection` + `Character Lock: <character>`)
  - `[SHOT <index> (<startSec:.1f>–<endSec:.1f>s) — <tag>]` (omit `— <tag>` only if empty) with:
    - `- Action: <action>`
    - `- Camera: <camera>`
    - `- Dialogue: <dialogue>` (only when non-empty; or `(silent — action-only)` if blank? Better: omit line when empty so parser keeps silent shots clean)
    - `- Audio: <audio>` (only when non-empty)
  - `[OBJECT & PHYSICS LOCKS]` (every item from `objectInventory` + fixed physics/no-spawn/no-teleport/continuity locks)
  - `[ACTION-SPEECH LOCK]` (mouth-clearance rule + natural Thai synchronized native audio rule)
  - `[NEGATIVE PROMPT]` (no on-frame text/subtitles/badges/watermarks/extra unreferenced characters/distorted hands/wardrobe swaps)
- Implement helper `scenesFromShots(shots []domain.PromptShot, fallbackAudio string) []domain.StoryboardScene` so `plan.Scenes` stays populated for any existing caller (`totalPlanSeconds`, legacy UI, D1). Round each scene duration to integer `[2..45]` (`max(2, min(45, int(math.Round(endSec-startSec))))`).

### 3.3 `backend/internal/adapter/llm/client.go`, `prompt_templates.go`, `openai_compat.go`
- Add to `CreativeRequest`:
  - `DurationSeconds int` (`0` = default `15`)
  - `CharacterImageURL string` (optional; when non-blank, appended as the **last** labeled vision image after product images, reserving 1 slot up to total 50)
  - `IsRefine bool` (when `true`, `OpenAICompatClient` forces cheaper reasoning settings!)
- Update `systemPrompt` in `prompt_templates.go`:
  - Keep it **100% static** (good for DeepSeek prefix caching).
  - Embed the compact **HappyWan Prompt Guide Cheat Sheet** from `contracts/provider/happywan-prompt-guide.md`:
    - Return ONLY slim `schemaVersion: "2.0"` JSON (explicitly forbid outputting `videoPrompt`, `audience`, `hook`, `script`, `cta`, `rationale`, `onScreenText`, `r2vPrompt`).
    - Enforce `@Image1..N` One-Job-Per-Reference (`Retain` + `Ignore` store badges/discount text/backgrounds).
    - Enforce sequential shot timestamps matching `Target duration`.
    - Enforce natural spoken Thai dialogue (`≤ 4–5 Thai chars/sec`) for HappyWan `generate_audio: true` — do NOT suppress speech.
    - Enforce concrete English visual/physical micro-actions & contact points in `action`/`camera` (no abstract words like `"proof #1"` or `"CTA"`).
    - Default to **1 main character** unless brief explicitly requests more.
    - Report clutter/promo badges/missing angles in `imageAlerts[]`.
- Update `buildUserPrompt(req CreativeRequest)`:
  - When `req.Feedback != ""`: instruct LLM to return ONLY the revised slim v2.0 JSON (preserving unchanged shots and verified facts).
  - When creating a new plan: include `Target duration: <N>s (<suggested shot count>)`, `Reference image labels: @Image1..@ImageN` (noting character sheet label if `CharacterImageURL != ""`).
- Update `buildUserMessages(req CreativeRequest)` in `openai_compat.go`:
  - **Label every multimodal image explicitly:**
    - For each product image `i` (still capped at `maxProductImages = 3` for vision-token control): append `contentPart{Type: "text", Text: fmt.Sprintf("@Image%d (Product reference #%d):", i+1, i+1)}` followed by `image_url`.
    - If `req.CharacterImageURL != ""` and trimmed non-blank: append `contentPart{Type: "text", Text: fmt.Sprintf("@Image%d (Character sheet reference):", len(images)+1)}` followed by `image_url`.
    - Wait: if the user selected e.g. 5 product images in the UI, note the numbering rule clearly in `buildUserPrompt` so `@Image1..@Image{min(len,3)}` match the attached vision images and any character sheet label matches `req.ProductImages` slot count accurately. Keep `maxProductImages = 3` to control image-token cost; label the sent character image as `@Image{len(req.ProductImages)+1}` if `len(req.ProductImages) > 3`, otherwise `@Image{len(images)+1}`.
- **Refine cost optimization in `GenerateCreativePlan`:**
  - When `req.IsRefine == true`:
    - If `strings.HasPrefix(strings.ToLower(c.model()), "zai-org/")`: set `payload.ReasoningEffort = "low"` (GLM minimum is `low`).
    - Otherwise (DeepSeek / OpenAI-compat): set `payload.ReasoningEffort = "none"` and omit `payload.MaxThinkingTokens` (`0`).
- Logging invariant: keep `logger.LogIO` with `Source`, `Msg`, `Target: "llm"` and NO `event` field (per `docs/LOGGING.md`). Never log `Authorization` or API keys.

### 3.4 `backend/internal/usecase/creative/service.go` & `backend/internal/server/server.go`
- In `server.go`:
  - Add `DurationSeconds int` (`json:"durationSeconds"`) and `CharacterImageURL string` (`json:"characterImageUrl"`) to `creativePreviewRequest`, and forward them into `llm.CreativeRequest`.
- In `service.go`:
  - **`Generate`:**
    - Normalize `targetDuration := req.DurationSeconds`; if `targetDuration < 2 || targetDuration > 45`, default to `15`.
    - Compute real `refCount := len(req.ProductImages)` (plus `1` if `strings.TrimSpace(req.CharacterImageURL) != ""`).
    - Parse LLM output (if `plan.SchemaVersion == ""` and `len(plan.Shots) > 0`, treat as `"2.0"`).
    - If v2.0 (or `len(plan.Shots) > 0`):
      - Set `plan.SchemaVersion = domain.CreativePlanSchemaVersion` (`"2.0"`).
      - Set `plan.TargetDurationSec = targetDuration`, `plan.ReferenceCount = refCount`.
      - Mirror `plan.Concept = plan.Overview` if `plan.Concept == ""`, and `plan.Scenes = scenesFromShots(plan.Shots, ...)` if empty.
      - **Assemble `plan.VideoPrompt = AssembleHappyWanPrompt(plan)` deterministically!** (Do NOT rely on LLM-written `videoPrompt`.)
    - If legacy v1.4 JSON (e.g. from legacy tests/fixtures): preserve existing normalization behavior cleanly.
    - Store `overview` (or `concept`) and `video_prompt` components as usual so `EditComponent("video_prompt", ...)` and `EditComponent("concept", ...)` continue to work.
  - **`Refine`:**
    - Build a **slim** `CurrentPlan` JSON before sending to LLM (omit `VideoPrompt` and legacy fields when `latest.SchemaVersion == "2.0"` — send only `overview`, `visualDirection`, `character`, `referenceMappings`, `imageAlerts`, `objectInventory`, `shots`).
    - Pass `IsRefine: true`, `DurationSeconds: latest.TargetDurationSec`, and preserve `latest.TargetDurationSec`, `latest.ReferenceCount`, and `latest.ImageAlerts` if the refined response omits `imageAlerts`.
    - Re-run `AssembleHappyWanPrompt(next)` deterministically for v2.0!
  - **`CheckPromptQA` bug fix:**
    - Replace `ReferenceCount: len(plan.Product.Facts)` with real reference count:
      ```go
      refCount := plan.ReferenceCount
      if refCount <= 0 {
          refCount = len(plan.ReferenceMappings)
      }
      ```

### 3.5 `worker/wrangler.toml`
Update `[vars]` tuning values for Thai quality + anti-loop stability:
```toml
LLM_FREQUENCY_PENALTY = "0.05"
LLM_PRESENCE_PENALTY = "0.05"
LLM_TEMPERATURE = "0.6"
```
(Keep all other `[vars]` from `TASK-014` unchanged!)

### 3.6 Web UI 1:1 Alignment
- **`web/src/features/creative_preview/creativePlan.ts`:**
  - Add exported types `ReferenceMapping`, `ImageAlert`, `PromptShot`.
  - Extend `CreativePlan` with `overview: string`, `referenceMappings: ReferenceMapping[]`, `imageAlerts: ImageAlert[]`, `objectInventory: string[]`, `shots: PromptShot[]`, `targetDurationSeconds: number`, `referenceCount: number`.
  - Parse them safely in `creativePlanFromJson()` (fallback `overview` ← `concept`, default empty arrays for missing v1.4 fields).
  - Update `mockCreativePlan` cleanly with matching fields (optional / empty arrays).
- **`web/src/features/creative_preview/creativeRepository.ts`:**
  - Add optional `durationSeconds?: number` and `characterImageUrl?: string` to `GeneratePreviewInput` and send them in `generatePreview()` body when set.
- **`web/src/features/creative_preview/CreativePreviewContext.tsx`:**
  - In `loadPlan()` and `completePreview()`, honor `plan.targetDurationSeconds` (if `>= 2 && <= 45`) instead of hardcoding `15`.
- **`web/src/features/product_input/ProductInputScreen.tsx` & `web/src/styles/product-flow.css`:**
  - Add a compact target duration selector (`10`, `15` default, `20`, `30` วินาที) inside the right `<aside className="product-input-side">` summary card (above the `"สร้าง Video Prompt"` button) using pill buttons matching existing design tokens.
  - Keep `top: 5.5rem;` on `.product-input-side` and `.sync-card` untouched.
  - Pass `durationSeconds` and `characterImageUrl: resolvedCharacterImageUrl ?? undefined` into `generatePreview()` and call `preview.setGenerationSettings(durationSeconds, preview.resolution)` on submit so Preview opens with the exact chosen duration.
- **`web/src/features/creative_preview/components/ReferenceMappingBar.tsx` & `web/src/styles/studio.css`:**
  - Accept optional `imageAlerts?: ImageAlert[]` prop.
  - When `imageAlerts` has items, render a compact warning callout strip above or below the ref card grid showing `code`, `issue`, and `advice` (styled with existing warning tokens — zero new API calls, free ฿0 guidance).
- **`web/src/features/creative_preview/CreativePreviewScreen.tsx`:**
  - Pass `plan.referenceMappings` merged/preferred over `parsed.refMappings` into `ReferenceMappingBar` along with `imageAlerts={plan.imageAlerts}`.
  - Update Overview display to prefer `plan.overview || parsed.overview || plan.concept`.
  - When `parsed.shots.length > 0`, use `parsed.shots` (so Raw Prompt edits sync 2-way immediately); else build from `plan.shots` (mapping `index`, `startSec`, `endSec`, `tag`, `action`, `camera`, `dialogue`, `audio`); else fall back to `buildShotsFromScenes(plan.scenes, plan.audio)`.
  - Wire `onAutoFixAll` on `PromptPreflightQaCard` to send one consolidated `startRefine(...)` prompt containing all actionable issues.
- **`web/src/features/creative_preview/components/PromptPreflightQaCard.tsx`:**
  - Add optional `onAutoFixAll?: (summaryFeedback: string) => void`.
  - When there are **≥ 2 actionable issues** combined across Layer 1 (`severity !== 'info'`) and Layer 2 (`severity !== 'pass'`), render one `"ให้ AI แก้ทุกจุดในรอบเดียว"` button in the QA header so the user triggers a single `Refine` call instead of N separate calls.

---

## 4. Tests Required

### Backend
- `domain/creative_test.go`: v2.0 valid slim plan (without legacy fields); v2.0 invalid shot timing / missing action / missing camera; v1.4 legacy plan still validates cleanly; `TestCreativePlanMatchesContractSchema` passes against `"2.0"`.
- `adapter/llm/openai_compat_test.go`:
  - Multimodal image parts include `@Image1 (Product reference #1):` ... and character sheet label `@ImageN (Character sheet reference):`.
  - `IsRefine: true` sends `reasoning_effort: "none"` (and omits `max_thinking_tokens`) for DeepSeek; sends `"low"` for `zai-org/*`.
  - User prompt includes `Target duration: 15s` (or custom value).
- `usecase/creative/service_test.go`:
  - `Generate` with v2.0 slim JSON assembles full HappyWan `videoPrompt` containing `[OVERVIEW]`, `[REFERENCE MAPPING]`, `[OVERALL SETUP]`, `[SHOT 1 (0.0–5.0s) — HOOK]`, `Dialogue:`, `[OBJECT & PHYSICS LOCKS]`, `[ACTION-SPEECH LOCK]`, `[NEGATIVE PROMPT]`.
  - `Refine` strips `videoPrompt` bloat from `CurrentPlan` sent to LLM, sets `IsRefine: true`, and re-assembles `videoPrompt`.
  - `CheckPromptQA` passes real `plan.ReferenceCount` (NOT `len(plan.Product.Facts)`).

### Web
- `creativePlan.test.ts`: parses v2.0 JSON (`overview`, `referenceMappings`, `imageAlerts`, `objectInventory`, `shots`, `targetDurationSeconds`, `referenceCount`) AND legacy v1.4 JSON safely.
- `creativeRepository.test.ts`: sends `durationSeconds` and `characterImageUrl` when provided.
- `happyWanPromptParser.test.ts`: parses an assembled prompt matching `contracts/provider/happywan-prompt-guide.md` §3 (`parsedOk === true`, `@Image1` retain/ignore, shot dialogue/action/camera/audio extracted accurately).

---

## 5. Acceptance Criteria

1. `contracts/provider/happywan-prompt-guide.md` exists and matches Go assembler output and `happyWanPromptParser.ts`.
2. LLM outputs slim `schemaVersion: "2.0"` JSON (no duplicate `videoPrompt` or legacy bloat); Go deterministically assembles HappyWan-formatted `videoPrompt`.
3. Old `schemaVersion: "1.4"` plans in D1 still validate and render in UI without crashing.
4. Multimodal requests label each attached image explicitly as `@Image1..N`, and `durationSeconds` is selectable on `/create` and passed to the LLM.
5. `Refine` sends a slim `CurrentPlan`, uses `reasoning_effort: "none"` (or `"low"` for GLM), and omits `max_thinking_tokens`.
6. `CheckPromptQA` receives the real `ReferenceCount` (not `len(plan.Product.Facts)`).
7. `worker/wrangler.toml` sets `LLM_FREQUENCY_PENALTY = "0.05"`, `LLM_PRESENCE_PENALTY = "0.05"`, `LLM_TEMPERATURE = "0.6"`.
8. UI displays `imageAlerts` (free ฿0 guidance), prefers structured `referenceMappings`, and shows `"ให้ AI แก้ทุกจุดในรอบเดียว"` when ≥ 2 actionable QA issues exist.
9. `top: 5.5rem` on `.sync-card` / `.product-input-side` and fluid typography tokens remain intact; zero new npm/Go dependencies.

---

## 6. Mandatory Verification Commands

```bash
cd backend && CGO_ENABLED=0 go test -count=1 ./... && go vet ./...
node --test worker/test/*.test.mjs
cd web && npm test && npm run typecheck && npm run build
git diff --stat web/package.json backend/go.mod
```

---

## 7. Handoff Report

Write full report to `docs/handoffs/reports/TASK-015-report.md` with status `READY_FOR_TEST` (or `BLOCKED`), listing:
- Files modified/created
- Exact commands run and actual output
- Sample assembled HappyWan `videoPrompt` output from unit tests
- Any risks or edge cases discovered

---

## 8. Post-QA Manual Steps (User only — do NOT run in Copilot)

1. Check local `.env` for old `LLM_FREQUENCY_PENALTY`, `LLM_PRESENCE_PENALTY`, or `LLM_TEMPERATURE` overrides.
2. Deploy Worker config: `cd worker && npx wrangler deploy`.
3. Restart Backend and test `"สร้าง Video Prompt"` with `15s` selected — verify output JSON is ~50% shorter, Thai wording is clean (no corrupted spellings), `videoPrompt` contains `@Image1..N` + timed `[SHOT N (0.0–5.0s)]` + Thai `Dialogue:`, and UI renders all cards cleanly.

# TASK-SCREENPLAY-BEATS Report

- **Status:** `READY_FOR_TEST`
- **Date:** 2026-12-31
- **Task Spec:** [TASK-SCREENPLAY-BEATS.md](file:///Users/atidc/Works/App/AffiliateVideo/docs/handoffs/TASK-SCREENPLAY-BEATS.md)
- **Implementation Mode:** 2 parallel subagents (`backend/` and `web-v2/` with zero file overlap) + independent verification run

---

## 1. Summary of Changes

Implemented **Model B: Chronological 2-Type Screenplay Beats (`direction` + `line`)** as the canonical `PromptShot` model across specs, contracts, `backend/`, and `web-v2/` while keeping full backward compatibility with legacy flat shots (`action` / `camera` / `dialogue` / `audio`) and legacy beat types (`action` / `sfx`).

### Docs & Contracts
- [creative-plan.schema.json](file:///Users/atidc/Works/App/AffiliateVideo/contracts/creative-plan.schema.json)
- [happywan-prompt-guide.md](file:///Users/atidc/Works/App/AffiliateVideo/contracts/provider/happywan-prompt-guide.md) (v2.5)
- [02-ux-ui-spec.md](file:///Users/atidc/Works/App/AffiliateVideo/docs/02-ux-ui-spec.md) (§4.2)
- [03-architecture.md](file:///Users/atidc/Works/App/AffiliateVideo/docs/03-architecture.md) (§6.4)
- [TASK-SCREENPLAY-BEATS.md](file:///Users/atidc/Works/App/AffiliateVideo/docs/handoffs/TASK-SCREENPLAY-BEATS.md)

### Backend (`backend/` only — 11 files)
- [prompt.go](file:///Users/atidc/Works/App/AffiliateVideo/backend/internal/domain/prompt.go) — added `BeatTypeDirection`, `BeatTypeLine`, legacy `BeatTypeAction`/`BeatTypeSFX`, and `BeatModeSynced`/`Offscreen`/`VO`/`InnerMonologue`; marked `Action`/`Camera` optional (`omitempty`) and `Beats` canonical v2.5.
- [prompt_validate.go](file:///Users/atidc/Works/App/AffiliateVideo/backend/internal/domain/prompt_validate.go) — updated `validateV2()` to validate `len(s.Beats) >= 1` (type, non-empty text, optional mode) OR legacy `action` + `camera`.
- [prompt_test.go](file:///Users/atidc/Works/App/AffiliateVideo/backend/internal/domain/prompt_test.go) — added `TestValidateV2ScreenplayBeats`.
- [playbooks.go](file:///Users/atidc/Works/App/AffiliateVideo/backend/internal/adapter/llm/playbooks.go) — updated `creativeCorePrompt`, `compilerCorePrompt`, voice/archetype guidance, and all 5 exemplars (including interleaved `direction` + `line (vo)`, multi-speaker `synced`/`offscreen`, `direction`-only for `none`/`visual_rhythm`/ASMR, and simultaneous music-stop + zoom + `{SFX}` + `line`).
- [prompt_templates.go](file:///Users/atidc/Works/App/AffiliateVideo/backend/internal/adapter/llm/prompt_templates.go) — aligned feedback/compile/ref instructions to `beats[]` (`direction` + `line`).
- [openai_compat_test.go](file:///Users/atidc/Works/App/AffiliateVideo/backend/internal/adapter/llm/openai_compat_test.go) — added `TestPlaybooksAndTemplatesUseCanonicalV25Beats`.
- [assembler.go](file:///Users/atidc/Works/App/AffiliateVideo/backend/internal/usecase/prompt/assembler.go) — emits ONLY chronological `beats[]` when `len(s.Beats) > 0` (ignoring flat fields to prevent duplication), keeps legacy fallback when `len(s.Beats) == 0`, and derives `plan.Scenes` (`VisualAction`/`R2VPrompt`/`Voiceover`) from beats with flat-field fallbacks.
- [sanitizer.go](file:///Users/atidc/Works/App/AffiliateVideo/backend/internal/usecase/prompt/sanitizer.go) — formats `vo` (`VO, over visuals`), `inner_monologue` (`inner monologue, no lip-sync`), and `offscreen` (`off-screen`) without duplicating tags; counts Thai speech chars from `line` beats when `len(s.Beats) > 0`; enforces `noSpeech` stripping `line` beats; clamps `@ImageN`/`@VideoN` across all `beats[].text`.
- [sanitizer_test.go](file:///Users/atidc/Works/App/AffiliateVideo/backend/internal/usecase/prompt/sanitizer_test.go) — added `TestScreenplayBeatsAssemblySanitizerAndLegacyFallback`.
- [service.go](file:///Users/atidc/Works/App/AffiliateVideo/backend/internal/usecase/prompt/service.go) — extended `shotPatch` with `Beats *[]domain.ShotBeat` (validates/normalizes, clears flat fields on that shot, sanitizes, mirrors `Scenes`, resets stage to storyboard when compiler set, re-assembles `VideoPrompt`); updated `Compile` to preserve Thai `line.text` verbatim sequentially per shot even when `direction` beat count changes.
- [service_test.go](file:///Users/atidc/Works/App/AffiliateVideo/backend/internal/usecase/prompt/service_test.go) — added `TestEditComponentBeatsAndCompileVerbatimWhenDirectionCountChanges`.

### Frontend (`web-v2/` only — 9 files)
- [videoPromptPlan.ts](file:///Users/atidc/Works/App/AffiliateVideo/web-v2/src/features/prompt_studio/videoPromptPlan.ts) — updated `ShotBeat.type` & `mode`, made `PromptShot.action`/`camera` optional, exported `normalizeShotBeats`.
- [videoPromptPlan.test.ts](file:///Users/atidc/Works/App/AffiliateVideo/web-v2/src/features/prompt_studio/videoPromptPlan.test.ts) — added unit tests for v2.5 beats, legacy `action`/`sfx` normalization, legacy flat shot synthesis, and silent shots.
- [happyWanPromptParser.ts](file:///Users/atidc/Works/App/AffiliateVideo/web-v2/src/features/prompt_studio/parser/happyWanPromptParser.ts) — parses chronological beat lines (`direction` + `synced`/`offscreen`/`vo`/`inner_monologue` `line`) while keeping legacy `- Action / - Camera / - Dialogue / - Audio` parsing and `updateShotInPrompt`.
- [happyWanPromptParser.test.ts](file:///Users/atidc/Works/App/AffiliateVideo/web-v2/src/features/prompt_studio/parser/happyWanPromptParser.test.ts) — added tests for v2.5 assembled prompts and legacy prompts.
- [promptLint.ts](file:///Users/atidc/Works/App/AffiliateVideo/web-v2/src/features/prompt_studio/lint/promptLint.ts) — accepts optional `shots?: ParsedShot[]`, computes `thai_speech_pacing` from `line` beats when present (fallback `shot.dialogue`), checks `@ImageN`/`@VideoN` bounds across beats.
- [promptLint.test.ts](file:///Users/atidc/Works/App/AffiliateVideo/web-v2/src/features/prompt_studio/lint/promptLint.test.ts) — added tests for `beats`-based Thai pacing, silent direction-only shots, and tag bounds inside beats.
- [ShotTimeline.tsx](file:///Users/atidc/Works/App/AffiliateVideo/web-v2/src/features/prompt_studio/components/ShotTimeline.tsx) — chronological single-stream card body with safe React JSX inline highlights (`@ImageN` chips, `{SFX}` tags), distinct mode styling/badges (`synced`, `offscreen`, `vo`, `inner_monologue`), silent shot badge, and chronological beat Edit Sheet (`↑`/`↓`, delete, `+ เพิ่มเหตุการณ์`, `+ เพิ่มบทพูด` hidden when `noSpeech`, `<datalist>` speaker suggestions, `mode` select, `delivery`, `text`).
- [mobile-app.css](file:///Users/atidc/Works/App/AffiliateVideo/web-v2/src/styles/mobile-app.css) — added dark-mode styles for chronological beat cards, inline chips/SFX tags, mode variants, and beat editor controls.
- [PromptStudioScreen.tsx](file:///Users/atidc/Works/App/AffiliateVideo/web-v2/src/features/prompt_studio/PromptStudioScreen.tsx) — wired `beats` patch saving via `editPromptComponent`, passed `noSpeech` and `speakerSuggestions` to `ShotTimeline`, passed `shots: effectiveShots` to `runPromptLint`.

**Forbidden directories untouched by this task:** `web/`, `app/`, `worker/`, `extension/`. No new npm or Go dependencies were added.

---

## 2. Verification Results (Independent Run)

### Web v2
Command: `cd /Users/atidc/Works/App/AffiliateVideo/web-v2 && npm test && npm run typecheck && npm run build`
- Exit code: `0`
- `vitest run`: **18 passed (18)** test files, **179 passed (179)** tests (`914ms`)
  - `happyWanPromptParser.test.ts`: 15 tests passed
  - `promptLint.test.ts`: 17 tests passed
  - `videoPromptPlan.test.ts`: 21 tests passed
- `tsc --noEmit`: passed cleanly
- `tsc -b && vite build`: built in `816ms` (`dist/assets/index-BnSCC81f.css` 131.65 kB, `dist/assets/vision_bundle-DFIaFnVy.js` 168.23 kB, `dist/assets/index-BVYBdsJ9.js` 552.96 kB; pre-existing >500 kB chunk warning)

### Backend
Command: `cd /Users/atidc/Works/App/AffiliateVideo/backend && CGO_ENABLED=0 go test ./... && go vet ./...`
- Exit code: `0`
- All Go packages passed (`cmd/api`, `internal/adapter/llm`, `internal/adapter/payment`, `internal/adapter/statestore`, `internal/adapter/video`, `internal/domain`, `internal/platform/logger`, `internal/pricing`, `internal/server`, `internal/usecase/{character,editor,generation,payment,project,prompt,wallet}`; `cmd/worker` has no test files).
  - Note: Subagent ran the full uncached backend suite with `BypassSandbox: true` (`exit code 0`), and the parent's independent verification returned `ok` (cached) with `go vet ./...` clean.

---

## 3. Notes & Next QA Steps
- `syncDialogueFromBeats` remains in `sanitizer.go` for legacy consumer compatibility, while `assembler.go` strictly ignores `s.Dialogue` and all flat shot fields whenever `len(s.Beats) > 0` to eliminate duplicate prompt output.
- In `sanitizer.go`, `countSpokenChars` still counts ASCII alphanumeric characters (e.g., inline `@Image1`), which was left unchanged to stay strictly within scope.
- Manual end-to-end QA recommended before marking `DONE`:
  1. Generate a real storyboard + compiled HappyWan prompt from `web-v2` and verify Shot Timeline renders `direction` + `line` chronologically with inline `@ImageN` / `{SFX}` highlights.
  2. Test `VO` (`narrator` / `lifestyle-grwm`), multi-speaker (`dialogue_skit`), and `noSpeech` (`unboxing-asmr`) flows.
  3. Edit/reorder/add/delete beats in the Edit Sheet, confirm revision increments without clobbering other shots, and check Raw Prompt sync.

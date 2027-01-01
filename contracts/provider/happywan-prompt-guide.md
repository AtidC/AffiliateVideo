# Alibaba HappyWan Video Generation Prompt Guide — Repo Contract

- **Official sources:**
  - Alibaba Cloud Model Studio Prompt Guide (`docs/archive/HappyWan.md`): https://www.alibabacloud.com/help/en/model-studio/happywan-video-generation-prompt-guide
  - Higgsfield HappyWan R2V API: https://docs.higgsfield.ai/docs/models/happy-wan/reference-to-video
  - Repo provider contract: [higgsfield.md](file:///Users/atidc/Works/App/AffiliateVideo/contracts/provider/higgsfield.md)
- **Last Updated:** 2026-12-31 (v2.5 — Chronological 2-Type Screenplay Beats Model: `direction` + `line` as canonical shot body; removed shot-level `action`/`camera`/`dialogue`/`audio` silos; backward-compatible with legacy plans)

This document is the Single Source of Truth for how AffiliateVideo structures HappyWan Reference-to-Video (`alibaba/happy-wan/reference-to-video`) prompts. Both the modular LLM Playbooks (`backend/internal/adapter/llm/playbooks.go`) and the deterministic Go screenplay assembler (`backend/internal/usecase/prompt/assembler.go`) MUST follow this contract.

---

## 1. Core Principles (Verified from `docs/archive/HappyWan.md`)

1. **6-Part Prompt Architecture** (keeps `happyWanPromptParser.ts` section aliases intact while emitting screenplay-style content inside):
   1. `[OVERVIEW]` — 1–2 crisp sentences stating format (`9:16` vertical), duration, shot count, style/mood, central event, and tone.
   2. `[REFERENCE MAPPING]` — explicit `@ImageN`, `@VideoN`, `@AudioN` entries using **One Job Per Reference** (`Role`, `Retain`, `Ignore`).
   3. `[OVERALL SETUP]` — setting, lighting direction & color palette, `Characters & Voices:` (or single `Character Lock:`), `Voice Direction:`, `Performance Direction:`, `Camera Grammar:`, and `Sound Policy:`.
   4. `[SHOT N (start.0–end.0s)]` — chronological multi-shot timed beats covering `0.0` to `targetDurationSeconds` (`2–45s`). Each shot body uses chronological **2-type `beats[]` (`direction` + `line`)** so sequential events (music stop → smile → `{SFX}` → dialogue) and simultaneous events (smiling while camera zooms in with `{SFX}`) stay in exact timeline order, matching `docs/archive/HappyWan.md` (*Interweave visual content with shooting techniques*). **Marketing tags (`HOOK`, `PROOF`, `CTA`, `PRODUCT`, `INTRO`, `OUTRO`, `SELL`, `BENEFIT`, `SETUP`) MUST be stripped from Stage 2 compiled shot headers** because HappyWan cannot visualize marketing jargon.
   5. `[OBJECT & PHYSICS LOCKS]` — exact object inventory (`count | owner | initial state | final state`), contact/weight physics, and video-reference anchors (app-injected; hidden in Structured View, visible in Raw Prompt).
   6. `[ACTION-SPEECH LOCK]` & `[NEGATIVE PROMPT]` — voice-mode-specific speech/lip-sync rules, `@AudioN` speaker binding, and targeted negative constraints (e.g., `No background music`, `No spoken words`, `No on-camera talking`).

2. **4 Independent Voice Modes (`voiceMode`)** — decoupled from `characterMode`:
   - `character` — On-screen character(s) speak synced Thai dialogue with natural lip-sync.
   - `narrator` (legacy alias: `offscreen`) — Off-screen studio-style Thai voice-over (VO) narration overlaid on visuals; any on-screen person keeps mouth closed and never lip-syncs.
   - `offscreen_person` — Candid in-room speaker standing behind the camera (room ambience, not studio announcer). May converse with an on-screen character (2 speakers with distinct timbres) or narrate POV hands-only footage. Never invent a second face on screen.
   - `none` — Strictly NO human speech, NO VO, NO narration, NO whispering, and NO lip movement anywhere in the video. Audio focuses purely on `{SFX}` foley, ambience, and optional BGM (distinct per archetype: pure `{SFX}` for `unboxing-asmr`, rhythmic music for `allure-dance`).

3. **7 Flat High-Converting Affiliate Presets (No Convert/Follow Split) → 5 Active Archetypes (Standalone `15s` Default):**
   Focused strictly on short-form affiliate formats that AI Video renders reliably AND viewers actually click links for — removing long narrative/comedy/tips presets from the active UI while retaining legacy backend mappings for older D1 plans:

   - **Active Flat List (all default `recommendedSeconds: 15`, Raw Smartphone natural lighting & color profile + Kinetic Camera & Editing Craft):**
     1. `product-demo` (**โชว์ใช้งานจริง / Demo & Swatch**) → archetype `visual_proof`, default voice `character`, recommended `15s`, **Tier 1** *(works across all categories: lips, skincare, gadgets, food, home — never fabric-locked)*
     2. `before-after` (**Before–After / พิสูจน์ผลลัพธ์**) → archetype `visual_proof`, default voice `character`, recommended `15s`, **Tier 1** *(practical whip-pan / foreground wipe / cut-on-action transition)*
     3. `pov-review` (**POV เพื่อนป้ายยา / เสียงหลังกล้อง**) → archetype `presenter`, default voice `offscreen_person`, recommended `15s`, **Tier 2** *(first-person handheld POV + candid behind-camera voice; reduces lip-sync artifacts)*
     4. `tryon-fit` (**ลองใส่ / โชว์ทรง**) → archetype `visual_proof`, default voice `character`, recommended `15s`, **Tier 1** *(kinetic walk/turn/detail cuts for clothing & wearables)*
     5. `problem-compare` (**เทียบเก่า–ใหม่ / แก้ปัญหา**) → archetype `presenter`, default voice `character`, recommended `15s`, **Tier 2** *(rapid cut-on-action contrast + punchy `{SFX}`)*
     6. `unboxing-asmr` (**แกะกล่อง / Texture & ASMR**) → archetype `visual_asmr`, default voice `none`, recommended `15s`, **Tier 1** *(snappy macro tactile showcase + close-mic `{SFX}`)*
     7. `allure-dance` (**โชว์ลุค / ตามบีต**) → archetype `visual_rhythm`, default voice `none` (music + movement driven; **NSFW-safe tasteful allure phrasing**; pairs strongly with Motion Reference `@Video1`), recommended `15s`, **Tier 1**

   - **Kinetic Camera & Editing Craft under Raw Smartphone Realism:**
     Keep authentic natural lighting and smartphone color profile intact (do NOT inject glossy TV commercial color grading or neon studio lights) while elevating directing energy aggressively: bold shot-scale/angle contrast (low-angle push-in, extreme macro, POV hands, overhead drop), **One Big Kinetic Move Per Shot** (handheld push-in, crash/snap zoom, whip-pan, foreground wipe, rack focus, brief speed-ramp hold), variable editing rhythm with cut-on-action / motion-matched cuts / 0.3s micro-silence before reveal, and lively human performance instead of blanket `acting restraint` / `fixed camera`.

   **Legacy preset ID mapping (backward compatibility only — removed from active UI):**
   - `emotional-drama`, `relatable-comedy`, `skit-convert`, `mini-drama-series`, `comedy-punchline` → `dialogue_skit`
   - `lifestyle-grwm`, `pov-story`, `daily-pov` → `narrated_story`
   - `edutainment-tips`, `presenter-solve`, `solve-in-3s`, `life-hack-value` → `presenter`
   - `hands-asmr-proof`, `hands-on-proof`, `asmr-aesthetic`, `food-craving-taste` → `visual_asmr`

   **Removed from v2.2:**
   - `seriesContext` / Story Bible UI & field removed — every clip is standalone so `LLM_CREATIVE` focuses 100% on the current clip (brand consistency comes from Character Library `@Image` + Voice Reference `@Audio`).
   - `DialoguePolisher` / Typhoon removed — replaced by direct 3-tier single-hop model routing.

4. **Preset = Directing DNA (NOT Hardcoded `briefText`):**
   - Selecting a preset MUST send only `presetId` + `archetype` (and update default `voiceMode` / `recommendedSeconds` in the UI).
   - **DO NOT overwrite or pre-fill the user's `brief` textarea with boilerplate template text.** Leave `brief` empty for optional user ideas so `LLM_CREATIVE` invents fresh concepts grounded in the real product, attached images, and preset Directing DNA — preventing repetitive cookie-cutter output and enabling rapid hook testing (Power Law).

5. **Pacing Formula (`Break into Beats + Set Tempo + Assign Shot Count & Duration`):**
   - `2–10s`: 2–3 shots
   - `11–15s`: 3–4 shots
   - `16–20s`: 4 shots
   - `21–30s`: 5–6 shots
   - `31–45s`: 6–8 shots
   - Fast cuts for comedy/conflict/momentum; fewer, longer holds for reveals, tension, and emotional payoff.

6. **Voice, Dialogue & Performance Formulas (from `docs/archive/HappyWan.md`):**
   - **Voice Formula:** `Character Description + Gender + Age + Timbre + Thai with a natural Bangkok accent (never Chinese or English intonation) + Speaking Pace`.
   - **Dialogue Formula:**
     - Synced: `Speaker (delivery): "line"`
     - Inner monologue (no lip-sync): `Speaker (inner monologue, delivery): "line"`
     - Voiceover: `Narrator (VO, delivery): "line"`
     - Non-verbal vocal cues: `"<หัวเราะ>"`, `"<sigh>"`, `"<chuckle>"`
   - **Thai Dialogue Density (Single Canonical Standard):**
     - Creative target: **7–10 Thai base characters per second** with natural breath-pause spaces between short clauses (leaving breathing room for reactions and silent beats).
     - Hard expansion ceiling in `sanitizer.go` and `promptLint.ts`: **11.0 Thai base characters per second** (ignoring speaker tags, combining marks, spaces, and punctuation).
   - **Emotional Expression:** Never write vague labels like `"looks happy"` or `"is touched"`. Use `Trigger -> Micro-expression (gaze, mouth corners, shoulders, breathing) -> Acting restraint` (e.g., naturalistic, understated, no exaggerated acting).
   - **Sound Effects `{SFX}` & Music:** Wrap concrete foley/ambience cues in `{ }`, specifying source, material, distance/reverb, and transitions (J-cut / L-cut). State explicitly `"no background music"` when raw live realism or pure ASMR is desired; describe multi-section music progression for `emotional-drama` and upbeat rhythm for `allure-dance`.
   - **Spatial Anchors & Prop Continuity:** Anchor characters to fixed objects (table, window, doorway), track movement paths (`start → path → end`), and avoid excessive buzzwords like `"8K"` / `"hyper-realistic"`.

7. **`@ImageN`, `@VideoN`, `@AudioN` Reference Syntax (One Job Per Reference):**
   - Images: `1–49` product images + `0–5` cast character sheets = max `50` total (`image_urls`).
   - **Auto Face Hide on Product Images (Client-Side, ฿0):** To prevent HappyWan from stealing a store model's face instead of the user's selected character reference, product images detected with human faces are processed client-side before upload (`crop_head` default when face is in upper half with ≥50% image remaining, else `blur_face` heavy elliptical multi-pass blur; user can override to `original`). In `[REFERENCE MAPPING]`, `Ignore` must explicitly exclude any cropped/blurred face regions on product images and anchor faces strictly to the cast character reference image.
   - Videos: up to `3` clips in UI (`@Video1..@Video3`); send metadata only (`MM:SS–MM:SS`, purpose) to text/image LLMs.
   - Audio: up to `10` total (`audio_urls`), ordered deterministically: `cast[]` audio files first (in array order) → `clipAudio.narrator.audioUrl` → `clipAudio.bgm.audioUrl`.

8. **Cast & Voice Model (`cast[]` + `clipAudio` — per updated `docs/archive/HappyWan.md` §Audio reference, §Voices, §Character dialogue, §Voiceover):**
   - **Core Principle (DO NOT force a single speaking mode per character):**
     - In real HappyWan examples (*Memories of Youth*, *Rainy Windowsill*, *Repair Shop*, *Hedgehog* in `docs/archive/HappyWan.md`), the **same character** freely switches between on-screen lip-sync (`synced`), inner monologue (no lip-sync), off-screen speech (e.g. voice continuing over a product close-up), and silence across shots in a single clip.
     - Therefore, `cast[]` defines **ONLY identity + voice timbre/source** — **NO forced `speakingRole` field**. Speaking mode (`synced` / `inner_monologue` / `offscreen` / `silent`) and line delivery are chosen per **shot/beat** by `LLM_CREATIVE` (except when `visualSource == "offscreen"`, which only constrains the character from appearing on frame, or when `clipAudio.noSpeech == true`).
   - **`cast[]` (0–5 characters in v1):**
     - `name`: display label (e.g. `น้องเมย์`, `คนหลังกล้อง`)
     - `visualSource`: `ai | saved | upload | offscreen` (when `offscreen`, character never appears in frame)
     - `characterId`: optional saved Character Library ID
     - `imageUrl`: optional face/character sheet URL (for `saved` / `upload`)
     - `voiceSource`: `ai | voice_reference | vocal_track`
     - `voiceTraits`: optional free-text/tag description following HappyWan Voice Formula (`Gender + Age + Timbre + Pace + Vibe`)
     - `audioUrl`: optional audio URL (for `voice_reference` / `vocal_track`)
     - **`@AudioN` Reference Mode Distinction (from `HappyWan.md` §Audio reference):**
       - `voice_reference`: `Use @AudioN for the voice` — borrow vocal timbre/character ONLY; ignore original spoken words and background noise.
       - `vocal_track`: `When <Name> speaks, use the audio track from @AudioN directly` — replicate the exact recorded speech/TTS track and lip-sync to it (also useful when exact Thai pronunciation is required).
       - `bgm_reference`: `Use @AudioN as BGM throughout the clip` — use the audio track as background music throughout the clip (match video length).
   - **Clip Audio (`clipAudio`) — clip-level constraints independent from `cast[]`:**
     - `noSpeech`: `boolean` — set `true` ONLY when the user explicitly wants **zero human speech/narration/lip movement across the entire clip** (e.g. ASMR, pure dance/music, or user will dub later in Editor). When `true`, ignore cast/narrator speech audios (but **keep** `bgm.audioUrl` if `bgm.mode == "bgm_reference"`).
     - `narrator`: `{ enabled: boolean, source: "ai" | "voice_reference" | "vocal_track", voiceTraits?: string, audioUrl?: string }` — optional separate off-screen studio VO narrator coexisting with on-screen characters.
     - `bgm`: `{ mode: "ai" | "none" | "bgm_reference", audioUrl?: string }` — when `mode == "none"`, emit explicit `No background music or score.` in `[NEGATIVE PROMPT]`.
   - **Deterministic Asset Ordering:**
     - `image_urls`: `@Image1..@ImageP` = product images, followed by `@Image{P+1}..` = `cast[]` entries that have non-empty `imageUrl` (in `cast[]` order).
     - `audio_urls`: `@Audio1..@AudioK` = (if `!clipAudio.noSpeech`: `cast[]` entries with non-empty `audioUrl` and `voiceSource != "ai"`, then `clipAudio.narrator.audioUrl` when enabled & non-AI), followed by `clipAudio.bgm.audioUrl` (when `bgm.mode == "bgm_reference"`).
   - **Backward Compatibility:** legacy flat fields (`characterImageUrl`, `voiceAudioUrl`, `secondaryVoiceAudioUrl`, `voiceMode`) continue to work unchanged for `web/` and existing D1 plans. Any legacy `speakingRole` stored in older payloads is accepted as optional/deprecated and ignored for locking.

9. **No Rendered On-Frame Text:**
   - Never ask HappyWan to render Thai captions, subtitles, price tags, or promo badges inside video frames. Only the authentic product logo visible on `@ImageN` may appear.

10. **Chronological 2-Type Screenplay Beats (`direction` + `line` — v2.5 Canonical Shot Model):**
    - Do **NOT** split a shot into parallel `action` / `camera` / `dialogue` / `audio` silos (which break sequential ordering when music cuts or SFX triggers mid-shot) or 5 separate atomic beat types (which break simultaneous events like smiling *while* zooming in with `{SFX}`).
    - Inside each `shots[]` item, `beats[]` is the **single source of truth** using only 2 beat types:
      - `direction`: weaves visual action, camera framing/movement, `{SFX}` foley cues, and shot-level music/silence transitions together in natural chronological and simultaneous prose. Global BGM genre/tempo/mix policy still lives in `soundPolicy` / `clipAudio`.
      - `line`: structured speech with `speaker`, `mode` (`synced` | `offscreen` | `vo` | `inner_monologue`), `delivery`, and `text` (so creators can edit lines safely without breaking quotes/speaker syntax, and lint/QA can accurately measure Thai speech density).
    - **Format Support Matrix:**
      - **Single presenter / simultaneous events:** `direction` weaves movement + camera move + music cut + `{SFX}` seamlessly; `line` holds spoken Thai with delivery cue.
      - **Multi-speaker dialogue / skit / off-screen person:** interleave `direction` reaction beats with `line` beats (`synced` and `offscreen`) across multiple turns in the same shot.
      - **Voiceover / Narrated Story / GRWM:** interleave short `direction` and `line (mode: "vo")` segments so each VO phrase maps directly to the visual moment it plays over (never dump all VO at the end of a long `direction` block).
      - **Flexible per-character speech mode:** the same character may switch between `inner_monologue`, `synced`, and `offscreen` across or within shots.
      - **Silent / ASMR / Dance (`clipAudio.noSpeech == true`):** emit `direction` beats only (zero `line` beats).
    - **Stage 1 vs Stage 2 Audio Punctuation:** in Stage 1 Thai `direction` beats, write SFX in **plain natural Thai with NO `{ }` braces** (e.g., `เสียงผ้าเสียดสีเบา ๆ ตอนชายกระโปรงขยับ`) and place opening camera framing in `beats[0]`. The Stage 2 English compiler converts those plain Thai sound descriptions into `{English SFX}` wrapped in braces for HappyWan.
    - **Backward Compatibility:** legacy flat shot fields (`action`, `camera`, `dialogue`, `audio`) and legacy beat types (`action`, `sfx`) remain accepted when loading older D1 plans and are auto-normalized for display/assembly.

---

## 2. Slim LLM JSON Output Contract (`schemaVersion: "2.0"` — Backward-Compatible Extension)

All v2.1–v2.5 fields are optional so legacy `v1.4` and earlier `v2.0` plans stored in D1 continue to load and validate. New LLM outputs (v2.5) emit `shots[].beats[]` (`direction` + `line`) directly and omit redundant flat `action` / `camera` / `dialogue` / `audio` fields:

```json
{
  "schemaVersion": "2.0",
  "presetId": "before-after",
  "archetype": "visual_proof",
  "overview": "1-2 sentences summarizing the 9:16 video, mood, and central event",
  "visualDirection": "Setting, time, light source & direction, color palette, and natural texture",
  "character": "Concise summary of main character (auto-filled from characters[] if omitted)",
  "characters": [
    {
      "name": "Mai",
      "role": "Presenter",
      "onScreen": true,
      "appearance": "Consistent face, hair, wardrobe, build, skin tone",
      "voice": "Gender, age, timbre, Thai natural Bangkok accent, pace, no announcer delivery",
      "imageRef": "@Image4",
      "audioRef": "@Audio1"
    }
  ],
  "voiceDirection": "Summary of vocal persona(s), emotion, pace, and delivery mode",
  "performanceDirection": "Overall acting style, intensity, and restraint",
  "soundPolicy": "Mix balance, ambience, BGM policy (e.g. live voices only, no background music)",
  "cameraGrammar": "Continuity rules (e.g. raw smartphone UGC look, single location, do not cross axis)",
  "ending": "Exact closing frame and hold without extra lines",
  "referenceMappings": [
    {
      "code": "@Image1",
      "role": "Product reference",
      "retain": "Exact product shape, material, color, and authentic logo",
      "ignore": "Store background, discount badges, price text, watermarks"
    }
  ],
  "objectInventory": [
    "1x product (@Image1): starts on desk, held in shot 2, ends on desk"
  ],
  "shots": [
    {
      "index": 1,
      "startSec": 0,
      "endSec": 5,
      "tag": "",
      "beats": [
        { "type": "direction", "text": "Medium full shot, upbeat music playing. Subject slowly spins so the skirt (@Image1) flares, then stops leaning slightly. Music cuts abruptly to silence. She looks at camera smiling while the camera smoothly zooms in on her face {crisp sparkle chime}." },
        { "type": "line", "speaker": "Mai", "mode": "synced", "delivery": "smiling, casual", "text": "บทพูดไทยสั้น ๆ" },
        { "type": "direction", "text": "She holds the smile steadily as the music softly fades out." }
      ]
    }
  ]
}
```

Legacy optional fields on `shots[]` (accepted for older D1 plans only; omitted in new v2.5 LLM outputs): `action`, `camera`, `dialogue`, `audio`. Legacy `beats[].type` values (`action`, `sfx`) are normalized to `direction` (`sfx` wrapped in `{...}`).

Forbidden LLM fields: `videoPrompt`, `audience`, `hook`, `script`, `cta`, `rationale`, `onScreenText`, `r2vPrompt`, `product`, `projectId`, `revision`, `status`, `stage`, `createdAt`.

---

## 3. Deterministic Go Screenplay Assembler Output Format

`backend/internal/usecase/prompt/assembler.go` deterministically builds `videoPrompt` while preserving the 6 section headers parseable by `happyWanPromptParser.ts`:

```text
[OVERVIEW]
9:16 vertical short-form affiliate video (20s total, 4 shots, generate_audio enabled).
<overview>

[REFERENCE MAPPING]
- @Image1:
  Role: <role>
  Retain: <retain>
  Ignore: <ignore>

[OVERALL SETUP]
<visualDirection>
Characters & Voices:
- Character 1 | <name> (on-screen, image ref: @ImageN, voice ref: @AudioN): <appearance> Voice: <voice>
Voice Direction: <voiceDirection>
Performance Direction: <performanceDirection>
Camera Grammar: <cameraGrammar>
Sound Policy: <soundPolicy>

[SHOT 1 (0.0–5.0s)]
- <direction beat text weaving action, camera, {SFX}, and music cues>
- <formatted line beat matching mode:>
  - synced:          Speaker (delivery): "text"
  - offscreen:       Speaker (off-screen, delivery): "text"
  - vo:              Narrator (VO, over visuals, delivery): "text" (or <Speaker> (VO, over visuals, delivery): "text")
  - inner_monologue: Speaker (inner monologue, no lip-sync, delivery): "text"
- <subsequent direction / line beats in exact chronological order>

Ending: <ending>

[OBJECT & PHYSICS LOCKS]
- <objectInventory items + @VideoN segment locks + physics/continuity invariants>

[ACTION-SPEECH LOCK]
- <voice-mode-specific lock: character | narrator | offscreen_person | none + Thai Bangkok accent + @AudioN locks>

[NEGATIVE PROMPT]
- <default invariants + voice-mode / sound-policy negatives>
```

*(When `len(s.Beats) > 0`, `assembler.go` emits ONLY chronological `beats[]` and MUST NOT emit duplicate `- Action:`, `- Camera:`, `- Dialogue:`, or `- Audio:` lines. Legacy `- Action / - Camera / - Dialogue / - Audio` output is kept strictly as a fallback when `len(s.Beats) == 0`.)*

---

## 4. 3-Tier Single-Hop Multi-Model Role × Preset Routing

Configured via optional env vars (or Cloudflare Worker `/provider-config`); OpenRouter (`https://openrouter.ai/api/v1`) can serve Gemini Flash, Claude Sonnet, and Qwen through the existing OpenAI-compatible adapter. Every optional tier falls back gracefully to `LLM_CREATIVE_MODEL` / `LLM_API_KEY` / `LLM_BASE_URL` when unset:

| Tier / Role | Env Vars | Recommended Model | Presets / Usage | Est. Stage 1 Cost/Clip |
|---|---|---|---|---|
| **Tier 1 — Base Creative** | `LLM_CREATIVE_MODEL` (fallback `LLM_MODEL`) | DeepSeek V4.1 Flash *(Deploy.com)* | `product-demo`, `before-after`, `tryon-fit`, `unboxing-asmr`, `allure-dance` + fallback for all creative calls | ~฿0.07 |
| **Tier 2 — Thai Social / POV** | `LLM_SOCIAL_MODEL`, `LLM_SOCIAL_API_KEY`, `LLM_SOCIAL_BASE_URL`, `LLM_SOCIAL_TEMPERATURE` | Gemini Flash *(Google AI / OpenRouter)* | `pov-review`, `problem-compare` *(+ legacy `lifestyle-grwm`, `edutainment-tips`)* | ~฿0.3–฿0.6 |
| **Tier 3 — Legacy Story** | `LLM_STORY_MODEL`, `LLM_STORY_API_KEY`, `LLM_STORY_BASE_URL`, `LLM_STORY_TEMPERATURE` | Claude Sonnet *(Anthropic / OpenRouter)* | Legacy `emotional-drama`, `relatable-comedy` only (older D1 plans) | ~฿1.8–฿2.5 |
| **Stage 2 — HappyWan Compiler** | `LLM_COMPILER_MODEL`, `LLM_COMPILER_API_KEY`, `LLM_COMPILER_BASE_URL`, `LLM_COMPILER_TEMPERATURE` | DeepSeek V4.1 Flash *(or A/B test Qwen)* | All presets (compile Thai storyboard → English HappyWan prompt) | ~฿0.07 |
| **Layer 2 — Visual QA Critic** | `LLM_QA_MODEL`, `LLM_QA_API_KEY`, `LLM_QA_BASE_URL` | GLM 5.3 Flash *(Deploy.com, supports video input)* | All presets (physics, continuity, factuality, voice-mode QA) | ~฿0.03 |

*(Cost figures are rough estimates assuming ~6k input + ~4k output tokens per Stage 1 call; calibrate against real provider usage logs after rollout.)*

---

## 5. Implementation Scope (v2.5 Handoff)

The v2.5 chronological 2-type screenplay beats implementation scope (`direction` + `line`) across `backend/` and `web-v2/` is tracked in [TASK-SCREENPLAY-BEATS.md](file:///Users/atidc/Works/App/AffiliateVideo/docs/handoffs/TASK-SCREENPLAY-BEATS.md).

*(Previous v2.2 rollout — `visual_proof`/`visual_rhythm` archetypes, Directing DNA presets, and 3-tier routing — has already landed.)*

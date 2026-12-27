# Alibaba HappyWan Video Generation Prompt Guide — Repo Contract

- **Official sources:**
  - Alibaba Cloud Model Studio Prompt Guide: https://www.alibabacloud.com/help/en/model-studio/happywan-video-generation-prompt-guide
  - Higgsfield HappyWan R2V API: https://docs.higgsfield.ai/docs/models/happy-wan/reference-to-video
  - Repo provider contract: [higgsfield.md](file:///Users/atidc/Works/App/AffiliateVideo/contracts/provider/higgsfield.md)
- **Last Updated:** 2026-12-26

This document is the Single Source of Truth for how AffiliateVideo structures HappyWan Reference-to-Video (`alibaba/happy-wan/reference-to-video`) prompts. Both the LLM System Prompt and the deterministic Go prompt assembler MUST follow this format.

---

## 1. Core Principles (Verified from Official Guide)

1. **6-Part Prompt Architecture** (matches `happyWanPromptParser.ts` section aliases):
   1. `[OVERVIEW]` — 1–2 sentences summarizing style, format (`9:16` vertical), central event, and tone.
   2. `[REFERENCE MAPPING]` — explicit `@Image1`, `@Image2`, ... entries using **One Job Per Reference** (`Role`, `Retain`, `Ignore`).
   3. `[OVERALL SETUP]` — base environment, lighting, color palette, recurring character lock, and persistent world rules.
   4. `[SHOT N (start.0–end.0s) — TAG]` — chronological multi-shot timed beats covering `0.0` to `targetDurationSeconds` (`2–45s`) with `Action`, `Camera`, `Dialogue`, and `Audio`.
   5. `[OBJECT & PHYSICS LOCKS]` — exact object inventory (`count | owner | initial state | final state`), contact/weight physics, and no-spawn/no-teleport/no-disappear rules (app-injected; hidden in Structured View, visible in Raw Prompt).
   6. `[ACTION-SPEECH LOCK]` & `[NEGATIVE PROMPT]` — mouth-clearance rule and negative constraints (app-injected; hidden in Structured View, visible in Raw Prompt).

2. **`@ImageN` Reference Syntax (One Job Per Reference):**
   - Every attached image MUST be referenced with `@Image1`, `@Image2`, ... matching the exact `image_urls` order sent to Higgsfield (`1–49` product images + `0–1` character sheet = max `50` total).
   - Always state **both** what to inherit (`Retain`) and what to exclude (`Ignore`), e.g. exclude Shopee promo badges, discount labels, watermarks, price tags, and store backgrounds.
   - When sending multimodal images to the Creative LLM, label each image part explicitly (`@Image1 (Product reference #1):`, ..., `@ImageN (Character sheet reference):`).

3. **Single-Pass Multi-Shot Timed Beats (`2–45s`):**
   - Divide the requested `targetDurationSeconds` into sequential non-overlapping ranges:
     - `10s`: 2–3 shots
     - `15s` (default): 3–4 shots
     - `20s`: 4 shots
     - `30s`: 5–6 shots
   - Each shot's end state MUST match the next shot's start state.

4. **Native Synchronized Audio & Thai Dialogue (`generate_audio: true`):**
   - HappyWan generates video, speech, SFX, and ambience concurrently in a single pass.
   - Never tell HappyWan `"characters never speak"` unless the user explicitly requested a silent clip.
   - Include spoken lines directly inside each shot (`Dialogue: "..."`) with explicit Thai delivery cues (`Thai, natural conversational tone, warm and upbeat`).
   - Keep Thai dialogue concise: **≤ 4–5 Thai characters per second** (e.g., 5s shot ≈ 20–25 chars max) so speech finishes naturally inside the shot duration.
   - Specify concrete SFX / ambience / BGM cues per shot in `Audio:`.

5. **Concrete Visual & Physical Micro-Actions:**
   - Write `Action` and `Camera` in **English** using observable physical verbs, body orientation, hand contact points, weight transfer, fabric drape, and lighting direction.
   - Avoid vague marketing/abstract labels inside shots (e.g. avoid `"proof #1"`, `"CTA"`, `"looks amazing"`, `"feels comfortable"` — describe what the camera sees instead).

6. **Single-Character Default (Identity Stability):**
   - Default to **1 main character** (or hands-only demo) unless the user brief explicitly asks for multiple people. Unreferenced extra characters drift in face/wardrobe across shots.

7. **No Rendered On-Frame Text:**
   - Never ask HappyWan to render Thai captions, subtitles, price tags, or promo badges inside the video frames. Only the authentic product logo visible on `@ImageN` may appear.

---

## 2. Slim LLM JSON Output Contract (`schemaVersion: "2.0"`)

To cut LLM output tokens by ~50–60% and eliminate duplicate/conflicting text, **the LLM MUST NOT generate `videoPrompt`, `audience`, `hook`, `script`, `cta`, `rationale`, `onScreenText`, or `r2vPrompt`**. It outputs only one concise JSON object:

```json
{
  "schemaVersion": "2.0",
  "overview": "1-2 short English sentences summarizing the vertical 9:16 product demo and tone (English only, no Thai)",
  "visualDirection": "English setting, lighting, color palette, and visual style",
  "character": "English locked spec for 1 main character (or hands-only demo)",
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
      "tag": "HOOK",
      "action": "Concrete English visual and physical action referencing @Image1",
      "camera": "English shot scale and camera movement",
      "dialogue": "บทพูดไทยสั้น ๆ เป็นธรรมชาติ (หรือเว้นว่างถ้าเป็นช็อตเงียบ)",
      "audio": "English SFX, ambience, and BGM direction"
    }
  ]
}
```

---

## 3. Deterministic Go Assembler Output Format

The Go backend (`backend/internal/usecase/prompt/assembler.go`) deterministically builds `videoPrompt` from the v2.0 JSON above, keeping `[OBJECT & PHYSICS LOCKS]`, `[ACTION-SPEECH LOCK]`, and `[NEGATIVE PROMPT]` strictly consistent and 100% parseable by `web/src/features/prompt_studio/parser/happyWanPromptParser.ts`:

```text
[OVERVIEW]
9:16 vertical short-form affiliate video (<targetDuration>s total, <N> shots, generate_audio enabled).
<overview>

[REFERENCE MAPPING]
- @Image1:
  Role: <role>
  Retain: <retain>
  Ignore: <ignore>

[OVERALL SETUP]
<visualDirection>
Character Lock: <character>

[SHOT 1 (0.0–5.0s) — HOOK]
- Action: <action>
- Camera: <camera>
- Dialogue: <dialogue>
- Audio: <audio>

[OBJECT & PHYSICS LOCKS]
- <each item from objectInventory>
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

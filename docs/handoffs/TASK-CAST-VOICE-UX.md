# TASK-CAST-VOICE-UX (v2.4 Revision) — Remove Forced `speakingRole` & Horizontal Cast Row Box

- **Status:** `READY_FOR_CODING`
- **Source of Truth:**
  - [happywan-prompt-guide.md](file:///Users/atidc/Works/App/AffiliateVideo/contracts/provider/happywan-prompt-guide.md) (v2.4 — Section 1.8 Cast & Voice Model)
  - [HappyWan.md](file:///Users/atidc/Works/App/AffiliateVideo/docs/archive/HappyWan.md) (Updated: *Memories of Youth*, *Rainy Windowsill*, *Repair Shop*, *Hedgehog* examples)
- **Target Apps:** `web-v2/` + `backend/` (**strictly DO NOT touch `web/`, `app/`, or `web-v2/src/features/create_project/components/ShopeeSyncCard.tsx`**)

---

## 1. What Changed from v2.3 → v2.4

1. **DO NOT force `speakingRole` per character (per updated `HappyWan.md`):**
   - In HappyWan's official examples, the **same character** switches naturally across shots/beats within one video:
     - *Memories of Youth*: heroine alternates `inner monologue` → `synced dialogue` → `inner monologue` → `silent`.
     - *Rainy Windowsill*: cat switches on-screen `synced` → paw close-up `off-screen` → back to `synced`.
     - *Repair Shop*: technician speaks on-screen → answers `off-screen`.
     - *Hedgehog*: Grandpa speaks `off-screen` behind prop → revealed on-screen; Little Hedgehog mixes timbre `@Audio1` + vocal track `@Audio4`.
   - Therefore, remove **all UI and prompt locking** that forces a character into `synced` / `inner_monologue` / `offscreen` / `silent` for the whole clip.
   - `cast[]` defines ONLY:
     - **Identity (`visualSource`: `ai | saved | upload | offscreen`, `name`, `characterId`, `imageUrl`)**
     - **Voice Identity (`voiceSource`: `ai | voice_reference | vocal_track`, `voiceTraits`, `audioUrl`)**
   - Let `LLM_CREATIVE` decide shot-by-shot when each on-screen character speaks on camera, speaks off-screen during a product close-up, uses inner monologue (no lip-sync), or stays silent (only `visualSource == "offscreen"` restricts a character from appearing on frame).
2. **Add clip-level `clipAudio.noSpeech` toggle:**
   - Only when the user explicitly turns on **`ไม่มีเสียงคนพูดทั้งคลิป`** (`clipAudio.noSpeech = true`), strip all dialogue/line beats, drop speech/narrator `@AudioN` (while **keeping** `bgm.audioUrl` if `bgm.mode == "bgm_reference"`!), and emit strict no-speech lock + negative prompt.
3. **UX Layout Fix for Section `ตัวละคร`:**
   - Wrap the entire `ตัวละคร` list in a **rectangular box container** (`.m-cast-box`).
   - Lay out all cast member cards **+ the `+ เพิ่ม` button** in **one single horizontal scrollable row** (`.m-cast-row`, left-right swipe/scroll).

---

## 2. Target UI Spec (`web-v2/src/features/create_project/CreateProjectScreen.tsx` + `mobile-app.css`)

### Section A: **ตัวละคร** (inside rectangular container `.m-cast-box`)
```text
ตัวละคร                                                    1/3
┌─────────────────────────────────────────────────────────────┐
│ [ ┌────────┐  ┌────────┐  ┌────────┐ ]  ← scroll ซ้าย-ขวา → │
│ │  (AI)    │  │ [รูป]  │  │   +    │                        │
│ │          │  │  🎤    │  │  เพิ่ม  │                        │
│ │ ตัวละคร1 │  │ น้องเมย์ │  │        │                        │
│ │ เสียง AI │  │ ไฟล์เสียง│  │        │                        │
│ └────────┘  └────────┘  └────────┘                         │
└─────────────────────────────────────────────────────────────┘
```
- **CSS requirements:**
  - `.m-cast-box`: `background: #1c1c1e; border: 1px solid rgba(255, 255, 255, 0.09); border-radius: 14px; padding: 10px;`
  - `.m-cast-row`: `display: flex; flex-wrap: nowrap; align-items: stretch; gap: 8px; overflow-x: auto; -webkit-overflow-scrolling: touch;` (hide/thin scrollbar cleanly like `.m-pick-grid` / `.m-avatar-row`)
  - `.m-cast-card` (compact vertical square/portrait card inside row): `flex: 0 0 92px;` (consistent width so row scrolls horizontally without wrapping), centered avatar (`48px`), mic badge (when `voiceSource !== 'ai' && audioUrl` is present), single-line truncated `name`, and short `voiceSource` label (`เสียง AI`, `ยืมเนื้อเสียง`, `เสียงพูดตรง ๆ` — **NO `พูดในจอ / เสียงในใจ / ไม่พูด` pill**).
  - `.m-cast-add-card`: same height/width style in the same row with `+` icon and `เพิ่ม` (or `คนหลังกล้อง`) when `cast.length < MAX_CAST_MEMBERS`.
- **Empty state (0 cast members):** show compact centered placeholder `ไม่มีคนในจอ` inside the same row right beside the `+ เพิ่ม` card.

### Character & Voice Bottom Sheet (tapping any cast card)
- **REMOVE** the entire `รูปแบบการพูดของคนนี้` (`speakingRole`) selector.
- Keep ONLY:
  1. **ตัวตน (Visual):** `AI สร้างให้` | `เลือกจากคลัง` (show mic badge on saved chars with `voiceAudioUri`) | `อัปโหลดรูปใหม่` (image + name + faceConsent) | `ไม่ปรากฏในเฟรม (เสียงนอกจออย่างเดียว)` (`offscreen`)
  2. **เสียงของตัวละครนี้ (`voiceSource`):**
     - `AI สร้างเสียงให้` (`ai`) + optional `voiceTraits` input (placeholder เช่น `หญิงวัย 25 เสียงใส พูดสบาย ๆ ไม่เหมือนผู้ประกาศ`)
     - `ยืมเนื้อเสียงจากไฟล์` (`voice_reference` — ใช้เนื้อเสียงพูดบทที่ AI เขียน)
     - `ใช้เสียงพูดในไฟล์ตรง ๆ` (`vocal_track` — ใช้คำพูดและจังหวะจากไฟล์ที่อัดมา)
     - Explicit `voiceConsent` checkbox when uploading a new audio file.
  - When uploading a new character + binding a voice file in this sheet, `createCharacter` continues saving **that character's own** `sourceUri` + `voiceAudioUri` together.
  - Keep delete button to remove this cast member.

### Section B: **เสียงบรรยาย & เพลงประกอบ** (`clipAudio`)
1. **ไม่มีเสียงคนพูดทั้งคลิป (`noSpeech` toggle):**
   - Switch at top of card (`ปิด` by default; preset `unboxing-asmr` and `allure-dance` default `true`, others default `false`).
   - When `true`: hide the `Narrator VO` section and show concise note `ไม่สร้างเสียงคนพูดทั้งคลิป (เน้นภาพ / SFX / เพลง — ไปพากย์เองใน Editor ได้)`. **BGM selector stays enabled** so `allure-dance` can use AI music or uploaded BGM!
2. **เสียงผู้บรรยาย (Narrator VO)** (shown only when `!noSpeech`):
   - Toggle `ปิด` / `เปิด` → `ai` (+ optional `voiceTraits`), `voice_reference`, or `vocal_track` (upload + consent).
3. **เพลงประกอบ (BGM):** 3-option selector (`AI จัดให้` / `ไม่มีเพลง` / `ใช้ไฟล์เพลงของฉัน` + upload + consent).

---

## 3. Target Backend Spec (`backend/`)

1. **`backend/internal/domain/prompt.go`:**
   - Add `NoSpeech bool` (`json:"noSpeech,omitempty"`) to `ClipAudioSpec`.
   - Keep `SpeakingRole` tag on `CastMemberSpec` as optional `omitempty` (deprecated for backward compatibility with any existing D1 payloads) — do **NOT** require it in `ValidateCastAndClipAudio` and allow empty string `""`.
   - Remove validation error on missing/empty `speakingRole`.
2. **`backend/internal/adapter/llm/prompt_templates.go` & `playbooks.go`:**
   - When building Cast & Voice prompt instructions:
     - Do NOT output forced per-character speaking-role locks (`"must speak on camera"`, `"never lip-sync"`, etc.) based on `speakingRole`.
     - If `clipAudio.noSpeech == true`: emit strict `NO SPEECH` override (no dialogue, no VO, no lip movement; keep BGM instructions if `bgm.mode == "bgm_reference"` or `ai`).
     - If `clipAudio.noSpeech == false`: explicitly state that **each on-screen character may naturally switch between on-screen synced dialogue, off-screen voice during product close-ups, inner monologue (no lip-sync), and silent beats per shot** as best serves the story (per `docs/archive/HappyWan.md`); ONLY `visualSource == "offscreen"` restricts a character from appearing in frame.
     - Preserve exact `@ImageN` and `@AudioN` mode labels (`voice_reference` vs `vocal_track` vs `bgm_reference`).
3. **`backend/internal/usecase/prompt/sanitizer.go`, `assembler.go`, `service.go`:**
   - Drive no-speech enforcement from `plan.ClipAudio != nil && plan.ClipAudio.NoSpeech` (or legacy `voiceMode == "none"` when `Cast` & `ClipAudio` are absent).
   - **IMPORTANT:** In `orderedAudioRefs` and `sanitizeAudioMappings`, when `clipAudio.noSpeech == true`:
     - Drop cast and narrator speech `@AudioN` references.
     - **KEEP** `clipAudio.bgm.audioUrl` as `@Audio1` when `clipAudio.bgm.mode == "bgm_reference"`.
   - In `assembler.go`:
     - Under `Characters & Voices:`, list each character's identity (`on-screen` or `off-screen only`), `appearance`, `voice`/`voiceTraits`, `imageRef`, and `audioRef` — without forcing a whole-clip speaking mode per character.
     - Add no-speech lock + negative prompt only when `noSpeech` (or legacy `voiceMode == "none"`).
     - Keep `- No background music or score.` when `bgm.mode == "none"`.
   - In `server/wallet_generation.go` & `web-v2/src/features/prompt_studio/PromptStudioScreen.tsx`:
     - When `clipAudio.noSpeech == true`, omit cast/narrator speech audio refs from `references`, while still keeping `bgm_audio` if attached.
     - When submitting `cast[]` from `web-v2`, omit or leave `speakingRole` empty so backend never locks it.

---

## 4. Allowed / Forbidden Files

- **Allowed:**
  - `backend/internal/domain/prompt.go` (+ `prompt_test.go`)
  - `backend/internal/adapter/llm/{prompt_templates.go,playbooks.go,openai_compat_test.go}`
  - `backend/internal/usecase/prompt/{service.go,sanitizer.go,assembler.go,service_test.go,sanitizer_test.go}`
  - `backend/internal/server/wallet_generation.go` (+ tests)
  - `web-v2/src/features/create_project/{CreateProjectScreen.tsx,createProjectRules.ts,createProjectRules.test.ts,briefPresets.ts}`
  - `web-v2/src/features/prompt_studio/{videoPromptPlan.ts,videoPromptPlan.test.ts,PromptStudioScreen.tsx}`
  - `web-v2/src/styles/mobile-app.css`
- **Forbidden (DO NOT MODIFY):**
  - `web/` (original app at `:8081`)
  - `app/` (Flutter)
  - `web-v2/src/features/create_project/components/ShopeeSyncCard.tsx`

---

## 5. Verification Commands (Must Pass Before Reporting)

```bash
cd /Users/atidc/Works/App/AffiliateVideo/backend && CGO_ENABLED=0 go test -count=1 ./... && go vet ./...
cd /Users/atidc/Works/App/AffiliateVideo && node --test worker/test/*.test.mjs
cd /Users/atidc/Works/App/AffiliateVideo/web-v2 && npm test && npm run typecheck && npx vite build
```
*(Pre-existing `src/features/prompt_studio/components/AiRefineBar.tsx:5:7 TS6133` may remain untouched.)*

# TASK-SCREENPLAY-BEATS — Chronological 2-Type Screenplay Beats (`direction` + `line`)

- **Status:** `READY_FOR_CODING`
- **Target Apps:** `backend/` + `web-v2/` (**FORBIDDEN: `web/`, `app/`, `worker/`, `extension/`**)
- **Related Contracts & Specs:**
  - [happywan-prompt-guide.md](file:///Users/atidc/Works/App/AffiliateVideo/contracts/provider/happywan-prompt-guide.md) (v2.5)
  - [creative-plan.schema.json](file:///Users/atidc/Works/App/AffiliateVideo/contracts/creative-plan.schema.json)
  - [02-ux-ui-spec.md](file:///Users/atidc/Works/App/AffiliateVideo/docs/02-ux-ui-spec.md) (§4.2)
  - [03-architecture.md](file:///Users/atidc/Works/App/AffiliateVideo/docs/03-architecture.md) (§6.4)
  - [HappyWan.md](file:///Users/atidc/Works/App/AffiliateVideo/docs/archive/HappyWan.md) (*Interweave visual content with shooting techniques*, *When sounds start and stop*, *Voices / Character dialogue / Voiceover*)

## Context & Problem Statement

โครงสร้าง `PromptShot` เดิมที่แยก 4 `field` คู่ขนาน (`action` / `camera` / `dialogue` / `audio`) และ `assembler.go` ที่ปล่อย `- Action / - Camera / - Beat / - Dialogue / - Audio` ซ้อนกัน ทำให้เกิดปัญหาหลัก 2 ข้อ:

1. **ลำดับเหตุการณ์ขาด (Sequential Failure):** เมื่อแยกเป็น 4 ก้อนคู่ขนาน user และ HappyWan ไม่รู้ว่าเหตุการณ์ไหนเกิดก่อน-หลัง (เช่น เพลงเล่นอยู่ → เพลงหยุดกะทันหัน → ยิ้ม → `{SFX}` ดัง → พูด `"หวานแบบฝรั่งเศสเลยเนอะ"`)
2. **เหตุการณ์ที่เกิดพร้อมกันขาด (Simultaneous Failure):** การแตกเป็น 5 `beat` types ย่อย (`action` / `camera` / `sfx` / `music` / `line`) เรียงแถวเดี่ยว ไม่รองรับเหตุการณ์ที่เกิดพร้อมกัน (เช่น *"มองกล้องแล้วยิ้มกว้างขึ้น **พร้อมกับ** กล้อง `zoom in` ไปที่ใบหน้า **พร้อมกับ** `{เสียงปิ๊ง}`"*)

**ทางออกที่ Product Owner อนุมัติแล้ว — Model B (Chronological 2-Type Screenplay Beats):**
- ใช้ `shots[].beats[]` เป็น Single Source of Truth ภายในแต่ละ `shot` โดยมีเพียง 2 `type` หลัก:
  - **`direction`:** ผสานภาพ/ท่าทาง, มุมกล้อง/การเคลื่อนกล้อง, `{SFX}` และจังหวะเพลง/ความเงียบไว้ในเนื้อเรื่องเดียว → รองรับทั้งเหตุการณ์ก่อน-หลังและพร้อมกัน
  - **`line`:** เก็บบทพูดแบบมีโครงสร้าง (`speaker`, `mode`: `synced` | `offscreen` | `vo` | `inner_monologue`, `delivery`, `text`) → รองรับวิดีโอตอบโต้หลายตัวละคร, วิดีโอ `VO` สลับท่อนคลอภาพ, เสียงในใจ, และป้องกัน user แก้ `syntax` พังพร้อมให้ `lint`/QA นับความเร็วพูดภาษาไทยได้แม่น
- คง backward compatibility เต็มรูปแบบกับ plan เก่าใน D1 ที่ยังมี `action`/`camera`/`dialogue`/`audio` หรือ legacy `beat.type` (`action`, `sfx`)

---

## 1. Backend Domain & Validation (`backend/internal/domain/`)

### 1.1 `backend/internal/domain/prompt.go`
- เพิ่ม constants สำหรับ 2-type screenplay beats และ modes:
  ```go
  const (
      BeatTypeDirection = "direction"
      BeatTypeLine      = "line"
      // Legacy beat types accepted for backward compatibility with older D1 plans.
      BeatTypeAction = "action"
      BeatTypeSFX    = "sfx"

      BeatModeSynced         = "synced"
      BeatModeOffscreen      = "offscreen"
      BeatModeVO             = "vo"
      BeatModeInnerMonologue = "inner_monologue"
  )
  ```
- อัปเดต comment บน `ShotBeat` และ `PromptShot` เพื่อระบุชัดเจนว่า:
  - `PromptShot.Beats` คือ canonical shot body (v2.5)
  - `Action`, `Camera`, `Dialogue`, `Audio` เป็น legacy/optional fields เพื่อ backward compatibility กับ D1 plans เก่าเท่านั้น

### 1.2 `backend/internal/domain/prompt_validate.go`
- อัปเดต `validateV2()` ของแต่ละ `s` ใน `p.Shots`:
  - ตรวจ `s.Index >= 1`, `s.StartSec >= 0`, `s.EndSec > s.StartSec` เหมือนเดิม
  - รองรับทั้ง canonical `beats[]` และ legacy `action`+`camera`:
    - หาก `len(s.Beats) >= 1`: validate ทุก `beat`:
      - `type` (lowercased/trimmed) ต้องเป็นหนึ่งใน `direction`, `line`, `action`, `sfx`
      - `strings.TrimSpace(b.Text)` ต้องไม่ว่าง
      - หาก `b.Mode != ""` (lowercased/trimmed) ต้องเป็นหนึ่งใน `synced`, `offscreen`, `vo`, `inner_monologue`
    - มิฉะนั้น (legacy shot ที่ไม่มี `beats`): ต้องมี `strings.TrimSpace(s.Action) != ""` และ `strings.TrimSpace(s.Camera) != ""`

### 1.3 `backend/internal/domain/prompt_test.go`
- เพิ่ม unit tests:
  - `beats`-only shot (ไม่มี `action`/`camera`/`dialogue`/`audio`) ผ่าน `Validate()`
  - reject `beats` ที่มี `type` ไม่ถูกต้อง, `mode` ไม่ถูกต้อง, หรือ `text` ว่าง
  - คง test ของ legacy shot (`action` + `camera` โดยไม่มี `beats`) ให้ผ่านเหมือนเดิม

---

## 2. Backend LLM Playbooks & Compiler (`backend/internal/adapter/llm/`)

### 2.1 `backend/internal/adapter/llm/playbooks.go`
- อัปเดต JSON schema ใน `creativeCorePrompt` และ `compilerCorePrompt`:
  - แต่ละ `shots[]` ใช้ **`beats[]` (`direction` + `line`)** เป็นหลัก และ **ไม่ให้ LLM สร้าง `action` / `camera` / `dialogue` / `audio` แบบซ้ำซ้อน** ใน output ใหม่
  - กำหนดตัวอย่าง `beats[]` ที่แสดงทั้งลำดับก่อน-หลังและเหตุการณ์พร้อมกัน (เช่น เปิดด้วยเพลง → หยุดกะทันหัน → ยิ้มพร้อมกล้อง `zoom in` และ `{SFX}` → `line`)
- อัปเดต **format exemplars** ทั้งหมดใน `creativeFormatExemplar`:
  - `narrated_story` / `narrator`: **ซอย `direction` และ `line (mode: "vo")` สลับกันเป็นท่อนสั้น ๆ** เพื่อผูกว่าเสียงบรรยายท่อนไหนคลออยู่บนภาพช่วงไหน (ห้ามกอง `VO` ไว้ท้าย `direction` ยาวรวดเดียว)
  - `dialogue_skit` / `offscreen_person`: ใช้ `direction` reaction beats สลับ `line` (`synced` / `offscreen`) หลาย turn ใน `shot` เดียว
  - `none` / `visual_asmr` / `visual_rhythm`: ใช้ `direction` beats อย่างเดียว (ผสานมุมกล้อง + `{SFX}` + จังหวะเพลง) และไม่มี `line` beat
- อัปเดตกฎ Stage 2 Pure English rule ใน `compilerCorePrompt`:
  - `beats[type="direction"].text` ต้องเป็นภาษาอังกฤษล้วน (ครอบ foley/SFX ด้วย `{...}`)
  - `beats[type="line"].text` คงบทพูดภาษาไทย verbatim 100%

### 2.2 `backend/internal/adapter/llm/prompt_templates.go`
- ปรับ feedback/compile instructions ให้พูดถึง `beats[]` (`direction` + `line`) แทนการสั่งให้สร้างหรือแก้ไข flat `action` / `camera` / `dialogue` / `audio` fields
- เมื่อ `allSilent` เป็นจริง ให้ย้ำชัดเจนว่า emit เฉพาะ `direction` beats และห้าม emit `line` beats

---

## 3. Backend Assembler, Sanitizer & Service (`backend/internal/usecase/prompt/`)

### 3.1 `backend/internal/usecase/prompt/assembler.go`
- เมื่อ `len(s.Beats) > 0` ใน `AssembleHappyWanPrompt`:
  - ปล่อยเฉพาะ `beats[]` เรียงตามลำดับเวลาจริงภายใน `[SHOT N (start.0–end.0s)]` — **ห้ามปล่อย `- Action:`, `- Camera:`, `- Dialogue:`, `- Audio:` ซ้ำซ้อน**
  - รูปแบบการปล่อยแต่ละ `beat`:
    - `direction` (หรือ legacy `action`): `- <text>`
    - legacy `sfx`: `- {<text>}` (ตรวจไม่ให้ wrap `{}` ซ้อนถ้ามีอยู่แล้ว)
    - `line` (เฉพาะเมื่อ `!allSilent`): `- <formatBeatLine(beat)>` โดย:
      - `synced`: `Speaker (delivery): "text"`
      - `offscreen`: `Speaker (off-screen, delivery): "text"`
      - `vo`: `Narrator (VO, over visuals, delivery): "text"` (หรือ `<Speaker> (VO, over visuals, delivery): "text"`)
      - `inner_monologue`: `Speaker (inner monologue, no lip-sync, delivery): "text"`
- เมื่อ `len(s.Beats) == 0` (legacy plans): คง output แบบ `- Action / - Camera / - Dialogue / - Audio` เดิมไว้ทุกประการ
- อัปเดต `scenesFromShots`:
  - `VisualAction`: รวมข้อความจาก `direction`/`action`/`sfx` beats (fallback `s.Action`)
  - `Voiceover`: รวมข้อความจาก `line` beats (fallback `s.Dialogue`)
  - เพื่อไม่ให้ `plan.Scenes` mirror ว่างเมื่อ `s.Action`/`s.Dialogue` ไม่ได้ถูกกรอก

### 3.2 `backend/internal/usecase/prompt/sanitizer.go`
- `enforceNoSpeech`: กรอง `type == "line"` ออกจาก `s.Beats` (คง `direction`/`action`/`sfx` ไว้) และเคลียร์ `s.Dialogue`
- `sanitizeShotDurations`: เมื่อ `len(s.Beats) > 0` ให้คำนวณจำนวนตัวอักษรภาษาไทยจาก `line` beats (fallback `s.Dialogue` เมื่อไม่มี `beats`) เพื่อให้การขยายเวลา `shot` ทำงานแม่นแม้ไม่มี `s.Dialogue`
- `sanitizeImageTags` และ `sanitizeVideoMappings`: ตรวจสอบให้แน่ใจว่า clamp `@ImageN` / `@VideoN` ครอบคลุมทุก `s.Beats[j].Text` (ทั้ง `direction` และ `line`)
- อัปเดต `formatBeatLine`:
  - `vo`: ใส่ `VO, over visuals` (หากยังไม่มีคำว่า `vo`)
  - `inner_monologue`: ใส่ `inner monologue, no lip-sync` (หากยังไม่มีคำว่า `inner`)
  - `offscreen`: ใส่ `off-screen` (หากยังไม่มีคำว่า `off-screen`/`offscreen`)
- **Invariant สำคัญเรื่อง `syncDialogueFromBeats`:** ถ้ายังคง `syncDialogueFromBeats` ไว้เพื่อ compat กับ legacy consumers/tests ต้องมั่นใจว่า **`assembler.go` ไม่อ่าน `s.Dialogue` เมื่อ `len(s.Beats) > 0`** (ระบุ invariant นี้ไว้ใน comment ของทั้ง 2 จุด)

### 3.3 `backend/internal/usecase/prompt/service.go`
- ขยาย `shotPatch` ให้รองรับ `Beats *[]domain.ShotBeat` (`json:"beats"`):
  ```go
  type shotPatch struct {
      Beats    *[]domain.ShotBeat `json:"beats"`
      Action   *string            `json:"action"`
      Camera   *string            `json:"camera"`
      Dialogue *string            `json:"dialogue"`
  }
  ```
- ใน `EditComponent` (`shot-N`):
  - เมื่อ `patch.Beats != nil`: validate ว่าเหลืออย่างน้อย 1 beat ที่ `text` ไม่ว่าง, normalize `action`→`direction` และ `sfx`→`direction` (หุ้ม `{...}`), บันทึกลง `shotsCopy[i].Beats`, และเคลียร์ legacy `Action`/`Camera`/`Dialogue`/`Audio` ของ `shot` นั้นให้ว่างเพื่อให้ `Beats` เป็น single source of truth
  - คงการ handle legacy `action`/`camera`/`dialogue` patch เดิมไว้สำหรับ client เก่า
  - รัน `SanitizePlan(&next)`, อัปเดต `next.Scenes = scenesFromShots(next.Shots, next.Audio)`, reset `next.Stage = domain.PromptStageStoryboard` (เมื่อมี compiler), และประกอบ `next.VideoPrompt = ClampVideoPromptLength(AssembleHappyWanPrompt(next))`
- ใน `Compile`:
  - เปลี่ยน logic การ preserve บทพูดภาษาไทยใน `beats[]` จากการเช็ค `len(compiled.Beats) == len(plan.Beats)` มาเป็น **จับคู่ `line` beats ตามลำดับภายในแต่ละ `shot`** (เพื่อให้ยัง preserve บทพูดไทย verbatim ได้ 100% แม้ Stage 2 compiler จะรวมหรือแตก `direction` beat)

---

## 4. Frontend (`web-v2/` เท่านั้น)

### 4.1 `web-v2/src/features/prompt_studio/videoPromptPlan.ts`
- อัปเดต `ShotBeat.type` เป็น `'direction' | 'line' | 'action' | 'sfx' | string`
- ปรับ `PromptShot.action` และ `PromptShot.camera` ให้เป็น optional (`action?: string; camera?: string;`) และ parse อย่างปลอดภัยเมื่อไม่มีค่า
- Export pure helper `normalizeShotBeats`:
  ```ts
  export function normalizeShotBeats(shot: {
    beats?: ShotBeat[];
    action?: string;
    camera?: string;
    dialogue?: string;
    audio?: string;
  }): ShotBeat[]
  ```
  - หาก `shot.beats && shot.beats.length > 0`: normalize `'action'` → `'direction'`, `'sfx'` → `'direction'` (หุ้ม `{...}` หากยังไม่มี), คง `'direction'` และ `'line'` ตามลำดับเดิมเป๊ะ
  - หากไม่มี `beats` (legacy flat shot): สังเคราะห์ 1 `direction` beat จาก `camera` + `action` + `audio` (เท่าที่มี) และเพิ่ม 1 `line` beat ถ้า `dialogue` มีข้อความ (ข้ามกรณี `(เงียบ...` หรือ `none`)

### 4.2 `web-v2/src/features/prompt_studio/parser/happyWanPromptParser.ts`
- รองรับการ parse บรรทัด chronological beats ภายใน `[SHOT N]` blocks (แยก `line` ที่มี speaker/quotes ออกจาก `direction` lines) โดยคง legacy `- Action:` / `- Camera:` / `- Dialogue:` / `- Audio:` parsing ไว้ครบถ้วน
- ปรับ `ParsedShot.action`/`camera` ให้ยังเป็น string (ว่างได้) และมี `beats?: ShotBeat[]` เสมอเมื่อ parse จาก v2.5 prompt
- คง `updateShotInPrompt` fallback ให้ใช้งานได้ไม่พัง

### 4.3 `web-v2/src/features/prompt_studio/lint/promptLint.ts`
- ปรับ `runPromptLint` ให้รองรับ `beats`:
  - `thai_speech_pacing`: นับจำนวนตัวอักษรภาษาไทยจาก `beats` (`type === 'line'`) เมื่อมี `beats` (fallback `shot.dialogue`)
  - `image_tag_bounds` / `video_tag_bounds`: ตรวจ `@ImageN` และ `@VideoN` ครอบคลุมทั้งใน `rawPrompt` และ `beats`

### 4.4 `web-v2/src/features/prompt_studio/components/ShotTimeline.tsx` & `web-v2/src/styles/mobile-app.css`
- **Shot Card (อ่านจากบนลงล่างรอบเดียวเข้าใจทั้งลำดับและสิ่งที่เกิดพร้อมกัน):**
  - แสดงผลจาก `normalizeShotBeats(shot)` ตามลำดับเวลาจริง
  - **`direction` beat:** ข้อความบรรยายที่ highlight inline `@ImageN` เป็น `chip` และ `{SFX}` เป็น audio `tag`
  - **`line` beat:** แยกหน้าตาและ `label` ชัดเจนตาม `mode`:
    - `synced`: speech `bubble` (`💬 <Speaker> · พูดในกล้อง` + `delivery` + `"<text>"`)
    - `offscreen`: off-screen speaker `bubble` (`🗣️ <Speaker> · พูดนอกเฟรม`)
    - `vo`: voiceover audio strip (`🎙️ <Speaker/ผู้บรรยาย> · เสียงบรรยายคลอภาพ (VO · ไม่ขยับปาก)`)
    - `inner_monologue`: thought `bubble` (`💭 <Speaker> · เสียงในใจ (ไม่ขยับปาก)`)
  - หาก `shot` ไม่มี `line` beat เลย: แสดง `badge` `ไม่มีเสียงพูด · เน้นภาพและเสียงประกอบ`
- **Shot Edit Sheet (`แก้ Shot N`):**
  - แก้ไข `beats[]` เรียงตามลำดับเวลา:
    - ปุ่มสลับลำดับ `↑` / `↓` และปุ่มลบ `beat` (disable เมื่อเหลือ 1 `beat`)
    - ปุ่ม `+ เพิ่มเหตุการณ์ (ภาพ/กล้อง/เสียง)` และ `+ เพิ่มบทพูด` (ซ่อนปุ่มเพิ่มบทพูดเมื่อ `noSpeech === true`)
  - `direction` row: `textarea` สำหรับบรรยายภาพ/กล้อง/`{SFX}`/จังหวะเพลงภาษาไทย
  - `line` row: input `speaker` (รองรับ `datalist`/suggestions จาก `characters` + `cast`), select `mode` (`พูดในกล้อง` / `นอกเฟรม` / `เสียงบรรยาย VO` / `เสียงในใจ`), input `delivery`, และ `textarea` คำพูดภาษาไทย
  - กดบันทึกแล้วเรียก `onSaveShot(shot.index, { beats })` (ไม่ส่ง empty `text` beats)

### 4.5 `web-v2/src/features/prompt_studio/PromptStudioScreen.tsx`
- อัปเดต `handleSaveShot` ให้รับ `{ beats?: ShotBeat[]; action?: string; dialogue?: string; camera?: string }`
- ส่ง `noSpeech` (จาก `clipAudio?.noSpeech === true` หรือ `voiceMode === 'none'`) และ `speakerSuggestions` (ชื่อจาก `plan.characters` / `preview.cast`) เข้า `ShotTimeline`
- ปรับ `lintResult` ให้ส่ง `effectiveShots` (ที่มี `beats`) เข้า `runPromptLint` เพื่อตรวจความยาวบทพูดภาษาไทยได้แม่นยำกับ v2.5 plans

---

## 5. Allowed Files, Acceptance Criteria & Verification

### Allowed Files / Scope
- **`backend/`:**
  - `internal/domain/prompt.go`
  - `internal/domain/prompt_validate.go`
  - `internal/domain/prompt_test.go`
  - `internal/adapter/llm/playbooks.go`
  - `internal/adapter/llm/prompt_templates.go`
  - `internal/adapter/llm/openai_compat_test.go` *(update/add tests if affected)*
  - `internal/usecase/prompt/assembler.go`
  - `internal/usecase/prompt/sanitizer.go`
  - `internal/usecase/prompt/sanitizer_test.go`
  - `internal/usecase/prompt/service.go`
  - `internal/usecase/prompt/service_test.go`
- **`web-v2/`:**
  - `src/features/prompt_studio/videoPromptPlan.ts`
  - `src/features/prompt_studio/videoPromptPlan.test.ts`
  - `src/features/prompt_studio/parser/happyWanPromptParser.ts`
  - `src/features/prompt_studio/parser/happyWanPromptParser.test.ts`
  - `src/features/prompt_studio/lint/promptLint.ts`
  - `src/features/prompt_studio/lint/promptLint.test.ts` *(if exists, else create)*
  - `src/features/prompt_studio/components/ShotTimeline.tsx`
  - `src/features/prompt_studio/PromptStudioScreen.tsx`
  - `src/styles/mobile-app.css`

### Forbidden Files
- ห้ามแตะ `web/`, `app/`, `worker/`, `extension/` และห้ามเพิ่ม npm/Go dependency ใหม่

### Acceptance Criteria
1. **Sequential + Simultaneous Events:** `shot` ที่มี `direction` (*เพลงเล่น → เพลงหยุดกะทันหัน → ยิ้มพร้อมกล้อง `zoom in` และ `{เสียงปิ๊ง}`*) ตามด้วย `line` ผ่าน `Validate()`, `AssembleHappyWanPrompt()`, และแสดงบน `ShotTimeline` ตามลำดับจริงโดยไม่มี `- Action / - Camera / - Dialogue / - Audio` ซ้ำซ้อน
2. **Multi-Speaker Dialogue & Off-Screen:** `shot` ที่มี `line (synced)` + `direction` + `line (synced)` + `line (offscreen)` แสดงผลแยก `speaker` และ `mode` ชัดเจน และ compile ออกมาตรง syntax HappyWan
3. **Interleaved Voiceover (VO):** `direction` + `line (vo)` สลับท่อน แสดงแถบเสียงพากย์ (`VO · ไม่ขยับปาก`) และ compile เป็น `VO, over visuals`
4. **Inner Monologue Switch:** ตัวละครเดียวกันสลับ `inner_monologue` → `synced` ใน `shot` เดียวได้ทั้ง backend และ UI
5. **Silent / ASMR / Dance (`noSpeech`):** `enforceNoSpeech` ลบ `line` beats ออกหมด เหลือเฉพาะ `direction`; หน้า Edit Sheet ซ่อนปุ่ม `+ เพิ่มบทพูด`
6. **Legacy Backward Compatibility:** D1 plan เก่าที่มีแค่ `action`/`camera`/`dialogue`/`audio` (ไม่มี `beats`) และ legacy `beat.type` (`action`/`sfx`) ยัง validate, assemble, lint และแสดงผลใน `ShotTimeline` ได้ครบไม่พัง
7. **Component-Level Editing Isolation:** การแก้ `beats[]` ของ `Shot N` ใน Edit Sheet สร้าง Revision ใหม่โดยไม่ทับ `shot` อื่น และ Stage 2 `Compile` preserve `line.text` ภาษาไทยได้ 100% แม้จำนวน `direction` beats เปลี่ยน

### Mandatory Verification Commands
```bash
# Backend (Go)
cd backend && CGO_ENABLED=0 go test ./...
cd backend && go vet ./...

# Web v2 (React + TypeScript + Vite)
cd web-v2 && npm test
cd web-v2 && npm run typecheck
cd web-v2 && npm run build
```

### Handoff Report
เขียนรายงานฉบับเต็มลง **`docs/handoffs/reports/TASK-SCREENPLAY-BEATS-report.md`** (สถานะ `READY_FOR_TEST` หรือ `BLOCKED`) พร้อมรายการไฟล์ที่แก้, ผลรันคำสั่งตรวจจริงทั้งหมด, และหลักฐานการ test ตามกติกาใน `AGENTS.md` §4.6

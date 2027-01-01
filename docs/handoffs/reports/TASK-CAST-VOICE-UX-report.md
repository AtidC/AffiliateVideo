# TASK-CAST-VOICE-UX Report (v2.4 Revision)

- **Status:** `READY_FOR_TEST`
- **Source Spec:** [TASK-CAST-VOICE-UX.md](file:///Users/atidc/Works/App/AffiliateVideo/docs/handoffs/TASK-CAST-VOICE-UX.md) (v2.4), [happywan-prompt-guide.md](file:///Users/atidc/Works/App/AffiliateVideo/contracts/provider/happywan-prompt-guide.md) (v2.4 Section 1.8), [HappyWan.md](file:///Users/atidc/Works/App/AffiliateVideo/docs/archive/HappyWan.md) (*Memories of Youth*, *Rainy Windowsill*, *Repair Shop*, *Hedgehog*)

---

## 1. สรุปการแก้ไข (v2.3 → v2.4)

### 1) เอา `speakingRole` ที่บังคับรูปแบบการพูดออกทั้งหมด
- **Backend (`backend/`):**
  - [prompt.go](file:///Users/atidc/Works/App/AffiliateVideo/backend/internal/domain/prompt.go):
    - เพิ่ม `NoSpeech bool` (`json:"noSpeech,omitempty"`) ใน `ClipAudioSpec` และ helper `IsNoSpeech(ca)`
    - คง `CastMemberSpec.SpeakingRole` เป็น `json:"speakingRole,omitempty"` (deprecated สำหรับ backward compatibility) และถอด validation error ของ `speakingRole` ออกจาก `ValidateCastAndClipAudio` (รองรับค่าว่างและ legacy values โดยไม่บังคับล็อก)
    - ปรับ `DeriveVoiceModeFromCast` ให้อ้างอิงเฉพาะ `clipAudio.noSpeech` และ `visualSource` (`offscreen` vs on-screen) โดยไม่เช็ก `speakingRole` (กรณี `cast` ว่างและ `!noSpeech` และ `!narrator.enabled` จะ derive เป็น `offscreen_person` เพื่อไม่ให้ขัดกับ `noSpeech=false`)
    - เปลี่ยน `CastAllSilentAndNoNarrator` เป็น deprecated alias ชี้ไป `IsNoSpeech`
  - [playbooks.go](file:///Users/atidc/Works/App/AffiliateVideo/backend/internal/adapter/llm/playbooks.go):
    - เปลี่ยนกฎ `Cast Speaking Role Compliance` เป็น `Dynamic Per-Shot Speech Mode` ปล่อยให้ `LLM_CREATIVE` สลับ `synced` / `offscreen` / `inner_monologue` (no lip-sync) / silent ระดับ shot/beat ได้อิสระ (มีเฉพาะ `visualSource == "offscreen"` ที่ห้ามเห็นหน้าใน frame และ `clipAudio.noSpeech` ที่ห้ามพูดทั้งคลิป)
    - ปรับ `creativeVoiceModeModule` และ `compilerVoiceModeGuidance` ของโหมด `character` ให้รองรับการสลับโหมดการพูดราย shot
  - [prompt_templates.go](file:///Users/atidc/Works/App/AffiliateVideo/backend/internal/adapter/llm/prompt_templates.go):
    - ใช้ `domain.IsNoSpeech(req.ClipAudio)` แทน `CastAllSilentAndNoNarrator`
    - ใน `castAndClipAudioLines` เอาประโยคบังคับตาม `speakingRole` ออกทั้งหมด ระบุเฉพาะ identity (`on-screen` / `offscreen`), `voiceTraits`, และ `@ImageN` / `@AudioN` mode labels (`voice_reference`, `vocal_track`, `bgm_reference`)
    - เมื่อ `clipAudio.noSpeech == true`: emit `No Speech: ENABLED`, drop cast & narrator speech `@AudioN`, และ **คง `bgm.audioUrl` เป็น `@Audio1`** เมื่อ `bgm.mode == "bgm_reference"`
  - [sanitizer.go](file:///Users/atidc/Works/App/AffiliateVideo/backend/internal/usecase/prompt/sanitizer.go):
    - เปลี่ยนเงื่อนไข `enforceNoSpeech` และ `syncDialogueFromBeats` เป็น `domain.IsNoSpeech(p.ClipAudio)` (หรือ legacy `voiceMode == "none"` เมื่อไม่มี `cast` / `clipAudio`)
    - ใน `orderedAudioRefs` เอาเงื่อนไข skip ตาม `SpeakingRoleSilent` ออกทั้งหมด; เมื่อ `noSpeech == true` จะ drop เฉพาะ cast/narrator speech `@AudioN` และยังคง `bgm.audioUrl` เป็น `@Audio1`
  - [assembler.go](file:///Users/atidc/Works/App/AffiliateVideo/backend/internal/usecase/prompt/assembler.go):
    - ลบ `Inner monologue lock` / `Silent character lock` ที่ผูกกับ `speakingRole` ออกทั้งหมด
    - เพิ่ม `Flexible per-shot speech mode` สำหรับ on-screen cast และ `Off-screen identity lock` เฉพาะตัวละครที่ `visualSource == "offscreen"`
    - คง no-speech lock/negative เมื่อ `IsNoSpeech` (หรือ legacy `none`) และคง `- No background music or score.` เมื่อ `bgm.mode == "none"`
  - [service.go](file:///Users/atidc/Works/App/AffiliateVideo/backend/internal/usecase/prompt/service.go):
    - ล้าง `VoiceAudioURL` และ `SecondaryVoiceAudioURL` เมื่อ `domain.IsNoSpeech` เป็น `true` ทั้งใน `Generate` และ `Compile`
  - [wallet_generation.go](file:///Users/atidc/Works/App/AffiliateVideo/backend/internal/server/wallet_generation.go):
    - ใน `expectedCastAudioURLs` เอาเงื่อนไข skip ตาม `SpeakingRoleSilent` ออก และเมื่อ `domain.IsNoSpeech(ca)` จะคืนเฉพาะ `bgm.audioUrl` (ถ้ามี)
    - ใน `handleCreateGenerationRun` ข้าม `voice_audio` refs ทั้งใน `allAudioURLs` และ `refs` เมื่อ `domain.IsNoSpeech(plan.ClipAudio)` โดยยังคง `bgm_audio` ไว้

- **Frontend (`web-v2/`):**
  - [videoPromptPlan.ts](file:///Users/atidc/Works/App/AffiliateVideo/web-v2/src/features/prompt_studio/videoPromptPlan.ts):
    - เปลี่ยน `CastMemberSpec.speakingRole` เป็น optional `@deprecated` (parse เฉพาะเมื่อ payload เก่ามีค่า ไม่ default-force `'synced'`)
    - เพิ่ม `noSpeech?: boolean` ใน `ClipAudioSpec` และ `parseClipAudio`
    - ปรับ `deriveVoiceModeFromCast` ให้เช็ก `clipAudio?.noSpeech` และ `visualSource` เท่านั้น
    - ปรับ `buildDeterministicReferences` ให้ข้าม cast/narrator `voice_audio` เมื่อ `clipAudio?.noSpeech === true` แต่ยังคง `bgm_audio` (และ `PromptStudioScreen.tsx` เรียกใช้ helper นี้ตรง ๆ ใน `confirmGenerate()`)
  - [briefPresets.ts](file:///Users/atidc/Works/App/AffiliateVideo/web-v2/src/features/create_project/briefPresets.ts):
    - เอา `speakingRole` ออกจาก `PresetCastDefaultSpec` / `getPresetCastDefaults`
    - เพิ่ม `noSpeech: boolean` โดยตั้งค่า `true` เฉพาะ `unboxing-asmr` และ `allure-dance` (preset อื่นเป็น `false`)
  - [createProjectRules.ts](file:///Users/atidc/Works/App/AffiliateVideo/web-v2/src/features/create_project/createProjectRules.ts):
    - ลบ `SPEAKING_ROLE_LABELS` และ `speakingRole` ออกจาก `DraftCastMember` / `createDefaultCastMember` / `createPresetCastState`
    - ปรับ `VOICE_SOURCE_LABELS` เป็น `เสียง AI`, `ยืมเนื้อเสียง`, `เสียงพูดตรง ๆ`
    - เพิ่ม `noSpeech` ใน `DraftClipAudio` (default `false`) และปรับ `validateCastAndClipAudioSubmission` ให้ข้าม audio validation ของ cast/narrator เมื่อ `noSpeech == true` (ยัง validate `bgm_reference` ตามเดิม)

### 2) UX Layout Fix ใน `web-v2` (`.m-cast-box` & `.m-cast-row` + `noSpeech` toggle)
- [CreateProjectScreen.tsx](file:///Users/atidc/Works/App/AffiliateVideo/web-v2/src/features/create_project/CreateProjectScreen.tsx):
  - Section **ตัวละคร** (`{state.cast.length}/{MAX_CAST_MEMBERS}`): ครอบด้วย `.m-cast-box` และวาง cast cards (`.m-cast-card`) + ปุ่มเพิ่ม (`.m-cast-add-card` `เพิ่ม`) ใน row เดียว `.m-cast-row` เลื่อนซ้าย-ขวาได้
  - Empty state (0 ตัวละคร): แสดงกล่อง `ไม่มีคนในจอ` ข้างปุ่ม `+ เพิ่ม` ใน row เดียวกัน
  - ลบ `speakingRole` pill ออกจาก cast card แสดงเฉพาะ avatar `48px` (พร้อม mic dot เมื่อมีไฟล์เสียงผูกอยู่), `name` บรรทัดเดียว (ellipsis), และ `voiceSource` label สั้น ๆ
  - ลบ section `รูปแบบการพูดของคนนี้` (`speakingRole`) ออกจาก Character & Voice bottom sheet เหลือเฉพาะ `1. ตัวตน` (`ai` / `saved` / `upload` / `offscreen` label `ไม่ปรากฏในเฟรม`) และ `2. เสียงของตัวละครนี้` (`ai` + `voiceTraits` placeholder `หญิงวัย 25 เสียงใส พูดสบาย ๆ ไม่เหมือนผู้ประกาศ`, `voice_reference`, `vocal_track` + upload + explicit `voiceConsent`)
  - Section **เสียงบรรยาย & เพลงประกอบ**: เพิ่ม switch **`ไม่มีเสียงคนพูดทั้งคลิป`** ด้านบนสุด เมื่อเปิดจะซ่อน `Narrator VO` และแสดงข้อความอธิบายสั้น ๆ โดยที่ **BGM selector ยังใช้งานได้ปกติ**
  - เมื่อ submit: ไม่ส่ง `speakingRole`, ไม่ upload/ส่ง cast & narrator speech audio เมื่อ `noSpeech == true` (ยังคง `bgm_audio` ได้)
- [mobile-app.css](file:///Users/atidc/Works/App/AffiliateVideo/web-v2/src/styles/mobile-app.css):
  - เพิ่ม `.m-cast-box`, `.m-cast-row`, `.m-cast-add-card`, `.m-cast-add-icon` และปรับ `.m-cast-card` (`flex: 0 0 92px`), `.m-cast-avatar` (`48px`), `.m-cast-empty`, `.m-cast-name`, `.m-cast-voice-text` ตาม spec (ลบ `.m-cast-list`, `.m-cast-meta`, `.m-cast-sub`, `.m-cast-role-pill`, `.m-cast-add-btn`)

### 3) Unit Tests ที่อัปเดต
- [prompt_test.go](file:///Users/atidc/Works/App/AffiliateVideo/backend/internal/domain/prompt_test.go)
- [openai_compat_test.go](file:///Users/atidc/Works/App/AffiliateVideo/backend/internal/adapter/llm/openai_compat_test.go)
- [sanitizer_test.go](file:///Users/atidc/Works/App/AffiliateVideo/backend/internal/usecase/prompt/sanitizer_test.go)
- [service_test.go](file:///Users/atidc/Works/App/AffiliateVideo/backend/internal/usecase/prompt/service_test.go)
- [prompt_test.go](file:///Users/atidc/Works/App/AffiliateVideo/backend/internal/server/prompt_test.go) (เพิ่ม `domain` import และ `TestExpectedCastAudioURLsRespectsNoSpeech`)
- [createProjectRules.test.ts](file:///Users/atidc/Works/App/AffiliateVideo/web-v2/src/features/create_project/createProjectRules.test.ts)
- [videoPromptPlan.test.ts](file:///Users/atidc/Works/App/AffiliateVideo/web-v2/src/features/prompt_studio/videoPromptPlan.test.ts)

### Forbidden Files Check
- ไม่ได้แก้ไข `web/`, `app/`, หรือ `web-v2/src/features/create_project/components/ShopeeSyncCard.tsx`

---

## 2. ผลคำสั่ง Verification (Section 5)

| คำสั่ง | ผลลัพธ์ |
|---|---|
| `cd /Users/atidc/Works/App/AffiliateVideo/backend && go vet ./...` | Exit 0 (no warnings) |
| `cd /Users/atidc/Works/App/AffiliateVideo/backend && CGO_ENABLED=0 go test -count=1 ./...` | PASS ทุก package (16/16 test packages) |
| `node --test worker/test/*.test.mjs` | PASS (21/21 tests, 0 failed) |
| `cd /Users/atidc/Works/App/AffiliateVideo/web-v2 && npm test` | PASS (17 test files, 147/147 tests) |
| `cd /Users/atidc/Works/App/AffiliateVideo/web-v2 && npm run typecheck` | Exit 0 (0 TypeScript errors) |
| `cd /Users/atidc/Works/App/AffiliateVideo/web-v2 && npx vite build` | Exit 0 (`dist/assets/index-BKLNA47X.css` 127.31 kB, `dist/assets/index-D0Wda_hT.js` 528.88 kB) |

*(หมายเหตุ: การรัน `go test` ต้องใช้สิทธิ์เปิด loopback socket สำหรับ `httptest.NewServer` ใน `adapter/llm`, `adapter/payment`, `adapter/statestore`, `adapter/video`, และ `server`)*

---

## 3. ข้อจำกัด / Follow-up
- `dist/assets/index-D0Wda_hT.js` มี Vite chunk size warning (>500 kB) ตามปกติ
- Multi-cast image quota (`charCount <= 1`) และ `voiceCount <= 2` ใน `generation/service.go` / `higgsfield.go` และ multimodal vision สำหรับ cast image คนที่ 2–3 ใน `openai_compat.go` ยังอยู่นอก scope ของ task นี้ (คงเดิมจาก report v2.3)
- ยังไม่ได้รัน manual visual check บน live browser — สถานะเป็น `READY_FOR_TEST`

# TASK-CREATIVE-OPENROUTER-AND-PROMPT-CRAFT — Stage 1 OpenRouter Multi-Model Routing & Thai Creative Prompt Craft Upgrade

- **Status:** `READY_FOR_IMPLEMENTATION`
- **Target Apps:** `backend/`, `worker/`
- **Forbidden:** `web/`, `web-v2/`, `app/`, `extension/`
- **Core Non-Negotiable Principles:**
  - **Keep Stage 2 Compiler on Deploy.com:** `LLM_COMPILER` ยังคงใช้ `deepseek-ai/deepseek-v4.1-flash-1214` บน `https://api-cdn.deploy.com/api/v1` (พิสูจน์แล้วว่าเร็ว `~16s` และคุ้มค่าสำหรับงาน compile English HappyWan prompt)
  - **Keep Lean Stage 1 Schema & All Safety Locks:** คง lean 6-key JSON schema (`schemaVersion`, `overview`, `visualDirection`, `voiceDirection`, `characters`, `shots`) และคงกฎ strict factuality, untrusted data, NSFW-safe phrasing, และ no-on-frame-text ครบ 100%
  - **Safe Multi-Provider Fallback:** **ห้าม** ส่ง Deploy.com `LLM_API_KEY` ไปที่ `openrouter.ai` เด็ดขาด หากไม่ได้ตั้งทั้ง `LLM_CREATIVE_API_KEY` และ `OPENROUTER_API_KEY` ให้ `creativeClient`, `socialClient`, `storyClient` fallback กลับไปใช้ Deploy.com (`LLM_BASE_URL` + `LLM_API_KEY` + `LLM_MODEL`) พร้อม log `WARN`
  - **Keep Timeout Guardrails Intact:** ห้ามเพิ่ม `DefaultTotalTimeout` (`180s`), `DefaultIdleTimeout` (`45s`), `LLM_TIMEOUT_SECONDS` หรือ `LLM_IDLE_TIMEOUT_SECONDS`

## Related Files

- [playbooks.go](file:///Users/atidc/Works/App/AffiliateVideo/backend/internal/adapter/llm/playbooks.go)
- [openai_compat.go](file:///Users/atidc/Works/App/AffiliateVideo/backend/internal/adapter/llm/openai_compat.go)
- [openai_compat_test.go](file:///Users/atidc/Works/App/AffiliateVideo/backend/internal/adapter/llm/openai_compat_test.go)
- [provider_config.go](file:///Users/atidc/Works/App/AffiliateVideo/backend/internal/adapter/statestore/provider_config.go)
- [main.go](file:///Users/atidc/Works/App/AffiliateVideo/backend/cmd/api/main.go)
- [main_test.go](file:///Users/atidc/Works/App/AffiliateVideo/backend/cmd/api/main_test.go)
- [service.go](file:///Users/atidc/Works/App/AffiliateVideo/backend/internal/usecase/prompt/service.go)
- [service_test.go](file:///Users/atidc/Works/App/AffiliateVideo/backend/internal/usecase/prompt/service_test.go)
- [server.go](file:///Users/atidc/Works/App/AffiliateVideo/backend/internal/server/server.go)
- [prompt_test.go](file:///Users/atidc/Works/App/AffiliateVideo/backend/internal/server/prompt_test.go)
- [provider_config.js](file:///Users/atidc/Works/App/AffiliateVideo/worker/src/provider_config.js)
- [wrangler.toml](file:///Users/atidc/Works/App/AffiliateVideo/worker/wrangler.toml)
- [state.test.mjs](file:///Users/atidc/Works/App/AffiliateVideo/worker/test/state.test.mjs)

---

## 1. Part A — Thai Creative Prompt Craft & Exemplar Overhaul (`playbooks.go`)

### 1.1 เพิ่ม `[THAI CREATIVE CRAFT & HOOK ENGINE]` ใน `creativeCorePrompt`
- **Stop-Scroll First 2 Seconds (In Media Res):** เปิดกลางการกระทำ ความสงสัยจริง ปัญหาประจำวัน หรือ visual beat ที่สะดุดตาทันที — ห้ามเปิดด้วยการทักทายหรือเกริ่นนำแบบโฆษณาทั่วไป
- **Micro-Tension → Visual Payoff Arc:** แม้คลิปยาวแค่ `15s` ก็ต้องมี friction/curiosity/contrast อย่างน้อย 1 จุด (เช่น กลัวไม่ตรงปก, ปัญหาน่ารำคาญในชีวิตจริง, expectation vs reality, เพื่อนแซว, tactile surprise) แล้วคลี่คลายให้เห็นด้วยตาผ่าน `@Image1` — ห้ามเขียนแบบราบเรียบ "หยิบสินค้า → ยิ้ม → ชม → จบ"
- **Authentic Spoken Bangkok Thai (ภาษาพูดจริง ไม่ใช่ภาษาแปลโฆษณา):** ส่งเสริมจังหวะพูดธรรมชาติของ creator ไทย (`เอาจริงนะ`, `ตอนแรกก็...`, `ดูดิ`, `เนี่ย`, `อ่ะ`, `เลย`, `<หัวเราะ>`, `<ถอนหายใจ>`) ให้เข้ากับ persona โดยยังคุมจังหวะ `7–10` base Thai chars/sec และเว้นวรรคหายใจธรรมชาติ
- **Banned Cliché Blacklist (ห้ามใช้เด็ดขาด):**
  - `"ตอบโจทย์"`, `"ยกระดับ"`, `"สัมผัสประสบการณ์"`, `"โดดเด่นมีสไตล์"`, `"คุ้มค่ามาก"`, `"ไม่ผิดหวังแน่นอน"`, `"ใครเจอปัญหาแบบเดียวกัน"`, `"ลองดูชิ้นนี้ก่อน"`, `"วันนี้มีของดีมาแนะนำ"`, `"สวัสดีค่ะ"`, `"สวัสดีครับทุกคน"`
- **De-stiffen Tone Rules:** นำคำกดพลังอย่าง `understated` / `restraint` ออกจาก `creativeCorePrompt` ทั่วไปเพื่อให้ preset พลังสูง (`tryon-fit`, `before-after`, `problem-compare`, `relatable-comedy`, `allure-dance`) มีสีสันและจังหวะจริง คง `understated`/`restraint` ไว้เฉพาะภายใน `emotional-drama` และ `lifestyle-grwm`

### 1.2 Upgrade `creativeArchetypePlaybook` Directing DNA ราย Preset
- **`tryon-fit`:** ขยี้ความกลัวจริงของคนซื้อ (กลัวตัน / กลัวรั้ง / กลัวผ้าบาง / กลัวทรงไม่เข้ากับหุ่นจริง) ด้วย visual movement proof + รีแอ็กชันตรงไปตรงมาเหมือนเพื่อนบอกเพื่อน
- **`before-after`:** เปิดด้วยความหงุดหงิด "Before" ที่ relatable มากใน `1.5s` แรก → เปลี่ยนแปลงจริงแบบต่อเนื่อง → รีแอ็กชันประหลาดใจที่ดูจริง
- **`problem-compare`:** สร้าง contrast คมชัดระหว่างวิธีเดิมที่ยุ่งยาก/น่ารำคาญ vs ความง่ายเมื่อใช้ `@Image1`
- **`allure-dance`:** ระบุ kinetic rhythm, beat-drop timing, camera push/pull และสายตา/attitude shifts ที่คมและมีเสน่ห์ (ยังคง **NSFW-safe & tasteful** ห้ามเขียนแค่หมุนตัวแล้วยิ้มซ้ำ ๆ)
- **`relatable-comedy`:** มุกสังเกตชีวิตจริง/แซวตัวเองแบบไทย, misdirection, และบังคับใส่ **deadpan pause beat `0.5–1.5s`** ก่อนตบมุก
- **`emotional-drama`:** ใช้รายละเอียดชีวิตจริงที่จับต้องได้และ visual subtext นำไปสู่จุดเปลี่ยนอารมณ์ที่มีน้ำหนัก (เลี่ยงบทสำเร็จรูปแบบ Hallmark cliché)

### 1.3 เปลี่ยน `creativeFormatExemplar` ทั้ง 5 Branches
- ลบประโยคตัวอย่างจืด ๆ ออกทั้งหมด:
  - `"ใครเจอปัญหาแบบเดียวกัน  ลองดูชิ้นนี้ก่อน"`
  - `"ว้าว สวยมากเลย  วาดเมื่อไหร่เนี่ย"`
  - `"แค่นี้ก็เหมือนได้รีสตาร์ตวันใหม่แล้ว"`
- แทนที่ด้วยตัวอย่างบทไทย TikTok/Reels ที่สด คม และเป็นภาษาพูดจริง (ใช้ prop กลางที่ไม่ใช่สินค้าจริง เช่น แก้วกาแฟ, สมุดโน้ต, ร่ม, แว่นกันแดด, เสื้อคลุม เพื่อไม่ให้ model คัดลอกข้อเท็จจริงสินค้า และคงโครงสร้าง lean 6-key JSON เดิมทุกประการ)

---

## 2. Part B — OpenRouter Adapter Compatibility & Multi-Model Config Plumbing

### 2.1 OpenRouter Protocol Support (`backend/internal/adapter/llm/openai_compat.go`)
- เพิ่ม helper:
  ```go
  func isOpenRouterURL(baseURL string) bool {
      return strings.Contains(strings.ToLower(baseURL), "openrouter.ai")
  }
  ```
- เพิ่ม struct `openRouterReasoning`:
  ```go
  type openRouterReasoning struct {
      Effort  string `json:"effort,omitempty"`
      Enabled *bool  `json:"enabled,omitempty"`
      Exclude bool   `json:"exclude,omitempty"`
  }
  ```
- เพิ่ม optional fields ใน `chatRequest`:
  - `MaxTokens int `json:"max_tokens,omitempty"``
  - `Reasoning *openRouterReasoning `json:"reasoning,omitempty"``
- อัปเดต `applyReasoningGuards(baseURL, model string, payload *chatRequest)` (เรียกใน `GenerateVideoPromptPlan`, `CheckPromptQA`, `CompileHappyWanPrompt`):
  - **เมื่อ `isOpenRouterURL(baseURL)` เป็น `true`:**
    - ย้าย `payload.MaxCompletionTokens` → `payload.MaxTokens` และ set `payload.MaxCompletionTokens = 0` (ใช้ได้ครบทั้ง Google & Anthropic routes บน OpenRouter)
    - เคลียร์ Deploy.com-only fields เสมอ: `payload.MaxThinkingTokens = 0`
    - แปลง `payload.ReasoningEffort` เป็น `payload.Reasoning` แล้วเคลียร์ `payload.ReasoningEffort = ""`:
      - ถ้า `effort == "none"`: สำหรับ `anthropic/*` ให้ omit `payload.Reasoning` (หรือ set `Enabled: false`); สำหรับ model อื่น (เช่น `google/gemini-*`) ให้ set `Reasoning: &openRouterReasoning{Effort: "none", Exclude: true}`
      - ถ้า `effort != ""` (เช่น `"low"`, `"medium"`, `"high"`): set `Reasoning: &openRouterReasoning{Effort: effort, Exclude: true}`
    - สำหรับ `anthropic/*` models บน OpenRouter:
      - Set `payload.ResponseFormat = nil` (`parsePlan` รองรับ code fences อยู่แล้ว ป้องกัน Anthropic route reject `json_object`)
      - Set `payload.FrequencyPenalty = nil` และ `payload.PresencePenalty = nil`
      - ถ้า `payload.Temperature != nil && *payload.Temperature > 1.0` ให้ clamp เหลือ `1.0`
    - เพิ่ม headers บน HTTP request เมื่อ `isOpenRouterURL(c.baseURL())`:
      - `HTTP-Referer: https://affiliatevideo.app`
      - `X-Title: AffiliateVideo`
  - **เมื่อ `isOpenRouterURL(baseURL)` เป็น `false` (Deploy.com / OpenAI-compat ทั่วไป):**
    - คงพฤติกรรมเดิมทุกประการ (`zai-org/*` clamp `"none"` → `"low"`, `"none"` → `MaxThinkingTokens = 0`)
- อัปเดต `buildLLMMeta(payload)` ให้ log `reasoning_effort` จาก `payload.Reasoning.Effort` ด้วย (เมื่อ `payload.Reasoning != nil`) และ log `max_tokens` เมื่อ `> 0` เพื่อไม่ให้ diagnostics ใน JSONL log หาย

### 2.2 Config Plumbing (`main.go`, `provider_config.go`, `provider_config.js`, `wrangler.toml`)
- เพิ่ม config fields ใหม่:
  - Env: `OPENROUTER_API_KEY` (secret), `LLM_CREATIVE_API_KEY` (optional override secret), `LLM_CREATIVE_BASE_URL`, `LLM_SOCIAL_REASONING_EFFORT`, `LLM_STORY_REASONING_EFFORT`
  - Worker `worker/src/provider_config.js` (`/provider-config`): return `llm.openrouterApiKey`, `llm.creativeApiKey`, `llm.creativeBaseUrl`, `llm.socialReasoningEffort`, `llm.storyReasoningEffort`
  - `backend/internal/adapter/statestore/provider_config.go`: parse ทั้ง 5 fields เข้า `ProviderConfig.LLM`
  - `backend/cmd/api/main.go` (`applyProviderConfig`): set default env ผ่าน `setDefaultEnv`
- **Safe Multi-Provider Routing ใน `backend/cmd/api/main.go`:**
  - `openrouterKey := os.Getenv("OPENROUTER_API_KEY")`
  - `creativeAPIKey := firstNonEmpty(os.Getenv("LLM_CREATIVE_API_KEY"), openrouterKey)`
  - `creativeBaseURL := os.Getenv("LLM_CREATIVE_BASE_URL")`
  - **Safety Guard (สำคัญ):** ถ้า `creativeBaseURL != "" && creativeBaseURL != baseURL && creativeAPIKey == ""` (เช่น `wrangler.toml` ชี้ไป OpenRouter แล้ว แต่ยังไม่ได้ใส่ `OPENROUTER_API_KEY` หรือ `LLM_CREATIVE_API_KEY`):
    - Log `WARN`: `"creative provider API key not configured; falling back to base LLM"`
    - Fallback `creativeClient`, `socialClient`, `storyClient` ไปใช้ `baseAPIKey`, `baseURL`, `os.Getenv("LLM_MODEL")` **ห้ามส่ง Deploy.com key ไป OpenRouter เด็ดขาด**
  - เมื่อ `creativeAPIKey != ""`:
    - `creativeClient` ใช้ `creativeAPIKey`, `firstNonEmpty(creativeBaseURL, baseURL)`, `creativeModel`
    - `socialClient` ใช้ `firstNonEmpty(os.Getenv("LLM_SOCIAL_API_KEY"), creativeAPIKey, baseAPIKey)`, `firstNonEmpty(os.Getenv("LLM_SOCIAL_BASE_URL"), creativeBaseURL, baseURL)`
    - `storyClient` ใช้ `firstNonEmpty(os.Getenv("LLM_STORY_API_KEY"), creativeAPIKey, baseAPIKey)`, `firstNonEmpty(os.Getenv("LLM_STORY_BASE_URL"), creativeBaseURL, baseURL)`
  - `compilerClient` ยังอยู่บน `firstNonEmpty(os.Getenv("LLM_COMPILER_API_KEY"), baseAPIKey)`, `firstNonEmpty(os.Getenv("LLM_COMPILER_BASE_URL"), baseURL)`, `compilerModel` (Deploy.com)
  - `qaClient` ยังอยู่บน `firstNonEmpty(os.Getenv("LLM_QA_API_KEY"), baseAPIKey)`, `firstNonEmpty(os.Getenv("LLM_QA_BASE_URL"), baseURL)`, `firstNonEmpty(qaModel, os.Getenv("LLM_MODEL"))` (Deploy.com — ไม่ fallback ไป OpenRouter เว้นแต่ตั้งค่าเอง)
  - Apply per-tier reasoning effort:
    - `creativeClient`: `firstNonEmpty(os.Getenv("LLM_CREATIVE_REASONING_EFFORT"), globalEffort)`
    - `socialClient`: `firstNonEmpty(os.Getenv("LLM_SOCIAL_REASONING_EFFORT"), creativeEffort, globalEffort)`
    - `storyClient`: `firstNonEmpty(os.Getenv("LLM_STORY_REASONING_EFFORT"), creativeEffort, globalEffort)`
    - `compilerClient`: `firstNonEmpty(globalEffort, "low")`
  - Log startup summary เพิ่ม `creative_base_url`, `compiler_base_url`, `social_model`, `story_model`, `creative_reasoning_effort`, `story_reasoning_effort` (ห้าม log API keys เด็ดขาด)
- **อัปเดต `worker/wrangler.toml` `[vars]`:**
  - คง base Deploy.com vars สำหรับ Compiler & fallback:
    - `LLM_BASE_URL = "https://api-cdn.deploy.com/api/v1"`
    - `LLM_MODEL = "deepseek-ai/deepseek-v4.1-flash-1214"`
    - `LLM_COMPILER_MODEL = "deepseek-ai/deepseek-v4.1-flash-1214"`
    - `LLM_REASONING_EFFORT = "low"`
    - `LLM_MAX_THINKING_TOKENS = "1024"`
  - เพิ่ม OpenRouter Stage 1 Creative vars:
    - `LLM_CREATIVE_BASE_URL = "https://openrouter.ai/api/v1"`
    - `LLM_CREATIVE_MODEL = "google/gemini-2.5-flash"`
    - `LLM_SOCIAL_MODEL = "google/gemini-2.5-flash"`
    - `LLM_STORY_MODEL = "anthropic/claude-sonnet-4"`
    - `LLM_CREATIVE_REASONING_EFFORT = "low"`
    - `LLM_STORY_REASONING_EFFORT = "low"`
    - `LLM_CREATIVE_TEMPERATURE = "0.85"`
    - `LLM_SOCIAL_TEMPERATURE = "0.85"`
    - `LLM_STORY_TEMPERATURE = "0.9"`
  - เพิ่ม comment ใน `wrangler.toml` เตือนการตั้ง secret: `npx wrangler secret put OPENROUTER_API_KEY`

---

## 3. Part C — QA Audit Hardening Fixes (`service.go`, `server.go`)

### 3.1 แก้ Async Storyboard Grid Race Condition (`backend/internal/usecase/prompt/service.go`)
- ใน `applyStoryboardGridOutcome(projectID, jobID, status, url, errMsg)`:
  - อนุญาตให้อัปเดต `latest` เมื่อ `strings.TrimSpace(latest.StoryboardGridJobID) == jobID` **หรือ** `(latest.StoryboardGridStatus == domain.StoryboardGridGenerating && strings.TrimSpace(latest.StoryboardGridJobID) == "")`
  - กรณีหลังให้ set `latest.StoryboardGridJobID = jobID` ด้วย เพื่อรับประกันว่าถ้า user แก้ shot หรือ refine ระหว่างช่วง `1–3s` ที่ Higgsfield `Submit` กำลังวิ่งอยู่ (เกิด `rev 2` ที่ยังไม่มี `jobID`) `rev 2` จะยังได้รับ `StoryboardGridURL` เมื่อเสร็จ ไม่ค้าง `generating` ตลอดไป

### 3.2 รักษา User-Edited `ReferenceMappings` ข้าม `Refine` (`backend/internal/usecase/prompt/service.go`)
- ใน `RefineWithOptions`:
  - ก่อนเรียก `SanitizePlan(&next)` ถ้า `len(next.ReferenceMappings) == 0 && len(productImages) == 0 && strings.TrimSpace(characterImageURL) == "" && len(latest.ReferenceMappings) > 0` ให้ copy `latest.ReferenceMappings` ใส่ `next.ReferenceMappings` ไว้ เพื่อไม่ให้ lean Stage 1 schema ลบค่า Retain/Ignore ที่ user แก้เองใน UI v2 “จัดการ ›”

### 3.3 ตัด Double-404 บน `handleGetPrompt` (`backend/internal/server/server.go`)
- ใน `handleGetPrompt` กรณี `revision == 0`:
  - Fallback ไปเรียก `s.prompts.Plan(projectID, revision)` เฉพาะเมื่อ `err != nil && !errors.Is(err, prompt.ErrNotFound)` (ไม่ต้องยิง D1 ซ้ำรอบ 2 เมื่อไม่มี plan จริง ๆ)

---

## 4. Allowed Files / Scope

**Allowed:**
- `backend/internal/adapter/llm/playbooks.go`
- `backend/internal/adapter/llm/openai_compat.go`
- `backend/internal/adapter/llm/openai_compat_test.go`
- `backend/internal/adapter/statestore/provider_config.go`
- `backend/cmd/api/main.go`
- `backend/cmd/api/main_test.go`
- `backend/internal/usecase/prompt/service.go`
- `backend/internal/usecase/prompt/service_test.go`
- `backend/internal/server/server.go`
- `backend/internal/server/prompt_test.go`
- `worker/src/provider_config.js`
- `worker/wrangler.toml`
- `worker/test/state.test.mjs`

**Forbidden:**
- `web/`
- `web-v2/`
- `app/`
- `extension/`

---

## 5. Testing, Deployment Steps & Acceptance Criteria

### 5.1 Required Unit Tests
- **`backend/internal/adapter/llm/openai_compat_test.go`:**
  - ตรวจ `creativeCorePrompt` ว่ามี `[THAI CREATIVE CRAFT & HOOK ENGINE]` และ Banned Cliché Blacklist และไม่มีประโยค exemplar จืด ๆ เดิม (`"ใครเจอปัญหาแบบเดียวกัน"`, `"วาดเมื่อไหร่เนี่ย"`, `"รีสตาร์ตวันใหม่"`)
  - ตรวจ OpenRouter request (`baseURL = "https://openrouter.ai/api/v1"`): ส่ง `reasoning: {"effort": "low", "exclude": true}`, `max_tokens`, `HTTP-Referer`, `X-Title` และ **ไม่ส่ง** top-level `reasoning_effort` หรือ `max_thinking_tokens` หรือ `max_completion_tokens`
  - ตรวจ OpenRouter + `anthropic/claude-sonnet-4`: omit `response_format`, `frequency_penalty`, `presence_penalty`; clamp `temperature <= 1.0`; และเมื่อ `IsRefine` (`effort == "none"`) ไม่ส่ง `reasoning` (หรือ set `enabled: false`)
  - ตรวจ Deploy.com request (`baseURL = "https://api-cdn.deploy.com/api/v1"`): คง top-level `reasoning_effort`, `max_thinking_tokens`, `max_completion_tokens` เหมือนเดิม
- **`backend/internal/usecase/prompt/service_test.go`:**
  - ทดสอบ async grid submit race: user เรียก `EditComponent` ระหว่าง `Submit` กำลังวิ่ง (เกิด `rev 2` ที่ `StoryboardGridJobID == ""`) แล้วยืนยันว่า `rev 2` เปลี่ยนเป็น `ready` พร้อม `StoryboardGridURL` ได้ครบ
  - ทดสอบ `Refine` รักษา custom `referenceMappings` ของ user เมื่อ lean Stage 1 omit `referenceMappings` และรูปไม่ได้เปลี่ยน
- **`backend/internal/server/prompt_test.go`:**
  - ทดสอบ `GET /v1/projects/{id}/prompts/latest` เมื่อไม่มี plan คืน `404` โดยไม่ double-query store
- **`worker/test/state.test.mjs`:**
  - ตรวจ `/provider-config` return `openrouterApiKey`, `creativeApiKey`, `creativeBaseUrl`, `socialReasoningEffort`, `storyReasoningEffort`

### 5.2 Mandatory Verification Commands
```bash
cd backend && CGO_ENABLED=0 go test ./...
cd backend && go vet ./...
node --test worker/test/*.test.mjs
```

### 5.3 Deployment / Setup Note (สำหรับ Product Owner หลัง Copilot ส่งงาน)
```bash
cd worker
npx wrangler secret put OPENROUTER_API_KEY
npx wrangler deploy
```
*(หรือใส่ `OPENROUTER_API_KEY=...` ใน `.env` เพื่อทดสอบ local ทันทีก่อน deploy Worker)*

### 5.4 Handoff Report
- เมื่อทำเสร็จ ให้ Copilot เขียนรายงานส่งมอบลง `docs/handoffs/reports/TASK-CREATIVE-OPENROUTER-AND-PROMPT-CRAFT-report.md` โดยระบุสถานะ `READY_FOR_TEST` (หรือ `BLOCKED`), รายการ file ที่แก้/เพิ่ม, ผลรันคำสั่งตรวจสอบจริง และข้อควรระวัง (ถ้ามี)

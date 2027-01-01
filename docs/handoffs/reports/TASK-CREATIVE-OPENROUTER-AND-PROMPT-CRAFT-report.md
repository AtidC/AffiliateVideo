# TASK-CREATIVE-OPENROUTER-AND-PROMPT-CRAFT — Handoff Report

- **Status:** `READY_FOR_TEST` (พร้อมให้ test)
- **Date:** 2027-01-01
- **Implementer:** GitHub Copilot (Implementation Engineer)

---

## 1. Files Created / Modified

### Part A — Thai Creative Prompt Craft & Exemplar Overhaul
| File | Change |
|---|---|
| [playbooks.go](/Users/atidc/Works/App/AffiliateVideo/backend/internal/adapter/llm/playbooks.go) | เพิ่ม `[THAI CREATIVE CRAFT & HOOK ENGINE]` ต่อท้าย `creativeCorePrompt` (Stop-Scroll First 2 Seconds, Micro-Tension → Visual Payoff Arc, Authentic Spoken Bangkok Thai, Banned Cliché Blacklist 11 วลี, De-stiffen Tone) • อัปเกรด Directing DNA ราย preset: `tryon-fit` (+Buyer-Fear Hook), `before-after` (+Relatable Irritation Hook), `problem-compare` (+Sharp Contrast Engine), `allure-dance` (+Kinetic Rhythm Direction), `relatable-comedy` (+Observational Thai Humor + deadpan pause บังคับ), `emotional-drama` (+Tangible Life Detail & Visual Subtext), `lifestyle-grwm` (กันโทนเงียบหลุดไป preset อื่น) • เปลี่ยน `creativeFormatExemplar` ทั้ง 5 branches — ลบบทจืดทั้งหมด แทนด้วยบทไทยสด คม ภาษาพูดจริง ใช้ prop กลาง (ร่ม, แว่นกันแดด, กาแฟ) ไม่ใช่สินค้าจริง • ลบคำ `understated`/`restraint` ออกจาก core rule และ preset พลังสูง คงไว้เฉพาะ `emotional-drama` + `lifestyle-grwm` |

### Part B — OpenRouter Adapter Compatibility
| File | Change |
|---|---|
| [openai_compat.go](/Users/atidc/Works/App/AffiliateVideo/backend/internal/adapter/llm/openai_compat.go) | เพิ่ม `isOpenRouterURL()`, struct `openRouterReasoning`, fields `MaxTokens`/`Reasoning` ใน `chatRequest` • เปลี่ยน signature `applyReasoningGuards(baseURL, model, payload)` + เพิ่ม `applyOpenRouterGuards` (ย้าย `max_completion_tokens`→`max_tokens`, เคลียร์ `max_thinking_tokens`, แปลง `reasoning_effort`→`reasoning{effort,exclude}`, Anthropic route: strip `response_format`/penalties + clamp temp ≤ 1.0 + omit reasoning เมื่อ effort=none) • เพิ่ม headers `HTTP-Referer`/`X-Title` ทั้ง 3 call sites (Generate/QA/Compile) • `buildLLMMeta` log `reasoning_effort` จาก `payload.Reasoning.Effort` + `max_tokens` • เพิ่ม helper `ptrFloat64` |

### Part B — Config Plumbing
| File | Change |
|---|---|
| [provider_config.go](/Users/atidc/Works/App/AffiliateVideo/backend/internal/adapter/statestore/provider_config.go) | เพิ่ม parse 5 fields: `OpenRouterAPIKey`, `CreativeAPIKey`, `CreativeBaseURL`, `SocialReasoningEffort`, `StoryReasoningEffort` |
| [provider_config.js](/Users/atidc/Works/App/AffiliateVideo/worker/src/provider_config.js) | `/provider-config` return `openrouterApiKey`, `creativeApiKey`, `creativeBaseUrl`, `socialReasoningEffort`, `storyReasoningEffort` |
| [main.go](/Users/atidc/Works/App/AffiliateVideo/backend/cmd/api/main.go) | Safe Multi-Provider Routing: `creativeAPIKey = firstNonEmpty(LLM_CREATIVE_API_KEY, OPENROUTER_API_KEY)` • **Safety Guard:** ถ้า `creativeBaseURL != baseURL && creativeAPIKey == ""` → log `WARN "creative provider API key not configured; falling back to base LLM"` + fallback creative/social/story ไป base LLM (ห้ามส่ง Deploy.com key ไป OpenRouter) • social/story ใช้ `firstNonEmpty(own key, creativeAPIKey, baseAPIKey)` + base URL ตามลำดับเดียวกัน • `compilerClient`/`qaClient` คงอยู่บน Deploy.com • per-tier reasoning effort (social/story fallback → creative → global; compiler = `firstNonEmpty(global, "low")`) • startup summary เพิ่ม `creative_base_url`, `compiler_base_url`, `social_model`, `story_model`, `social_reasoning_effort`, `story_reasoning_effort` (ไม่ log key) • `applyProviderConfig` setDefaultEnv 5 fields ใหม่ |
| [wrangler.toml](/Users/atidc/Works/App/AffiliateVideo/worker/wrangler.toml) | เพิ่ม OpenRouter Stage 1 vars: `LLM_CREATIVE_BASE_URL="https://openrouter.ai/api/v1"`, `LLM_CREATIVE_MODEL="google/gemini-2.5-flash"`, `LLM_SOCIAL_MODEL="google/gemini-2.5-flash"`, `LLM_STORY_MODEL="anthropic/claude-sonnet-4"`, `LLM_CREATIVE_REASONING_EFFORT="low"`, `LLM_STORY_REASONING_EFFORT="low"`, `LLM_CREATIVE_TEMPERATURE="0.85"`, `LLM_SOCIAL_TEMPERATURE="0.85"`, `LLM_STORY_TEMPERATURE="0.9"` + comment เตือน `npx wrangler secret put OPENROUTER_API_KEY` • คง base Deploy.com vars ครบ (timeout guardrails ไม่ถูกแตะ) |

### Part C — QA Audit Hardening Fixes
| File | Change |
|---|---|
| [service.go](/Users/atidc/Works/App/AffiliateVideo/backend/internal/usecase/prompt/service.go) | **3.1** `applyStoryboardGridOutcome`: อนุญาต adopt outcome เมื่อ `StoryboardGridStatus == generating && StoryboardGridJobID == ""` (rev ที่เกิดจาก user edit ระหว่าง Submit วิ่งอยู่) พร้อม set `StoryboardGridJobID = jobID` — แก้บั๊กค้าง `generating` ตลอดไป • **3.2** `RefineWithOptions`: ก่อน `SanitizePlan` ถ้า lean Stage 1 ไม่คืน `referenceMappings` และรูปไม่เปลี่ยน → copy `latest.ReferenceMappings` คง user-edited Retain/Ignore ไว้ |
| [server.go](/Users/atidc/Works/App/AffiliateVideo/backend/internal/server/server.go) | **3.3** `handleGetPrompt`: fallback ไป `s.prompts.Plan()` เฉพาะเมื่อ error ไม่ใช่ `prompt.ErrNotFound` — ตัด double-404 บน D1 |

### Tests
| File | New Tests |
|---|---|
| [openai_compat_test.go](/Users/atidc/Works/App/AffiliateVideo/backend/internal/adapter/llm/openai_compat_test.go) | `TestThaiCreativeCraftAndHookEngine` (hook engine block, blacklist 11 วลี, ลบบทจืด 3 ประโยค, prop กลาง, de-stiffen, DNA ราย preset) • `TestOpenRouterRequestShaping` (Google route: reasoning/max_tokens/headers + ไม่ส่ง Deploy-only fields; Anthropic: strip response_format/penalties + clamp temp + omit reasoning เมื่อ none; Deploy.com: คงพฤติกรรมเดิม + ไม่มี attribution headers; buildLLMMeta diagnostics) — ใช้ stub `RoundTripper` กัน request หลุดออกอินเทอร์เน็ต |
| [service_test.go](/Users/atidc/Works/App/AffiliateVideo/backend/internal/usecase/prompt/service_test.go) | `TestStoryboardGridOutcomeAdoptsGeneratingRevisionWithoutJobID` (adopt + ไม่ clobber revision ของ job อื่น) • `TestRefinePreservesUserEditedReferenceMappings` (lean Stage 1 ไม่คืน mappings → คง user edit) |
| [prompt_test.go](/Users/atidc/Works/App/AffiliateVideo/backend/internal/server/prompt_test.go) | `TestGetPlanLatest404WithoutDoubleQuery` (404 โดยไม่ double-query) |
| [state.test.mjs](/Users/atidc/Works/App/AffiliateVideo/worker/test/state.test.mjs) | เพิ่ม assertion `openrouterApiKey`, `creativeApiKey`, `creativeBaseUrl`, `socialReasoningEffort`, `storyReasoningEffort` |
| [project_character_test.go](/Users/atidc/Works/App/AffiliateVideo/backend/internal/server/project_character_test.go) | แก้ `TestProjectLatestSyncBestEffort` ให้รอ async `syncProjectLatest` (poll ≤ 1s) — แก้ race ที่เกิดจากการเปลี่ยน sync→async ของ working tree ก่อนหน้า (ดู §4) |

---

## 2. Verification Commands (ผลจริง)

```bash
cd backend && CGO_ENABLED=0 go test ./...
# ok  cmd/api, adapter/{image,llm,payment,statestore,video}, domain, platform/logger,
#     pricing, server, usecase/{character,editor,generation,payment,project,prompt,wallet}
# → ทุก package ok, 0 FAIL

cd backend && go vet ./...
# → VET_OK (ไม่มี finding)

node --test worker/test/*.test.mjs
# ℹ tests 23  ℹ pass 23  ℹ fail 0
```

รันซ้ำ `TestProjectLatestSyncBestEffort` 5 รอบเพื่อยืนยันไม่ flaky → `ok` ทั้ง 5 รอบ

---

## 3. Non-Negotiable Invariants — ยังครบถ้วน

- ✅ **Stage 2 Compiler อยู่บน Deploy.com** — `compilerClient` ไม่เปลี่ยน (`LLM_COMPILER_*` → base), `qaClient` เช่นกัน
- ✅ **Lean 6-key schema + safety locks ครบ** — ไม่แตะ FORBIDDEN fields, strict factuality, untrusted data, NSFW-safe, no-on-frame-text
- ✅ **ห้ามส่ง Deploy.com key ไป OpenRouter** — Safety Guard ใน `main.go` + test ครอบ
- ✅ **Timeout guardrails ไม่ถูกแตะ** — `DefaultTotalTimeout 180s`, `DefaultIdleTimeout 45s`, `LLM_TIMEOUT_SECONDS=180`, `LLM_IDLE_TIMEOUT_SECONDS=45` คงเดิมใน `wrangler.toml`
- ✅ ไม่ log API keys ทุกจุด (startup summary แสดงเฉพาะ base URL / model / effort)

---

## 4. Deviations / Notes สำหรับ QA

1. **`TestProjectLatestSyncBestEffort` แก้ให้รอ async sync:** working tree ก่อนหน้า (task ก่อนหน้า — ไม่ใช่การแก้ของ task นี้) เปลี่ยน `syncProjectLatest` ใน `handleGeneratePrompt` เป็น goroutine (`context.WithoutCancel`) เพื่อไม่ให้ 201 รอ project update แต่ test เดิม assert ทันที → race (FAIL/ok สลับ) ผมแก้ที่ test ให้ poll ≤ 1s แทนการ revert พฤติกรรม async เพราะเป็น intentional latency optimization ของ task ก่อนหน้า หาก Antigravity เห็นว่าควร revert พฤติกรรมแทน แจ้งได้ครับ
2. **OpenRouter test ใช้ stub RoundTripper:** ระหว่าง dev พบว่า test ที่ใช้ URL จริง `https://openrouter.ai/api/v1` หลุดออกอินเทอร์เน็ต (401 จาก OpenRouter จริง) — แก้เป็น stub transport ที่ดัก request ใน process ทำให้ test deterministic และไม่พึ่งเน็ต
3. **`LLM_CREATIVE_REASONING_EFFORT` ใน wrangler.toml เปลี่ยนจาก `"none"` → `"low"`** ตาม spec ของ task (§2.2) — หมายเหตุ: ค่าเดิม `"none"` ถูก override ด้วยค่าใหม่ตามใบสั่งงาน
4. **Deployment ยังไม่ทำ** (เป็นขั้นตอนของ Product Owner ตาม §5.3 ของ task):
   ```bash
   cd worker
   npx wrangler secret put OPENROUTER_API_KEY
   npx wrangler deploy
   ```
   ก่อนใส่ secret: creative tier จะ fallback ไป base LLM พร้อม log WARN (ไม่พัง แค่ยังไม่ใช้ OpenRouter)

## 5. Open Risks / Follow-ups

- ยังไม่ได้ทดสอบ end-to-end กับ OpenRouter key จริง (ต้องรอ PO ตั้ง secret + deploy Worker) — แนะนำให้ QA ตรวจ JSONL log ว่า `reasoning_effort` และ `max_tokens` ปรากฏใน meta ของ creative tier เมื่อ routing ไป OpenRouter
- `LLM_SOCIAL_REASONING_EFFORT` ยังไม่มีค่า default ใน `wrangler.toml` (ตาม spec — fallback ไป creative effort ที่ runtime)

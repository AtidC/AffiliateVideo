# 03 — System Architecture Specification (SA)

> **Owner:** SA (Antigravity)  
> **Version:** 2.0 (Target Architecture & Refactoring Blueprint)  
> **Last Updated:** 2026-12-25

---

## 1. High-Level System Architecture

```text
┌────────────────────────────────────────────────────────────────────────────┐
│                        Browser (Mobile & Desktop)                          │
│  ┌──────────────────────────────┐     ┌──────────────────────────────────┐ │
│  │ Web Client (web/)            │◄───►│ Chrome Extension (extension/)    │ │
│  │ React 19 + TypeScript + Vite │     │ Optional Shopee PDP Bridge       │ │
│  └──────────────┬───────────────┘     └──────────────────────────────────┘ │
└─────────────────┼──────────────────────────────────────────────────────────┘
                  │ HTTPS JSON (Bearer / X-User-ID during dev)
                  ▼
┌────────────────────────────────────────────────────────────────────────────┐
│                   Go API & Orchestrator (backend/)                         │
│  HTTP Server -> Auth/Owner Middleware -> Usecases -> Provider Adapters     │
│  ├── Creative Usecase  ──► OpenAI-Compat Adapter ──► Deploy.com (DeepSeek / GLM)
│  ├── Generation Usecase ─► Higgsfield Adapter    ──► Higgsfield R2V API    │
│  ├── Upload Usecase    ──► Higgsfield Uploader   ──► Presigned Upload URL  │
│  └── Wallet & Pricing  ──► Satang Ledger / Cost Engine                     │
└──────────────────┬─────────────────────────────────────────────────────────┘
                   │ HTTPS + X-State-Token
                   ▼
┌────────────────────────────────────────────────────────────────────────────┐
│                 Cloudflare Worker + D1 Data Layer (worker/)                │
│  ├── GET /provider-config   (Wrangler Secrets -> Go API startup)           │
│  └── /state/*               (D1 Persistence: wallets, transactions,        │
│                              projects, creative_plans, creative_components,│
│                              characters, generation_runs, generation_scenes│
└────────────────────────────────────────────────────────────────────────────┘
```

### Key Architectural Decisions (ADR Summary)
- **ADR-01 Single Data Layer for v1 (Cloudflare Workers + D1):** ยืนยันใช้ **Cloudflare Workers + D1** เป็น Data & Secrets layer หลักของ v1 (เลิกอ้างอิง Firestore ในโค้ด v1 เพื่อลดความสับสน; เก็บ interface repository ให้เปลี่ยน DB ในอนาคตได้โดยไม่แก้ usecase)
- **ADR-02 Web-First Monorepo:** `web/` คือ primary client ของ v1 ส่วน `app/` (Flutter) ถูก freeze ชั่วคราวจนกว่า Web v1 จะเสถียร
- **ADR-03 Direct-to-Provider Presigned Uploads:** ไฟล์รูปเพิ่มเติมและรูป Character อัปโหลดตรงจาก Browser ไปยัง Provider Storage ผ่าน `POST /v1/uploads/image` (Go API ไม่เก็บไฟล์ภาพลง disk)
- **ADR-04 Backend-Authoritative Single Confirmation:** `POST /v1/projects/{id}/confirm-and-generate` สามารถรับแผนที่ยังเป็น `draft` แล้วทำ **approve + estimate + atomic wallet reserve + submit R2V** ใน transaction/workflow เดียวได้ (และยังรองรับแผนที่ `approved` แล้ว) เพื่อให้ Frontend ใช้ปุ่มเดียว `"ยืนยันและเริ่ม Generate"` ได้จริงตาม Spec
- **ADR-05 Persistent State Across Restarts:** ย้าย `creative.Service`, `generation.Service`, `project.Service`, `character.Service` ให้มี `Store` interface (In-memory สำหรับ unit tests + D1 State Store สำหรับ runtime เมื่อมี `STATE_API_URL`/`STATE_TOKEN`)
- **ADR-06 Reference Image Quota Invariant (Web + Go Backend):** ทั้ง Frontend และ Backend บังคับเงื่อนไข `1 <= product_image <= 49`, `character_image <= 1` (กัน 1 ช่องไว้สำหรับ Character Sheet Reference Image), รวม `image_urls <= 50` ตามสเปก Happy Wan API — อ้างอิง `https://docs.higgsfield.ai/docs/models/happy-wan/reference-to-video` และ `https://www.alibabacloud.com/help/en/model-studio/happywan-video-generation-prompt-guide`
- **ADR-07 Transparent Long-Running LLM UX & Streaming-Ready Contract:** ใน Phase 2–3 ใช้ client-side `AbortController` + live elapsed timer + 4-stage guided thinking stepper (`preparing` → `planning` → `scripting` → `validating`) + 90s timeout/retry โดยไม่ต้องเปลี่ยน Backend API; ใน Phase 4+ สามารถอัปเกรดเป็น SSE (`text/event-stream`) เพื่อส่งสถานะจริงจาก Go API เข้า `AiThinkingView` เดิมได้โดยไม่ต้องรื้อ UI

---

## 2. Target Repository & Folder Structure

### 2.1 Root Layout
```text
AffiliateVideo/
├── AGENTS.md                        # Single Source of Truth governance rules
├── .github/
│   ├── copilot-instructions.md      # Copilot execution rules
│   └── workflows/                   # CI (web + backend + worker) [Phase 0/1]
├── docs/
│   ├── 00-project-brief.md          # PM (Canonical)
│   ├── 01-requirements.md           # BA (Canonical)
│   ├── 02-ux-ui-spec.md             # UX/UI (Canonical)
│   ├── 03-architecture.md           # SA (Canonical)
│   ├── 04-qa-test-plan.md           # QA (Canonical)
│   ├── handoffs/
│   │   └── TASK-001.md              # Scoped work orders for Copilot
│   └── archive/                     # Legacy docs (to move in cleanup phase)
├── contracts/
│   ├── creative-plan.schema.json    # Schema v1.4
│   └── provider/
│       ├── deploy.md
│       └── higgsfield.md
├── web/                             # Primary Web App (React + TS + Vite)
├── backend/                         # Go API & Orchestration
├── worker/                          # Cloudflare Worker + D1 App State & Config API
├── extension/                       # Chrome Extension (Shopee Extractor)
├── scripts/                         # D1 app state SQL schema
├── app/                             # [FROZEN for v1] Flutter Android port
└── prototype/                       # [ILLUSTRATIVE ONLY] Do not import
```

### 2.2 Target Web Frontend Structure (`web/src/`)
รื้อจาก flat files + CSS monolith (`styles.css` 1,010 บรรทัด) เป็น Feature-Sliced + Shared UI Kit:

```text
web/src/
├── main.tsx
├── App.tsx                          # BrowserRouter + Providers (NO global ExtensionGate)
├── styles/
│   ├── tokens.css                   # Colors, spacing, typography, radius, shadows
│   ├── base.css                     # Reset, typography, focus-visible, tabular-nums
│   └── layout.css                   # AppShell, Sidebar, BottomNav, Responsive grids
├── core/
│   ├── api/
│   │   ├── client.ts                # Typed fetch wrapper, AbortSignal, error normalization
│   │   └── errors.ts                # Friendly Thai error mapper (by error.code)
│   ├── config/
│   │   └── env.ts                   # VITE_API_BASE_URL, feature flags
│   └── utils/
│       ├── money.ts                 # Satang <-> THB formatting (display only)
│       └── validators.ts            # Shopee URL & form validators
├── shared/
│   ├── ui/                          # Reusable Design System primitives
│   │   ├── Button.tsx
│   │   ├── Card.tsx
│   │   ├── Badge.tsx
│   │   ├── Banner.tsx
│   │   ├── Icon.tsx                 # Crisp SVG icons
│   │   ├── ModalSheet.tsx
│   │   ├── Stepper.tsx              # 4-step Creation Stepper
│   │   ├── StateViews.tsx           # LoadingState, EmptyState, ErrorState
│   │   └── Toast.tsx
│   └── layout/
│       ├── AppShell.tsx             # Persistent Desktop Sidebar + Mobile BottomNav + Wallet Pill
│       └── StickyActionBar.tsx
└── features/
    ├── create_project/
    │   ├── api/                     # shopeeClientExtractor, extensionBridge, uploadApi
    │   ├── components/              # ShopeeSyncCard (Waiting/Synced, no URL box), ImagePickerGrid, ClientImageCropper (Canvas ฿0), ImageLightbox, CharacterPicker, ExtensionBanner
    │   ├── hooks/                   # useProductExtraction, useReferenceImages
    │   └── CreateProjectScreen.tsx
    ├── prompt_studio/
    │   ├── api/                     # promptRepository.ts
    │   ├── parser/                  # happyWanPromptParser.ts (bidirectional parse/serialize + tests + raw fallback)
    │   ├── lint/                    # promptLint.ts (Layer 1 instant deterministic checks)
    │   ├── components/              # AiThinkingView (4-stage stepper + timer + cancel), PromptModeToggle,
    │   │                            # PromptPreflightQaCard (shared in both modes), ReferenceMappingBar,
    │   │                            # ShotTimeline, ShotEditSheet, RawPromptEditor,
    │   │                            # AiRefineBar (shared in both modes), CostAndConfirmPanel
    │   ├── model/                   # videoPromptPlan.ts (typed v2.0 + v1.4 compat)
    │   ├── hooks/                   # usePromptStudio (URL-driven + Wallet sync)
    │   └── PromptStudioScreen.tsx
    ├── generation/
    │   ├── api/                     # generationRepository.ts
    │   ├── components/              # OverallProgressCard, SceneStatusCard, RetryConfirmModal
    │   ├── hooks/                   # useGenerationPolling
    │   └── GenerationProgressScreen.tsx
    ├── result/
    │   ├── components/              # VideoPlayerCard, UsageReceiptCard
    │   └── VideoResultScreen.tsx
    ├── wallet/
    │   ├── api/                     # walletRepository.ts
    │   ├── context/                 # WalletContext.tsx (shared real balance for Header + Preview + Wallet)
    │   ├── components/              # BalanceCard, TopUpForm, TransactionList
    │   └── WalletScreen.tsx
    ├── projects/
    │   ├── api/                     # projectsRepository.ts
    │   ├── components/              # ProjectCard, ProjectFilters
    │   └── ProjectsScreen.tsx
    └── characters/
        ├── api/                     # charactersRepository.ts
        ├── components/              # CharacterCard, CharacterUploadSheet, FaceConsentBlock
        └── CharacterLibraryScreen.tsx
```

### 2.3 Target Backend Structure (`backend/`)
คง Clean/Hexagonal Architecture ที่มีอยู่แล้ว และอุดช่องโหว่ Persistence + Auth + Missing Domains:

```text
backend/
├── cmd/api/main.go                  # Composition root: wire D1 stores when STATE_API_URL set
└── internal/
    ├── domain/                      # Pure entities & validation (no HTTP/DB deps)
    │   ├── project.go               # Project summary + latest plan/run pointers
    │   ├── prompt.go                # VideoPromptPlan v2.0 (v1.4 compat) + PromptComponent
    │   ├── character.go             # CharacterAsset + FaceConsent
    │   ├── generation.go            # GenerationRun + GenerationScene
    │   ├── wallet.go                # WalletBalance + LedgerEntry (Satang)
    │   └── money.go                 # Integer Satang type & invariants
    ├── usecase/
    │   ├── project/                 # CRUD & ownership checks [Phase 4]
    │   ├── prompt/                  # Store interface (InMemory + D1) [Phase 4]
    │   ├── character/               # Upload/List/Rename/Delete + Consent check [Phase 4]
    │   ├── generation/              # Store interface + Atomic Confirm + Poll + Retry [Phase 0 & 4]
    │   └── wallet/                  # Store interface (InMemory + D1)
    ├── adapter/
    │   ├── llm/                     # OpenAICompatClient (Deploy.com DeepSeek / GLM)
    │   ├── video/                   # HiggsfieldGenerator + Presigned Uploader + Stub
    │   ├── product/                 # Shopee D1 Lookup Extractor (with SSRF guards)
    │   └── statestore/              # D1 HTTP clients: wallet, projects, plans, runs, characters, provider_config
    ├── pricing/                     # Versioned THB satang per-second calculator (480p / 720p)
    └── server/
        ├── middleware/              # Auth (X-User-ID dev / Firebase JWT prod), CORS, Request Logging
        ├── server.go                # Route registration + error mapping
        ├── project_handlers.go      # [Phase 4]
        ├── character_handlers.go    # [Phase 4]
        ├── creative_handlers.go
        └── wallet_generation.go
```

---

## 3. Canonical API Surface (`backend/internal/server`)

ทุก `/v1/*` endpoint ต้องผ่าน Auth Middleware (ส่ง `userID` เข้า `r.Context()`) และตรวจ Ownership (`resource.OwnerID == userID`) เสมอ

| Method | Path | Purpose | Status |
|---|---|---|---|
| `GET` | `/healthz` | Health check | Implemented |
| `POST` | `/v1/projects` | Create project (product URL, title, images, brief, character ref) | **To Build (Phase 4)** |
| `GET` | `/v1/projects` | List owner's projects (search/status filter) | **To Build (Phase 4)** |
| `GET` | `/v1/projects/{id}` | Get project detail + latest plan revision + latest run ID | **To Build (Phase 4)** |
| `POST` | `/v1/projects/{id}/prompt` | Generate Video Prompt Plan v2.0 via LLM | Implemented |
| `POST` | `/v1/projects/{id}/prompt/refine` | Refine draft prompt with natural-language feedback | Implemented |
| `POST` | `/v1/projects/{id}/prompt/qa-check` | Layer 2 Critic LLM Physics & Continuity QA (cached per `(projectId, revision)`) | Implemented |
| `GET` | `/v1/projects/{id}/prompts/{revision}` | Fetch prompt plan revision (`0` or `latest` for latest) | Implemented |
| `PATCH` | `/v1/projects/{id}/prompt/components/{componentId}` | Edit single component (`expectedVersion` optimistic lock) | Implemented |
| `GET` | `/v1/projects/{id}/prompt/components` | List latest component versions | Implemented |
| `GET` | `/v1/projects/{id}/estimate` | Authoritative THB satang estimate (`durationSeconds`, `resolution`) | Implemented |
| `POST` | `/v1/projects/{id}/generation-runs` | Single CTA: Approve draft (if needed) + Atomic Reserve + Submit R2V | Implemented |
| `GET` | `/v1/generation-runs/{id}` | Get run + per-scene statuses + receipt fields | Implemented |
| `POST` | `/v1/generation-runs/{id}/sync` | Sync Higgsfield provider status & reconcile wallet on terminal state | Implemented |
| `POST` | `/v1/generation-runs/{id}/scenes/{sceneId}/retry` | Reserve extra cost & retry single failed scene | Implemented (add owner check + D1 persistence) |
| `POST` | `/v1/uploads/image` | Get Higgsfield presigned upload URL (`contentType`) | Implemented (add auth check) |
| `GET` | `/v1/characters` | List owner's saved Character assets | **To Build (Phase 4)** |
| `POST` | `/v1/characters` | Save Character asset + explicit FaceConsent record | **To Build (Phase 4)** |
| `PATCH` | `/v1/characters/{id}` | Rename Character asset | **To Build (Phase 4)** |
| `DELETE` | `/v1/characters/{id}` | Delete Character asset & consent link | **To Build (Phase 4)** |
| `GET` | `/v1/wallet` | Get available & reserved satang balance | Implemented |
| `GET` | `/v1/wallet/transactions` | Get append-only ledger history | Implemented |
| `POST` | `/v1/wallet/topups` | Top-up wallet (min 10,000 satang, idempotent) | Implemented |

---

## 4. Data Persistence & D1 Schema Evolution

ตารางที่มีอยู่แล้วใน `scripts/d1/app_schema.sql`:
- `wallets`
- `wallet_transactions`
- `creative_plans`
- `creative_components`
- `generation_runs`
- `generation_scenes`

ตารางที่ต้องเพิ่มใน Phase 4:
- `projects` (`id`, `owner_id`, `product_url`, `product_title`, `thumbnail_url`, `reference_images_json`, `character_id`, `status`, `latest_plan_revision`, `latest_run_id`, `created_at`, `updated_at`)
- `character_assets` (`id`, `owner_id`, `name`, `image_url`, `consent_version`, `consent_accepted_at`, `created_at`, `deleted_at`)

### Bug ใน `worker/src/state.js` ที่ต้องแก้ทันทีใน Phase 0
- `mutateWallet`, `putPlan`, `putRun` เรียก `await env.DB.batch(stmts)` แทน `await stateDB(env).batch(stmts)` — ต้องแก้ให้ใช้ `stateDB(env).batch(stmts)` ทั้งหมดเพื่อความสอดคล้องเมื่อแยก `STATE_DB`

---

## 5. Known Technical Debt & Bugs Found in Audit (2026-12-25)

1. **[P0 Bug]** `backend/internal/usecase/generation/service_test.go` พัง 5 เทสต์ (`resolution  is not supported`) เพราะ `ConfirmAndGenerate` บังคับ resolution โดยไม่ใส่ค่า default หรืออัปเดต test fixtures
2. **[P0 Bug]** `Makefile` ประกาศ target `test:` ซ้ำ 2 ครั้ง (บรรทัด 30 vs บรรทัด 39) ทำให้ `make test` ไม่รัน `test-web`
3. **[P1 Bug]** `worker/src/state.js` ใช้ `env.DB.batch` แทน `stateDB(env).batch`
4. **[P1 UX/Financial Bug]** `CreativePreviewContext.tsx` hardcode `walletSatang: 25000` แทนการดึงจาก `/v1/wallet`
5. **[P1 State Bug]** `CreativePreviewScreen`, `GenerationProgressScreen`, `VideoResultScreen` ผูกกับ in-memory React context และไม่มี `:projectId` / `:runId` ใน URL → รีเฟรชหน้าเว็บแล้ว state หาย
6. **[P1 UX Bug]** `GenerationProgressScreen` poll แค่ครั้งเดียวตอน mount ไม่มี polling interval
7. **[P1 Mock Leak]** `VideoResultScreen` ฮาร์ดโค้ดใบเสร็จ (`฿110.00 / ฿104.00 / ฿6.00`) และไม่มี `<video>` player
8. **[P2 Bug]** `ProductInputScreen` แสดงข้อความ error เก่า `DEEPSEEK_API_KEY` แทน `LLM_API_KEY`
9. **[P2 Persistence Gap]** Go Backend เก็บ Creative Plans และ Generation Runs ใน RAM เท่านั้น (ยังไม่ต่อ D1 endpoints ที่มีอยู่แล้วใน `worker/src/state.js`)
10. **[P2 Root Clutter]** ไฟล์ `.env.tmp`, `input.json`, และ `SYSTEM PROMPT v2 — ...txt` วางค้างอยู่ root directory

---

## 6. Modular HappyWan Prompt Pipeline & 3-Tier Model Routing (2026-12-30 — v2.2)

### 6.1 Modular System Prompt Composition
แทนการใช้ monolithic system prompt ชุดเดียว ระบบประกอบ System Prompt ตามโครงสร้างคลิปและโหมดเสียง (จบในคลิปเดียว ไม่มี `seriesContext` / Story Bible):

```text
Final System Prompt = Core Rules (v2.0 schema, @ImageN/@VideoN/@AudioN, factuality, Thai pacing 7–10 chars/s)
                    + Archetype Playbook (presenter | visual_proof | visual_asmr | visual_rhythm | dialogue_skit | narrated_story)
                    + Voice Mode Module (character | narrator | offscreen_person | none)
                    + Non-Product Format Exemplar (structure only — never story content)
```

### 6.2 Independent Voice Modes & 7 Flat Affiliate Presets (Directing DNA)
- `voiceMode` แยกอิสระจาก `characterMode`: `character`, `narrator` (alias เดิม `offscreen`), `offscreen_person`, `none`
- **Preset = Directing DNA เท่านั้น:** เมื่อ user เลือก preset จะส่ง `presetId` + `archetype` และปรับค่าเริ่มต้น `voiceMode` / `recommendedSeconds` (`15s` ทุกตัว) โดย **ไม่ยัด template `briefText` ตายตัวลงช่อง `brief`** เพื่อให้ `LLM_CREATIVE` คิดสดตามสินค้าและรูปจริง
- **7 Flat Presets (ยกเลิกการแบ่ง tab `convert` / `follow` — คง Raw Smartphone color profile + อัปเกรด Kinetic Camera & Editing Energy):**
  - `product-demo` (`visual_proof`, Tier 1 — โชว์ใช้งานจริง / Demo & Swatch ทุกหมวดสินค้า)
  - `before-after` (`visual_proof`, Tier 1 — Before–After พร้อม whip-pan / foreground wipe)
  - `pov-review` (`presenter`/`offscreen_person`, Tier 2 — POV เพื่อนป้ายยา เสียงหลังกล้อง)
  - `tryon-fit` (`visual_proof`, Tier 1 — ลองใส่ / โชว์ทรงแบบ kinetic)
  - `problem-compare` (`presenter`, Tier 2 — เทียบเก่า–ใหม่ rapid cut-on-action)
  - `unboxing-asmr` (`visual_asmr`/`none`, Tier 1 — แกะกล่อง / Macro Texture snappy + close-mic `{SFX}`)
  - `allure-dance` (`visual_rhythm`/`none`, Tier 1 — โชว์ลุค / ตามบีต, NSFW-safe)
  - *(Legacy presets ที่ถอดออกจาก UI แต่ยังเก็บ mapping ใน Backend สำหรับ D1 plan เก่า: `emotional-drama`, `relatable-comedy`, `lifestyle-grwm`, `edutainment-tips`)*
- รายละเอียด schema (`characters[]`, `performanceDirection`, `soundPolicy`, `cameraGrammar`, `ending`, `shots[].beats[]`), legacy mappings และ implementation scope ยึดตาม [happywan-prompt-guide.md](file:///Users/atidc/Works/App/AffiliateVideo/contracts/provider/happywan-prompt-guide.md)

### 6.3 3-Tier Single-Hop Multi-Model Role × Preset Routing (Env-Driven, No Polisher)
ตัดขั้น `Thai Dialogue Polisher` / Typhoon ออกเพื่อลด latency ลง 1 hop และใช้การ routing ตรงตาม tier ตั้งแต่ Stage 1 (ทุก tier ใช้ `OpenAICompatClient` และ fallback กลับไปที่ `LLM_CREATIVE_MODEL` / `LLM_API_KEY` / `LLM_BASE_URL` เมื่อไม่ได้ตั้งค่าแยก; สามารถใช้ OpenRouter เป็น gateway เดียวได้):

- **Tier 1 (`LLM_CREATIVE_MODEL`):** DeepSeek V4.1 Flash — Visual / Demo / Motion / Proof (`product-demo`, `before-after`, `tryon-fit`, `unboxing-asmr`, `allure-dance`) และเป็น fallback กลาง
- **Tier 2 (`LLM_SOCIAL_MODEL` + `API_KEY`/`BASE_URL`/`TEMPERATURE`):** Gemini Flash — Thai Social / POV (`pov-review`, `problem-compare`, และ legacy `lifestyle-grwm`, `edutainment-tips`)
- **Tier 3 (`LLM_STORY_MODEL` + `API_KEY`/`BASE_URL`/`TEMPERATURE`):** Claude Sonnet — Legacy Emotion & Humor (`emotional-drama`, `relatable-comedy`)
- **Stage 2 (`LLM_COMPILER_MODEL` + `API_KEY`/`BASE_URL`/`TEMPERATURE`):** DeepSeek V4.1 Flash (หรือ A/B test กับ Qwen) — English HappyWan Cinematographer & Physics Compiler
- **Layer 2 Visual QA (`LLM_QA_MODEL` + `API_KEY`/`BASE_URL`):** GLM 5.3 Flash (รองรับ vision/video input)

### 6.4 Chronological 2-Type Screenplay Shot Model (v2.5)
- เปลี่ยน canonical shot model จาก 4 `field` คู่ขนาน (`action` / `camera` / `dialogue` / `audio`) มาเป็น **`shots[].beats[]` แบบ 2 ประเภท (`direction` + `line`)** เป็น single source of truth ภายในแต่ละ `shot`:
  - **`direction`:** รวมภาพ/ท่าทาง, มุมกล้อง/การเคลื่อนกล้อง, `{SFX}` และจังหวะเพลง/ความเงียบไว้ในเนื้อเรื่องเดียว → รองรับทั้งลำดับก่อน-หลัง (เช่น เพลงหยุดกะทันหัน → ยิ้ม → `{SFX}` → พูด) และเหตุการณ์ที่เกิดพร้อมกัน (เช่น ยิ้มกว้างพร้อมกล้อง `zoom in` และ `{SFX}`)
  - **`line`:** เก็บบทพูดแบบมีโครงสร้าง (`speaker`, `mode`: `synced` | `offscreen` | `vo` | `inner_monologue`, `delivery`, `text`) → รองรับวิดีโอตอบโต้หลายตัวละคร, วิดีโอ `VO` แบบสลับท่อนคลอภาพ, เสียงในใจ, และป้องกัน user แก้ `syntax` พังพร้อมให้ `lint`/QA นับความเร็วพูดภาษาไทยได้แม่น
- `AssembleHappyWanPrompt` (`backend/internal/usecase/prompt/assembler.go`) ปล่อย `beats[]` ตามลำดับเวลาตรง ๆ โดยไม่ปล่อย `- Action / - Camera / - Dialogue / - Audio` ซ้ำซ้อน (คง fallback สำหรับ plan เก่าใน D1 ที่ยังไม่มี `beats[]`)
- รายละเอียด contract และ implementation scope ยึดตาม [happywan-prompt-guide.md](file:///Users/atidc/Works/App/AffiliateVideo/contracts/provider/happywan-prompt-guide.md) และใบสั่งงาน [TASK-SCREENPLAY-BEATS.md](file:///Users/atidc/Works/App/AffiliateVideo/docs/handoffs/TASK-SCREENPLAY-BEATS.md)

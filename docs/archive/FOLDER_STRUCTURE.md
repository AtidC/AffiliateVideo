# AffiliateVideo — Folder Structure

Version 1.0 · Monorepo · React/TypeScript Web + Go + Firebase

## 1. ภาพรวม

```text
AffiliateVideo/
├── README.md
├── docs/
├── prototype/
├── web/                    # primary React/TypeScript client
├── app/                    # Flutter Android port (later)
├── backend/                # Go API + orchestration
├── contracts/              # JSON schemas + API contracts
├── infra/                  # Firebase / GCP config
├── scripts/                # dev / deploy / seed scripts
└── .github/workflows/      # CI
```

หลักการ:
- **แยก client / backend / contracts / infra** ชัดเจน
- **contracts เป็น single source of truth** สำหรับ schema ที่ใช้ร่วมกัน
- **provider adapter อยู่หลัง interface** เปลี่ยน provider ได้โดยไม่แตะ business logic
- **financial logic อยู่ backend เท่านั้น** ไม่มีใน Web/Flutter
- **prototype ไม่ใช่ production code** แยกออกจาก `web/`

## 2. Root

```text
AffiliateVideo/
├── README.md
├── .gitignore
├── .editorconfig
├── Makefile                    # คำสั่งรวม: make test, make lint, make dev
├── docs/
│   ├── SPECIFICATION.md
│   ├── UI_DESIGN.md
│   ├── DEVELOPMENT_GUIDE.md
│   ├── DEVELOPMENT_PLAN.md
│   └── FOLDER_STRUCTURE.md
├── prototype/
│   └── index.html              # illustrative UX/UI only
├── web/
├── app/
├── backend/
├── contracts/
├── infra/
├── scripts/
└── .github/
    └── workflows/
        ├── web-ci.yml
        ├── app-ci.yml
        ├── backend-ci.yml
        └── deploy.yml
```

## 3. Web app (`web/`)

```text
web/
├── package.json
├── tsconfig.json
├── vite.config.ts
├── public/
│   └── shopee_extension_bridge.js
├── src/
│   ├── main.tsx
│   ├── App.tsx
│   ├── core/
│   │   ├── api/
│   │   └── utils/
│   ├── features/
│   │   ├── product_input/
│   │   ├── creative_preview/
│   │   ├── generation/
│   │   ├── result/
│   │   ├── wallet/
│   │   ├── projects/
│   │   └── characters/
│   └── shared/
└── test/
```

Web เป็น primary target ของ v1. `product_input` ใช้ Chrome Extension bridge
สำหรับ Shopee extraction; `creative_preview` เก็บ component state/edit flow;
`generation` เรียก backend confirm-and-generate; repository modules เป็น
ขอบเขต API ที่ UI ไม่ควรเรียก provider โดยตรง.

## 4. Flutter Android port (`app/`) — later

```text
app/
├── pubspec.yaml
├── analysis_options.yaml
├── lib/
│   ├── main.dart
│   ├── app.dart                # MaterialApp, theme, router
│   ├── bootstrap.dart          # Firebase init, env, DI
│   │
│   ├── core/
│   │   ├── config/
│   │   │   ├── app_config.dart
│   │   │   └── env.dart
│   │   ├── network/
│   │   │   ├── api_client.dart
│   │   │   ├── auth_interceptor.dart
│   │   │   └── error_mapper.dart
│   │   ├── error/
│   │   │   ├── failure.dart
│   │   │   └── error_handler.dart
│   │   ├── storage/
│   │   │   └── secure_storage.dart
│   │   ├── theme/
│   │   │   ├── app_theme.dart
│   │   │   ├── colors.dart
│   │   │   ├── typography.dart
│   │   │   └── spacing.dart
│   │   ├── router/
│   │   │   └── app_router.dart
│   │   └── utils/
│   │       ├── money_formatter.dart
│   │       ├── date_formatter.dart
│   │       └── validators.dart
│   │
│   ├── features/
│   │   ├── auth/
│   │   │   ├── data/
│   │   │   │   └── auth_repository.dart
│   │   │   ├── domain/
│   │   │   │   └── user.dart
│   │   │   └── presentation/
│   │   │       ├── auth_controller.dart
│   │   │       └── login_screen.dart
│   │   │
│   │   ├── product_input/
│   │   │   ├── data/
│   │   │   │   ├── project_repository.dart
│   │   │   │   └── shopee_client_extractor.dart
│   │   │   ├── domain/
│   │   │   │   ├── product_input_state.dart
│   │   │   │   ├── product_url.dart
│   │   │   │   └── video_format.dart
│   │   │   └── presentation/
│   │   │       ├── product_input_screen.dart
│   │   │       ├── product_input_controller.dart
│   │   │       └── widgets/
│   │   │           ├── product_url_field.dart
│   │   │           ├── brief_field.dart
│   │   │           ├── format_selector.dart
│   │   │           └── character_selector.dart
│   │   │
│   │   ├── creative_preview/
│   │   │   ├── data/
│   │   │   │   └── creative_repository.dart
│   │   │   ├── domain/
│   │   │   │   ├── creative_plan.dart
│   │   │   │   ├── creative_component.dart
│   │   │   │   ├── storyboard_scene.dart
│   │   │   │   └── cost_estimate.dart
│   │   │   └── presentation/
│   │   │       ├── creative_preview_screen.dart
│   │   │       ├── creative_preview_controller.dart
│   │   │       └── widgets/
│   │   │           ├── concept_card.dart
│   │   │           ├── audience_card.dart
│   │   │           ├── character_card.dart
│   │   │           ├── visual_direction_card.dart
│   │   │           ├── hook_script_card.dart
│   │   │           ├── storyboard_scene_card.dart
│   │   │           ├── audio_card.dart
│   │   │           ├── rationale_card.dart
│   │   │           ├── planned_reference_inputs.dart
│   │   │           ├── cost_estimate_card.dart
│   │   │           └── component_edit_sheet.dart
│   │   │
│   │   ├── generation/
│   │   │   ├── data/
│   │   │   │   └── generation_repository.dart
│   │   │   ├── domain/
│   │   │   │   ├── generation_run.dart
│   │   │   │   └── generation_scene.dart
│   │   │   └── presentation/
│   │   │       ├── generation_progress_screen.dart
│   │   │       ├── generation_controller.dart
│   │   │       └── widgets/
│   │   │           ├── overall_progress.dart
│   │   │           └── scene_status_card.dart
│   │   │
│   │   ├── result/
│   │   │   ├── data/
│   │   │   │   └── result_repository.dart
│   │   │   ├── domain/
│   │   │   │   └── video_result.dart
│   │   │   └── presentation/
│   │   │       ├── video_result_screen.dart
│   │   │       └── widgets/
│   │   │           ├── video_player_card.dart
│   │   │           ├── scene_outputs.dart
│   │   │           └── receipt_card.dart
│   │   │
│   │   ├── wallet/
│   │   │   ├── data/
│   │   │   │   └── wallet_repository.dart
│   │   │   ├── domain/
│   │   │   │   ├── wallet.dart
│   │   │   │   ├── wallet_transaction.dart
│   │   │   │   └── topup_intent.dart
│   │   │   └── presentation/
│   │   │       ├── wallet_screen.dart
│   │   │       ├── topup_screen.dart
│   │   │       ├── wallet_controller.dart
│   │   │       └── widgets/
│   │   │           ├── wallet_balance_card.dart
│   │   │           ├── topup_amount_selector.dart
│   │   │           ├── payment_method_selector.dart
│   │   │           └── transaction_list_tile.dart
│   │   │
│   │   ├── projects/
│   │   │   ├── data/
│   │   │   │   └── projects_repository.dart
│   │   │   ├── domain/
│   │   │   │   └── project_summary.dart
│   │   │   └── presentation/
│   │   │       ├── projects_screen.dart
│   │   │       └── widgets/
│   │   │           └── project_card.dart
│   │   │
│   │   └── characters/
│   │       ├── data/
│   │       │   └── character_repository.dart
│   │       ├── domain/
│   │       │   └── character_asset.dart
│   │       └── presentation/
│   │           ├── character_library_screen.dart
│   │           ├── character_upload_screen.dart
│   │           └── widgets/
│   │               ├── character_card.dart
│   │               └── face_consent_sheet.dart
│   │
│   └── shared/
│       ├── widgets/
│       │   ├── app_scaffold.dart
│       │   ├── primary_action_bar.dart
│       │   ├── loading_state.dart
│       │   ├── empty_state.dart
│       │   ├── error_state.dart
│       │   └── status_badge.dart
│       └── extensions/
│           └── context_extensions.dart
│
├── test/
│   ├── unit/
│   │   ├── validators_test.dart
│   │   ├── creative_plan_test.dart
│   │   └── shopee_client_extractor_test.dart
│   ├── widget/
│   │   └── widget_test.dart
│   └── integration/
└── assets/
    ├── fonts/
    ├── images/
    └── icons/
```

## 5. Go backend (`backend/`)

```text
backend/
├── go.mod
├── go.sum
├── cmd/
│   ├── api/
│   │   └── main.go             # HTTP server entrypoint
│   └── worker/
│       └── main.go             # scheduled reconciliation / jobs
│
├── internal/
│   ├── config/
│   │   └── config.go
│   ├── server/
│   │   ├── server.go
│   │   ├── router.go
│   │   └── middleware/
│   │       ├── auth.go
│   │       ├── request_id.go
│   │       ├── logging.go
│   │       └── recovery.go
│   │
│   ├── domain/
│   │   ├── project.go
│   │   ├── creative_plan.go
│   │   ├── creative_component.go
│   │   ├── character_asset.go
│   │   ├── face_consent.go
│   │   ├── generation_run.go
│   │   ├── generation_scene.go
│   │   ├── wallet.go
│   │   ├── wallet_transaction.go
│   │   ├── payment_intent.go
│   │   ├── cost_estimate.go
│   │   └── usage_receipt.go
│   │
│   ├── usecase/
│   │   ├── project/
│   │   │   ├── create_project.go
│   │   │   └── get_project.go
│   │   ├── creative/
│   │   │   ├── create_preview.go
│   │   │   ├── edit_component.go
│   │   │   └── get_plan.go
│   │   ├── character/
│   │   │   ├── upload_character.go
│   │   │   ├── list_characters.go
│   │   │   └── delete_character.go
│   │   ├── generation/
│   │   │   ├── confirm_and_generate.go
│   │   │   ├── submit_scene.go
│   │   │   ├── poll_scene.go
│   │   │   ├── retry_scene.go
│   │   │   └── assemble_result.go
│   │   ├── wallet/
│   │   │   ├── get_wallet.go
│   │   │   ├── create_topup.go
│   │   │   ├── reserve.go
│   │   │   ├── capture.go
│   │   │   └── release.go
│   │   └── cost/
│   │       ├── estimate.go
│   │       └── reconcile.go
│   │
│   ├── adapter/
│   │   ├── http/
│   │   │   ├── project_handler.go
│   │   │   ├── creative_handler.go
│   │   │   ├── character_handler.go
│   │   │   ├── generation_handler.go
│   │   │   ├── wallet_handler.go
│   │   │   └── payment_webhook_handler.go
│   │   ├── firestore/
│   │   │   ├── project_repo.go
│   │   │   ├── creative_repo.go
│   │   │   ├── character_repo.go
│   │   │   ├── generation_repo.go
│   │   │   ├── wallet_repo.go
│   │   │   └── transaction.go
│   │   ├── storage/
│   │   │   └── cloud_storage.go
│   │   ├── product/
│   │   │   ├── extractor.go
│   │   │   └── shopee.go
│   │   ├── llm/
│   │   │   ├── client.go           # CreativeLLM interface
│   │   │   ├── openai_compat.go    # v1: OpenAI-compatible (Deploy.com)
│   │   │   └── prompt_templates.go
│   │   ├── video/
│   │   │   ├── generator.go        # interface
│   │   │   └── higgsfield.go       # v1: Higgsfield only
│   │   ├── payment/
│   │   │   ├── gateway.go          # interface
│   │   │   └── omise.go
│   │   └── (no fx/ in v1 — no FX conversion)
│   │
│   ├── pricing/
│   │   ├── config.go
│   │   └── calculator.go
│   │
│   └── platform/
│       ├── logger/
│       ├── idgen/
│       └── clock/
│
├── migrations/
│   └── firestore.indexes.json
├── test/
│   ├── unit/
│   ├── integration/
│   └── contract/
└── Dockerfile
```

## 5. Contracts (`contracts/`)

```text
contracts/
├── creative-plan.schema.json       # versioned JSON Schema (schemaVersion 1.3)
├── api/
│   ├── projects.yaml
│   ├── creative.yaml
│   ├── characters.yaml
│   ├── generation.yaml
│   └── wallet.yaml
└── provider/
    ├── higgsfield.md               # verified request/response notes (v1)
    ├── deploy.md                   # CreativeLLM (v1)
    └── deepseek.md                 # legacy direct-DeepSeek notes (superseded by deploy.md)
```

## 6. Infra (`infra/`)

```text
infra/
├── firebase/
│   ├── firebase.json
│   ├── firestore.rules
│   ├── firestore.indexes.json
│   └── storage.rules
├── cloudrun/
│   ├── api.yaml
│   └── worker.yaml
├── secrets/
│   └── README.md                   # secret names only, no values
└── monitoring/
    ├── alerts.yaml
    └── dashboards.json
```

## 7. Scripts (`scripts/`)

```text
scripts/
├── dev.sh                          # start backend + app
├── seed_emulator.sh                # seed Firestore emulator
├── test_all.sh                     # flutter test + go test
├── lint_all.sh                     # flutter analyze + golangci-lint
└── deploy.sh
```

## 8. CI (`.github/workflows/`)

```text
.github/workflows/
├── app-ci.yml                      # flutter analyze, test, build
├── backend-ci.yml                  # go test, vet, lint, build
└── deploy.yml                      # deploy backend + rules on main
```

## 9. กฎการวางไฟล์

- **Flutter:** แยกตาม feature (`data/`, `domain/`, `presentation/`) ไม่มี business logic ใน widget
- **Go:** แยก `domain` / `usecase` / `adapter` / `platform`; handler บาง ไม่มี logic
- **Provider adapter:** ทุกตัว implement interface ใน `adapter/video/generator.go`; ห้าม import provider SDK ตรงใน usecase
- **Financial logic:** อยู่ใน `usecase/wallet` และ `pricing` เท่านั้น; ใช้ integer satang
- **Contracts:** schema เปลี่ยน → bump version → อัปเดตทั้ง backend และ app
- **Prototype:** อยู่ใน `prototype/` เท่านั้น ห้าม import เข้า `app/`
- **Secrets:** อยู่ใน managed secret storage; repo เก็บแค่ชื่อ secret
- **Tests:** วางข้าง feature หรือใน `test/` ตามระดับ; integration test ใช้ emulator

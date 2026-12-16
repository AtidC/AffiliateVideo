# AffiliateVideo — Master Product & Technical Specification

Version 1.0 · Initial baseline · Working project name: AffiliateVideo

## 1. Product vision

Build a mobile-first AI Affiliate Creative Studio for ordinary users working from a phone or tablet. A user pastes a product URL and optionally adds a brief or product images. AI acts as a Creative Director: it analyzes available product facts, proposes a creative direction, creates a script and storyboard, prepares reference assets, and presents a complete preview. The user reviews and edits individual parts. Only after explicit approval does the system generate video scenes using Reference-to-Video.

The product's value is the Creative Intelligence, review/editing workflow, continuity, cost transparency and project management—not merely access to a video API.

## 2. Non-negotiable rules

1. **Creative Preview before video generation.** Product analysis must never trigger video generation automatically.
2. **R2V, not T2V.** Prepare/reuse approved reference images and use a verified Reference-to-Video endpoint. Never silently fall back to Text-to-Video.
3. **Component-level editing.** Editing one component must not rewrite other approved components. Store component versions and show dependency changes separately for user approval.
4. **Explicit approval.** User approves the creative revision and separately confirms paid generation.
5. **Cash Wallet.** Wallet balance is real THB stored as integer satang. No credit/token packages, subscriptions or per-generation card charges.
6. **Minimum top-up ฿100.** Custom amount is allowed. Suggested quick amounts ฿100/฿200/฿500/฿1,000 are convenience amounts, not packages.
7. **Actual-cost accounting.** Estimate before generation; reserve atomically; capture verified actual usage; release unused reservation.
8. **Retry only failed scenes.** Successful scene outputs must be reused.
9. **No fabricated product facts.** If extraction is blocked/incomplete, provide manual product entry and image upload.
10. **Backend authority.** Never trust client wallet balance, payment status, provider cost or generation state.

## 3. Main user journey (simplified MVP flow)

The primary creation flow has only two user-facing creation screens:

1. **Product Input** is the first screen after entering the creation workspace. User pastes a product URL and may add a brief or product images.
2. On Product Input, user optionally chooses the character face source:
   - AI-designed face/character (default; no user input required);
   - upload the user's own face or a person whose image they are authorized to use, with explicit consent;
   - reuse a saved Character asset.
3. Selecting an uploaded face requires image selection and consent before proceeding. The app must disclose processing/provider sharing and retention terms before upload/processing.
4. User taps **Create Creative Preview**. There is no separate Product Analysis screen. Product extraction and Creative Intelligence run as background workflow steps and their verified facts/unknowns appear within Creative Preview where relevant.
5. **Creative Preview** contains the complete creative plan, editable components, storyboard, and all reference-asset previews (Product, Character, Scene/Environment, Style and Props) on the same screen. There is no separate References screen.
6. User can edit individual components or scenes without silently changing other approved components.
7. Append the complete itemized **Cost Estimate card at the bottom of Creative Preview**, after storyboard and reference assets. Show wallet balance and estimated remaining balance.
8. The primary CTA on Creative Preview is exactly **“ยืนยันและเริ่ม Generate”**. There is no separate approve-creative, reference-review or cost-confirmation screen.
9. On explicit confirmation, backend validates and atomically reserves the approved estimate. Only then may billable reference image generation (when not reusable) and R2V video generation be submitted. This preserves the no-hidden-charges rule while keeping reference assets and their previews in Creative Preview.
10. Generate each scene independently via R2V; retry only failed scenes after fresh cost disclosure and confirmation.
11. Reconcile verified actual usage, capture actual charge and release unused reservation.
12. Show final result and receipt.

The **Home/Dashboard, Product Analysis, References and separate Generation Confirmation screens are removed from the MVP navigation and creation flow**. Wallet and Projects remain secondary destinations, not dashboards.

## 4. Creative Intelligence

### Responsibilities
Creative Intelligence is a separate LLM-powered application layer. Higgsfield is a media generation provider, not the Creative Director.

It must:
- understand available product facts and uncertainty;
- identify a plausible audience and customer problem;
- select an appropriate creative angle;
- create original hook/script and coherent storyboard;
- define character, setting, style, lighting, composition and camera language;
- specify per-scene action, duration, continuity and reference assets;
- plan voice, sound, captions and CTA;
- explain creative rationale without guaranteeing views, sales or conversion.

### Evidence and claims
Keep extracted facts separate from AI-generated suggestions. Store source, extraction time and confidence where available. Do not invent specifications, discounts, certifications, ingredients, health benefits or performance claims. Mark uncertain details and request confirmation.

### Structured plan
LLM output must validate against a versioned JSON Schema. Treat the following as an illustrative domain shape, not an external provider payload:

```json
{
  "schemaVersion": "1.0",
  "projectId": "project-id",
  "product": { "facts": [], "unknowns": [] },
  "audience": {},
  "concept": {},
  "character": {},
  "visualDirection": {},
  "script": {},
  "storyboard": {
    "scenes": [{
      "sceneId": "scene-01",
      "durationSeconds": 5,
      "purpose": "hook",
      "visualAction": "...",
      "camera": "...",
      "voiceover": "...",
      "onScreenText": "...",
      "referenceAssetIds": [],
      "r2vPrompt": "..."
    }]
  },
  "audio": {},
  "cta": {},
  "approval": { "status": "draft" }
}
```

### Component editing/versioning
Use independently versioned components such as product_summary, audience, concept, character, visual_direction, hook, script, storyboard.scene-01, audio and cta.

An edit command includes target component ID, current version, user instruction and read-only context. The model returns the targeted component only. If another component needs to change, present a proposed dependency diff and ask the user. Never silently apply it. Keep approved revisions immutable; reopening creates a new draft revision. Support diff, undo and restore.

## 5. Reference asset pipeline

R2V reference assets can include:
- product image(s);
- character reference image(s);
- location/environment;
- visual-style/composition reference.

Each asset stores ID, type, storage URI, prompt, provider/model, dimensions, status, source and version. Maintain character identity and visual continuity across scenes.

Initial candidate: **Higgsfield Happy Wan R2V**, image references, 1080p, 10-second output. This is a target for investigation, not a confirmed API contract. Before implementation, verify official endpoint, accepted reference types/count/size, durations, authentication, async lifecycle, errors and pricing. Never invent request fields or endpoint paths.

## 6. Video orchestration

- Each storyboard scene is an independent job with provider request ID, status, output, duration and actual cost.
- A generation run groups scene jobs and final assembly.
- Persist provider job IDs and verified callback/polling state.
- Use idempotency keys for run creation, provider submission and callbacks.
- States may include queued, reserved, submitted, processing, succeeded, failed, cancelled and reconciliation_required.
- Retry only failed scenes. Reuse successful outputs.
- Disclose possible retry cost and require confirmation where it creates new billable usage.
- For ambiguous timeout, reconcile provider job status before resubmission to avoid duplicate charges.
- Store media in Cloud Storage; store metadata in Firestore.

## 7. Wallet and payments

### Wallet rules
- Currency THB, integer satang only (฿100 = 10,000 satang).
- Minimum top-up ฿100; custom amounts subject to gateway limits.
- No expiry is the intended product rule, subject to legal review.
- No credit/token packs, subscriptions or per-generation card charge.
- Pending payments are not spendable.
- Show transaction ledger and generation receipts.
- Client cannot write wallet balance or ledger.

### Payment methods
Initial candidates: PromptPay QR and credit/debit card through a Thai-compatible gateway such as Opn/Omise. Verify merchant eligibility, supported methods, current fee/VAT, webhook signatures, refunds, disputes and terms. Do not hardcode previously researched fee percentages.

### Reserve / capture / release
1. User confirms estimate.
2. Backend validates wallet and atomically reserves funds in a Firestore transaction.
3. Create generation run with idempotency key.
4. On verified provider completion, calculate actual billable usage using configured pricing.
5. Capture actual amount from reservation and release unused remainder.
6. On failure, release reservation and refund only according to verified provider charges and disclosed policy.
7. Uncertain provider billing enters reconciliation_required; do not charge an unverified amount.

Ledger is append-only. Each top-up, reserve, capture, release, refund and adjustment has unique reference/idempotency key. Cached available/reserved balances must reconcile to ledger. No floating-point currency math.

### Legal/commercial gates
Obtain professional review of Thai consumer, stored-value/e-money, refund, expiry, tax/accounting and privacy obligations. Confirm gateway terms. Obtain written Higgsfield permission for a user-facing, usage-billed integration: API terms may restrict resale/redistribution of API access. A cash wallet does not remove this risk.

## 8. Cost Engine

Central server-side Cost Engine estimates and reconciles:
- provider/model, resolution and output seconds per scene;
- reference types and durations;
- image generation/regeneration;
- voice/audio generation;
- retries;
- assembly, storage and egress where billable;
- gateway fee allocation policy;
- FX rate, timestamp and any operating buffer/markup.

A previously observed candidate rate was USD 0.20 per output second for Happy Wan R2V 1080p; under that assumption, a 10-second image-reference-only output is USD 2.00 before other costs. **This is illustrative and must not be treated as current production pricing.** Reconfirm official pricing and billing rules. Sum all scenes. Show itemized estimate and estimate timestamp. Final charge uses verified actual usage.

## 9. Proposed architecture

### Client
Flutter, Material 3, Riverpod, Dio, secure token storage, responsive phone/tablet layouts.

### Backend
Go API on Cloud Run or Cloud Functions; Firebase Auth; Firestore; Cloud Storage; Cloud Tasks or scheduled serverless functions only when needed. Avoid an always-on VPS/worker for MVP.

### Provider interfaces
ProductExtractor, CreativeLLM, ImageGenerator, VideoGenerator (explicit R2V capability), VoiceGenerator, PaymentGateway, ExchangeRateSource.

Keep secrets server-side using managed secret storage. Never embed provider/payment secrets in Flutter. Keep business logic independent of provider adapters.

## 10. Core data model

Suggested collections/entities:
- users
- wallets (cached balance; server-write only)
- wallet_transactions (append-only ledger)
- payment_intents (gateway reference, amount, status, webhook verification)
- projects (owner, product URL, product facts, status)
- creative_plans (schema version, active revision, approval)
- creative_components (component ID, version, content, status)
- reference_assets (type, URI, prompt, provider/model, status, version)
- generation_runs (approved plan revision, estimate, reservation, status)
- generation_scenes (scene ID, provider job ID, status, output URI, duration, actual cost)
- provider_pricing (rules, currency, effective dates, version)
- usage_receipts (estimate, actual cost, ledger references, pricing version)

Include ownership, timestamps and schema versions as appropriate. Firestore rules must prevent clients from changing financial records or privileged workflow state.

## 11. Logical API surface

These are proposed application routes, not third-party provider endpoints:
- POST /v1/projects
- POST /v1/projects/{id}/product-analysis
- POST /v1/projects/{id}/creative-plans
- GET /v1/projects/{id}/creative-plans/{revision}
- PATCH /v1/projects/{id}/creative-components/{componentId}
- POST /v1/projects/{id}/creative-plans/{revision}/approve
- POST /v1/projects/{id}/reference-assets
- GET /v1/wallet
- GET /v1/wallet/transactions
- POST /v1/wallet/topups
- POST /v1/generation/estimates
- POST /v1/generation-runs
- GET /v1/generation-runs/{id}
- POST /v1/generation-runs/{id}/scenes/{sceneId}/retry
- POST /v1/payments/webhooks/{provider}

Define typed request/response schemas, auth, ownership and idempotency before implementation.

## 12. Screens

Primary creation flow:
- Product Input (default entry screen; includes optional character-face selection/upload/reuse)
- Creative Preview (includes creative plan, storyboard, reference asset previews, and the itemized cost estimate card at the bottom)
- Generation Progress
- Video Result

Secondary screens:
- Projects
- Wallet / Top-up / Transaction History

Do not add Home/Dashboard, Product Analysis, a separate References screen, or a separate Generation Confirmation screen to the MVP flow. See [UI_DESIGN.md](UI_DESIGN.md).

## 13. Security and reliability

- Verify Firebase ID tokens on protected API calls.
- Authorize every project/asset by owner.
- Verify webhook signatures and idempotency.
- Server-only wallet operations; append-only ledger.
- Integer satang; no floating point for money.
- Rate-limit expensive generation and prevent duplicate submissions.
- Validate upload size/type/ownership.
- Do not log secrets or payment data.
- Provide deletion/export flows consistent with applicable law and provider retention constraints.
- Monitor provider latency, errors, retries, cost variance and stuck reservations.
- Reconcile pending jobs/reservations with scheduled serverless tasks.

## 14. Acceptance criteria

- Product URL workflow plus manual fallback works.
- Product facts are distinguished from AI suggestions/unknowns.
- Complete Creative Preview is shown before any video API request.
- Editing one component preserves all other component versions.
- User explicitly approves a plan revision.
- R2V uses approved references; no silent T2V fallback.
- Scenes are independent; retrying one failed scene does not regenerate successful scenes.
- Cost estimate and breakdown appear before confirmation.
- Minimum top-up ฿100; wallet uses integer satang.
- Client cannot alter wallet balance.
- Duplicate webhooks/submissions cannot double-credit or double-charge.
- Reservations are captured/released and reconciled correctly.
- Tests cover concurrency, idempotency, component isolation, provider failure and pricing.

## 15. MVP exclusions

Do not build creator marketplace, complex timeline editor, guaranteed conversion prediction, auto-publishing, user-supplied provider keys, token packs or subscriptions in MVP. Keep architecture extensible without implementing these prematurely.


## 16. Asset Library and personal-character creation

### My Asset Library
Provide a persistent, user-owned asset library across projects. Asset categories:
- **Character:** reusable identity/persona references. A character may contain multiple reference views (face, front, side, outfit/full-body) and metadata; do not assume a single generated image is a complete character sheet.
- **Scene / Environment:** reusable locations, room layouts and background references.
- **Style:** visual treatment, lighting, palette, camera/composition references.
- **Props:** reusable non-product objects and set dressing.
- **Product references:** project-scoped by default; reuse only when the product identity is the same and the user confirms.

Each asset must support preview, rename, version history, duplicate, archive/delete, project reuse and ownership checks. Reusing an existing stored asset must not trigger a new image-generation charge unless the system must transform or regenerate it. Clearly disclose any such charge before execution.

### Create a character from the user's own face
Offer an optional flow to upload one or more face photos and create a reusable personal character. Require an explicit declaration that the user owns the image or has permission from the depicted person, plus explicit consent for processing. Explain intended use, retention/deletion controls and whether a third-party provider receives the image before upload. Do not generate from a face image until the user confirms the paid price and consent. Apply provider policy and applicable privacy/biometric-data requirements; provide a way to delete source photos and derived character assets subject to legally required retention and provider limitations. Do not use uploaded face data to train models unless separately and explicitly consented.

### Asset pricing and approval
Every billable asset action (create, regenerate, upscale, transform) must show an itemized estimate, wallet balance and estimated remaining balance before confirmation. The backend must reserve funds atomically before calling the provider. Reuse of an existing asset is free unless a billable transformation is required. Prices in prototypes are mock values and must not be presented as production pricing.

### Acceptance criteria
- User can filter and browse saved Character, Scene, Style and Prop assets.
- User can reuse an owned asset in another project without regenerating it.
- User can optionally upload their own face image to create a personal character after consent and price confirmation.
- Source image and derived character have ownership, visibility, deletion and retention controls.
- Every paid asset action shows price and requires explicit confirmation before provider submission.


## 17. Simplified creation UX — mandatory
- Product Input is the default entry screen; there is no Home/Dashboard.
- Product Input includes optional character identity input. Default is AI-designed face/character. Other choices are upload authorized face photo or reuse a saved Character.
- Product Input proceeds directly to Creative Preview; no Product Analysis screen.
- Product extraction/analysis is an internal step and relevant facts/uncertainties are surfaced inside Creative Preview.
- Creative Preview includes all reference asset previews (Product, Character, Scene, Style, Props); there is no separate References screen.
- The cost estimate is the final card at the bottom of Creative Preview, after the creative plan, storyboard and reference assets.
- The primary action on Creative Preview is exactly “ยืนยันและเริ่ม Generate”.
- No billable image/reference/video API may run before explicit confirmation. Reference assets may be previewed/planned in Creative Preview; actual paid generation or transformation starts only after the user approves the displayed total and the backend reserves funds.
- Wallet and Projects remain accessible as secondary navigation destinations.

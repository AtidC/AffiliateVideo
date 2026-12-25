# AffiliateVideo — Development Guide for DeepSeek 4.1

## 1. Role and working rules

Act as a senior React/TypeScript + Go engineer implementing this repository from its actual state.

Before coding:
1. Inspect repository structure, existing source, dependencies, tests, CI and Git history.
2. Identify working behavior; do not overwrite it without a clear reason.
3. Report current architecture and the smallest safe change plan.
4. Verify official current documentation for every SDK/API. Never invent endpoints, request/response fields, provider capabilities or prices.
5. If credentials or decisions are missing, implement a mock/interface and document the gap. Never commit secrets.

Implementation rules:
- Write real compilable code, not pseudocode.
- Separate UI, domain logic, persistence and provider adapters.
- Use typed models and versioned JSON schemas.
- All financial logic is backend-only and uses integer satang.
- Add tests for critical workflows.
- Run formatter, analyzer/linter, tests and build after each milestone.
- Never replace R2V with T2V.
- Never call image-generation APIs in v1.
- Never start video generation before the single Creative Preview confirmation.
- Editing one component must not mutate other approved components.
- Update docs when decisions change.

## 2. Suggested structure

Adapt to existing repository; do not impose this layout if a suitable structure exists.

```text
/
  README.md
  docs/
    SPECIFICATION.md
    UI_DESIGN.md
    DEVELOPMENT_GUIDE.md
  prototype/    # illustrative UX/UI only, not production app
  web/          # React/TypeScript primary Web client
  app/          # Flutter Android port, later
  backend/      # Go API and orchestration
  infra/        # Firebase/GCP config
  contracts/    # JSON schemas and API contracts
```

## 3. Milestones

### M0 — Repository audit and foundation
Inspect repo, branches, CI, existing app/backend and tests. Record baseline commands and results. Document environment variables without values. Preserve existing functionality.

**Done when:** architecture and gaps are documented; existing build/test baseline is recorded.

### M1 — UI shell with mock data
Build auth/navigation shell, Product Input, Creative Preview with independent editable cards, Generation Progress, Video Result, Wallet/top-up mock UI, Projects and Character Library mock screens. Responsive desktop/mobile browser layouts.

**Done when:** navigation and component-edit interactions work; Creative Preview is mandatory; no real payment or video provider calls exist yet.

### M2 — Product extraction and Creative Intelligence
Add ProductExtractor: Shopee via short-link resolver + Product Feed D1 lookup (see SPECIFICATION.md §10; direct PDP scraping is blocked by anti-bot). The D1 feed is a partial CSV snapshot, not a complete Shopee item-ID index. This project does not have permission to use Shopee OpenPlatform / Affiliate API. Thaimart is out of scope for v1. Add LLM provider abstraction, versioned creative-plan JSON schema, fact-vs-suggestion separation, component edit/version history, diff/undo and single-CTA confirmation.

**Done when:** supported URLs extract or fail safely; creative output validates; editing one component leaves all other component versions unchanged; user confirms a specific revision through “ยืนยันและเริ่ม Generate”.

### M3 — Character assets and face consent
Add Character upload/storage/metadata, explicit face consent record, provider-sharing/retention notice, Character Library CRUD and reuse. No image generation and no Scene/Style/Props library.

**Done when:** uploaded face requires consent; only Character assets are stored; ownership and deletion are enforced.

### M4 — R2V provider integration
Verify official selected provider API first. Implement VideoGenerator with explicit R2V capability, per-scene state machine, job polling/callback, failed-scene retry and final assembly. Use extracted product images and uploaded Character photo as reference inputs.

**Done when:** request includes available reference inputs; no T2V fallback; no image-generation call; provider IDs/results persist; submissions are idempotent; successful scenes are not regenerated on partial failure.

### M5 — Wallet and payment
Implement server-side append-only ledger, top-up intents, payment adapter, PromptPay/card after merchant onboarding, webhook signature verification, idempotency, atomic reserve/capture/release/refund and receipts.

**Done when:** minimum top-up ฿100; integer satang; client cannot update balance; duplicate webhook cannot double-credit; concurrent jobs cannot overspend; pending payment is not spendable.

### M6 — Cost engine and production hardening
Add versioned pricing config with effective dates (THB per output second; no FX conversion in v1), per-scene estimate breakdown, actual-cost reconciliation, rate limits, monitoring, stuck-job reconciliation, backups and data deletion workflows.

**Done when:** estimate appears before generation; actual charge uses verified usage; pricing changes do not require app release; concurrency/idempotency tests pass; operational runbooks exist.

## 4. Required tests

- Creative plan schema validation.
- Component edit isolation and approved revision immutability.
- Product extraction for supported domains and safe failure for unsupported/blocked pages.
- R2V request includes available reference inputs; no T2V fallback; no image-generation call.
- Retry failed scene without rerunning successful scenes.
- Multi-scene estimate and pricing version.
- Satang conversion/rounding.
- Concurrent wallet reservation and no overspend.
- Webhook signature validation and duplicate delivery.
- Reserve/capture/release/refund ledger invariants.
- Provider timeout reconciliation.
- Project/asset/wallet authorization.
- Face consent required before upload/processing; Character-only asset library.

## 5. Financial invariants

- Integer satang only; never floating point for money.
- Append-only ledger with unique idempotency/reference IDs.
- Available and reserved balances reconcile to ledger.
- Reservation cannot exceed available balance.
- Capture cannot exceed reservation without a new explicit authorization.
- Pending payment is not spendable.
- Client never chooses final charge.
- Every estimate/charge records pricing configuration version and timestamp.

## 6. External dependency gates

Before coding an adapter, verify and document official:
- API base URL and auth;
- model IDs, resolution, duration and reference constraints;
- R2V endpoint and accepted reference types/count/size;
- asynchronous lifecycle, callbacks/polling and errors;
- billing formula, current price and effective date;
- data retention behavior;
- rate and concurrency limits.

v1 connects to **Higgsfield only** (see SPECIFICATION.md §7.4 for verified endpoints and constraints). HappyWan and Kling AI are not integrated in v1. CreativeLLM uses an OpenAI-compatible adapter pointed at **Deploy.com** (`https://api.deploy.com/api/v1`, models `deepseek-ai/deepseek-v4.1-flash-1214` / `zai-org/glm-5.3-flash`, see `contracts/provider/deploy.md`). No API keys are provisioned yet: adapters are implemented against documented APIs, tested with mock HTTP servers, and return `ErrNotConfigured` when credentials are absent. Re-verify before production.

Provider credentials (`LLM_API_KEY`, `HF_API_KEY_ID`, `HF_API_KEY_SECRET`) are stored as **Wrangler secrets on Cloudflare** (free; no GCP Secret Manager) and served to the Go API by the Worker endpoint `GET /provider-config` (auth: `X-State-Token`). The Go API fetches them once at startup; plain env vars override for local dev. Configure with `npx wrangler secret put <NAME>` in `worker/`.

Payment provider: verify merchant eligibility, PromptPay/card availability, current fees/VAT, webhook signatures and refund/dispute behavior.

## 7. End-of-milestone report

Report files added/changed, architecture decisions, commands executed, build/lint/test results, limitations/missing credentials and deviations from spec. Never claim a test passed unless it was actually run.

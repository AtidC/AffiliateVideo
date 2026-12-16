# AffiliateVideo — Development Guide for DeepSeek 4.1

## 1. Role and working rules

Act as a senior Flutter + Go engineer implementing this repository from its actual state.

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
- Never start video generation before Creative Preview approval and cost confirmation.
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
  app/          # Flutter, if monorepo
  backend/      # Go API and orchestration
  infra/        # Firebase/GCP config
  contracts/    # JSON schemas and API contracts
```

## 3. Milestones

### M0 — Repository audit and foundation
Inspect repo, branches, CI, existing app/backend and tests. Record baseline commands and results. Document environment variables without values. Preserve existing functionality.

**Done when:** architecture and gaps are documented; existing build/test baseline is recorded.

### M1 — UI shell with mock data
Build auth/navigation shell, Home/Projects, product URL entry, Wallet/top-up mock UI, Creative Preview with independent editable cards, Generation Confirmation, progress and result mock screens. Phone and tablet layouts.

**Done when:** navigation and component-edit interactions work; Creative Preview is mandatory; no real payment or video provider calls exist yet.

### M2 — Product extraction and Creative Intelligence
Add ProductExtractor interface/manual fallback, LLM provider abstraction, versioned creative-plan JSON schema, fact-vs-suggestion separation, component edit/version history, diff/undo and approval.

**Done when:** partial extraction is safe; creative output validates; editing one component leaves all other component versions unchanged; user approves a specific revision.

### M3 — Reference assets
Add ImageGenerator interface, asset storage/metadata, product/character/environment/style references, preview/accept/replace/regenerate and character continuity.

**Done when:** required references are ready before R2V; asset retry is independent; ownership is enforced.

### M4 — R2V provider integration
Verify official selected provider API first. Implement VideoGenerator with explicit R2V capability, per-scene state machine, job polling/callback, failed-scene retry and final assembly.

**Done when:** request includes approved references; no T2V fallback; provider IDs/results persist; submissions are idempotent; successful scenes are not regenerated on partial failure.

### M5 — Wallet and payment
Implement server-side append-only ledger, top-up intents, payment adapter, PromptPay/card after merchant onboarding, webhook signature verification, idempotency, atomic reserve/capture/release/refund and receipts.

**Done when:** minimum top-up ฿100; integer satang; client cannot update balance; duplicate webhook cannot double-credit; concurrent jobs cannot overspend; pending payment is not spendable.

### M6 — Cost engine and production hardening
Add versioned pricing config with effective dates, FX source/timestamp, per-scene estimate breakdown, actual-cost reconciliation, rate limits, monitoring, stuck-job reconciliation, backups and privacy/deletion workflows.

**Done when:** estimate appears before generation; actual charge uses verified usage; pricing changes do not require app release; concurrency/idempotency tests pass; operational runbooks exist.

## 4. Required tests

- Creative plan schema validation.
- Component edit isolation and approved revision immutability.
- Product extraction failure/manual fallback.
- R2V request includes correct reference assets; no T2V fallback.
- Retry failed scene without rerunning successful scenes.
- Multi-scene estimate and pricing version.
- Satang conversion/rounding.
- Concurrent wallet reservation and no overspend.
- Webhook signature validation and duplicate delivery.
- Reserve/capture/release/refund ledger invariants.
- Provider timeout reconciliation.
- Project/asset/wallet authorization.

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
- data retention/privacy/commercial terms;
- rate and concurrency limits.

Higgsfield: obtain written confirmation that this user-facing, usage-billed integration is allowed. Do not assume API resale/redistribution is permitted.

Payment provider: verify merchant eligibility, PromptPay/card availability, current fees/VAT, webhook signatures, refund/dispute behavior and Thai stored-value/wallet implications.

## 7. End-of-milestone report

Report files added/changed, architecture decisions, commands executed, build/lint/test results, limitations/missing credentials and deviations from spec. Never claim a test passed unless it was actually run.

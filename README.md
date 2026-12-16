# AffiliateVideo

AI Affiliate Creative Studio — mobile-first app that turns a product URL into a reviewed creative plan and short-form affiliate video.

> Working project name only. Final brand name has not been selected.

## Non-negotiable product principles

- AI acts as the Creative Director; ordinary users should not need prompt-writing skills.
- A complete **Creative Preview** is mandatory before video generation.
- Generate reference assets first, then use **Reference-to-Video (R2V)**. Do not substitute Text-to-Video.
- Users can edit one creative component without silently changing other approved components.
- Users pay from a prepaid THB cash Wallet. No credit/token packs, subscriptions, or direct per-generation card charges.
- Minimum wallet top-up: **฿100**.
- Show estimated cost before generation; reserve funds server-side, reconcile actual usage, and release unused reservation.
- Mobile and tablet are primary. Prefer serverless/low-maintenance infrastructure.

## Documentation

- [Master Product & Technical Specification](docs/SPECIFICATION.md)
- [UI / UX Design Specification](docs/UI_DESIGN.md)
- [Development Guide for DeepSeek 4.1](docs/DEVELOPMENT_GUIDE.md)

## Proposed stack

Flutter + Material 3 + Riverpod; Go backend on Cloud Run/Cloud Functions; Firebase Auth, Firestore and Cloud Storage. Provider adapters should isolate LLM, product extraction, image generation, R2V video generation and payment gateways.

## Status

Documentation baseline. Inspect repository contents before implementing. Verify current provider APIs, prices, commercial terms and Thai payment/legal requirements before production.

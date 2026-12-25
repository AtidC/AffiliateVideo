# AffiliateVideo

AI Affiliate Creative Studio — mobile-first app that turns a product URL into a reviewed creative idea and short-form affiliate video.

> Working project name only. Final brand name has not been selected.

## Non-negotiable product principles

- AI acts as the Creative Director: it analyzes the product and decides how the product should be sold and how the video should be made.
- A complete **Creative Preview** is mandatory before video generation. In v1 it is an idea/plan only; no image-generation model is called.
- Generate video with **Reference-to-Video (R2V)** using extracted product images and, when provided, the user's uploaded Character photo. Do not substitute Text-to-Video.
- Users can edit one creative component without silently changing other approved components.
- Users pay from a prepaid THB cash Wallet. No credit/token packs, subscriptions, or direct per-generation card charges.
- Minimum wallet top-up: **฿100**.
- Show estimated cost before generation; reserve funds server-side, reconcile actual usage, and release unused reservation.
- Supported product URLs in v1: `https://shopee.co.th/` and `https://s.shopee.co.th/` (short link). Thaimart is out of scope for v1.
- Face consent is the only consent/compliance gate in v1.
- Asset library stores only uploaded Character assets.
- No analytics, retention measurement or conversion measurement in v1.
- The app's job ends at delivering the video. How the user uses the video afterward is outside the app.
- Responsive Web is the primary v1 target. Android/Flutter is a later port.

## Documentation

- [Master Product & Technical Specification](docs/SPECIFICATION.md)
- [UI / UX Design Specification](docs/UI_DESIGN.md)
- [Development Guide for DeepSeek 4.1](docs/DEVELOPMENT_GUIDE.md)
- [Development Plan](docs/DEVELOPMENT_PLAN.md)
- [Folder Structure](docs/FOLDER_STRUCTURE.md)
- [Shopee feed import to D1](docs/D1_SHOPEE_IMPORT.md)

## Prototype

`prototype/index.html` is an illustrative UX/UI example, not a production app. Its mock data, prices and interactions are not acceptance criteria.

## Proposed stack

React + TypeScript + Vite Web client with Chrome Extension extraction; Go backend on Cloud Run/Cloud Functions; Firebase Auth, Firestore and Cloud Storage. Flutter + Material 3 remains the later Android port. Provider adapters should isolate LLM, product extraction, R2V video generation and payment gateways.

## Status

Documentation baseline. Inspect repository contents before implementing. Verify current provider APIs and prices before production.

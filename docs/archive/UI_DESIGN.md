# AffiliateVideo — UI / UX Design Specification

Version 1.3 · React / TypeScript / Vite · Responsive Web first

> `prototype/index.html` is an illustrative UX/UI example, not a production app. Its mock data, prices and interactions are not acceptance criteria.

## 1. UX principles

- Designed for ordinary users who work from a phone/tablet and do not know prompt engineering.
- One clear primary action per screen; use plain language, not model/API terminology.
- Always show a full **Creative Preview** before video generation.
- Creative Preview is an **idea/plan** shown to the user: concept, audience, character, visual direction, hook/script, storyboard, audio direction and rationale. It does not contain generated images in v1.
- Approval and price confirmation happen together through the single primary CTA **“ยืนยันและเริ่ม Generate”**.
- Show cost in THB before spending.
- Preserve approved content; editing one item cannot silently change another.
- Provide loading, empty, partial, failure, offline and insufficient-balance states.
- Face consent is the only consent/compliance gate in v1.
- No analytics, retention measurement or conversion measurement in v1.

## 2. Navigation

Phone bottom navigation: Create, Projects, Wallet, Characters.

Creation stepper:
1. Product
2. Creative Preview
3. Generate
4. Result

There is no Home/Dashboard, Product Analysis, References or separate Generation Confirmation screen.

## 3. Screens

### 3.1 Product Input (default entry screen)
- Header with app identity, wallet balance shortcut and profile.
- Product URL field with paste action. Supported domains: `https://shopee.co.th/` and `https://s.shopee.co.th/` (short link). Reject other domains (including `thaimart.com` in v1) with a clear message.
- **Auto-extract on paste (2026-12-19):** as soon as the field contains a valid supported URL, extraction starts automatically (600 ms debounce) — no button press needed. The keyboard is dismissed when extraction begins.
- While extracting: inline spinner with the label "กำลังดึงข้อมูลสินค้า...".
- When extraction succeeds, a product preview card appears inline showing:
  - product title (from `og:title`);
  - product description (from `og:description`, truncated);
  - a 4-column grid of all extracted product images. Tapping an image toggles it as an R2V reference input (no auto-selection; the selection starts empty). Selected images get a highlighted border and a check badge.
- Tapping an image opens a full-screen gallery: pinch zoom (0.5x–5x), double-tap zoom (2.5x), swipe to change image (horizontal drag pans the image instead while zoomed), and a check button to select/deselect the image as a reference.
- Optional “อยากบอกอะไรกับ AI เพิ่มเติมไหม?” brief.
- Video format is fixed to 9:16 (vertical). Do not show a format selector in v1.
- Optional character-face selector:
  - **AI designs the face** (default; no upload required);
  - **Use my face / authorized person's face** (upload + explicit face consent);
  - **Reuse saved Character**.
- Uploading a face requires image selection and explicit face consent before proceeding. Show a short explanation of processing, provider sharing, retention and deletion.
- Primary button: **สร้าง Creative Preview**. It reuses the already-extracted product data; the selected product images are sent to the backend as `productImages` (the LLM sees up to 3 of them).
- No manual product-entry fallback in v1. If extraction fails, show a clear error state and let the user retry or edit the URL.
- First-use empty state explains that a product link is enough to begin.

### 3.2 Creative Preview — mandatory screen

This is the central review screen. It must show the proposed creative idea before any video-generation request. It contains no generated images.

Recommended vertical layout:
- Header: product thumbnail (from extracted product page when available), project name, “Creative Preview”, draft/revision status.
- Creative concept: angle, target audience, customer problem and rationale.
- Character: appearance, wardrobe/personality and Edit action. If the user uploaded a face, show the uploaded photo preview; otherwise show a text/placeholder description.
- Visual direction: location, lighting, palette, style and camera language.
- Hook/script: opening line, voiceover, on-screen text and CTA.
- Storyboard: separate scene cards with scene number, duration, purpose, visual action, camera movement, voiceover/caption and Edit action. Scene cards do not contain generated reference images.
- Audio: voice, language, music mood and sound effects.
- Rationale: why AI chose this angle.
- Planned reference inputs: extracted product images when available, uploaded Character photo when provided, and text descriptions for scene/style/props. Clearly label that no images are generated in v1.
- Cost Estimate card as the final content card, after all preview content. It shows itemized scene/video costs, total estimate, current Wallet balance and estimated remaining balance. No image-generation line items.
- Sticky primary CTA labeled exactly **ยืนยันและเริ่ม Generate**.

Example scene card:

```text
SCENE 01 · 0–5 sec · HOOK
Visual: Character notices an everyday problem and picks up the product.
Camera: Medium close-up, gentle push-in.
Voice: “เคยเจอปัญหาแบบนี้ไหม?”
On-screen text: “ปัญหาที่เจอทุกวัน”
[Edit this scene]
```

Component editing:
- Each card has its own Edit action.
- Open a focused editor/bottom sheet for that component.
- Save creates a new version of the selected component only.
- If another component must change, show a separate proposed diff and ask permission.
- Show before/after for AI rewrites; support Undo/Restore.
- Approved revisions are immutable. Reopening creates a new draft.

### 3.3 Generation progress
- Overall status and stage.
- Individual scene cards: queued / processing / complete / failed.
- Completed scene outputs remain available if another scene fails.
- Retry only failed scene; disclose possible extra cost.
- Restore progress after app restart.

### 3.4 Video result
- Video player and download/share actions.
- Scene outputs and assembled result.
- Receipt with estimate, actual amount, wallet ledger reference and pricing version/time.
- New version creates a new draft; never overwrite previous output.
- No product-link/caption package in v1; how the user uses the video afterward is outside the app.

### 3.5 Wallet
Wallet overview: available balance, reserved amount, Add money action, recent transactions.

Top-up wireframe:

```text
MY WALLET

Available balance
฿200.00

ADD MONEY
[ ฿100 ] [ ฿200 ] [ ฿500 ] [ ฿1,000 ]
Custom amount: ฿ ______
Minimum top-up ฿100

PAYMENT METHOD
( ) PromptPay
( ) Credit / Debit card

[Continue]
```

Quick amounts are not packages. Wallet is money, not credits/coins/tokens. Show applicable gateway fees before payment. Payment states: pending, success and failed. Credit funds only after server-side verification.

Transaction history includes top-up, reservation, generation capture, release, refund and adjustment. Show date, description, signed amount, status and detail/receipt.

### 3.6 Projects
Search/filter by status; show product thumbnail/title, draft/waiting approval/generating/completed/failed status, and resume action.

### 3.7 Character Library
- Stores only Character assets uploaded by the user.
- Each card shows the uploaded photo preview, name, version, last-used/project count and actions to preview, rename, reuse or delete.
- Upload area for a new face photo with local preview, image requirements, explicit face consent checkbox and a short explanation of processing, provider sharing, retention and deletion.
- No Scene, Style, Props or Product asset library in v1.
- No generated character views in v1; store the uploaded source photo(s) only.

## 4. Responsive layout

Phone: single-column cards, sticky bottom action with safe-area inset, large touch targets, focused full-screen editors.

Tablet: two-column Creative Preview where useful (preview left, editable sections right), persistent project navigation, readable storyboard cards.

## 5. Required UI states

- Unsupported product domain → clear message listing supported domains.
- Product extraction failed → clear error state with retry/edit URL; no manual product-entry fallback in v1.
- Invalid LLM output → safe retry; preserve user input.
- Insufficient wallet → top-up and return to same project/confirmation.
- Payment pending → do not show as available funds.
- Duplicate webhook → one ledger entry only.
- Scene failure → keep successful scenes and retry failed scene only.
- Provider timeout → reconcile before resubmission.
- Offline → preserve local draft and show sync state.
- Estimate expired → refresh and ask user to confirm again.

## 6. Accessibility and localization

Thai-first, English-ready. Format currency as THB. Do not rely on color alone for status. Support scalable text, contrast, screen readers and accessible touch targets.

## 7. Suggested Web components

AppShell, PrimaryActionBar, ProductUrlInput, ProductFactCard, CreativeConceptCard, EditableComponentCard, CharacterReferenceCard, StoryboardSceneCard, PlannedReferenceInputList, CostBreakdownCard, WalletBalanceCard, TopUpAmountSelector, PaymentMethodSelector, TransactionListTile, SceneGenerationStatusCard, EmptyState, ErrorState and LoadingState.

Keep components presentation-focused. Use typed domain models and repository/state modules. Never place wallet calculations or provider API calls inside UI components.

## 8. Simplified creation flow — mandatory

The app opens directly on **Product Input**, not a Home/Dashboard. Product Input contains the product URL, optional brief, a fixed 9:16 format indicator and an optional character-face selector:
- **AI designs the face** (default; no upload required);
- **Use my face / authorized person's face** (upload + explicit face consent);
- **Reuse saved Character**.

The Product Input primary button is **สร้าง Creative Preview**. It goes directly to Creative Preview; do not show a separate Product Analysis screen.

Creative Preview is a single consolidated screen containing:
1. Creative concept, audience, character, visual style, hook/script, audio direction and rationale.
2. Storyboard scenes with per-scene edit actions.
3. Planned reference inputs: extracted product images when available, uploaded Character photo when provided, and text descriptions for scene/style/props. No generated images.
4. The **Cost Estimate card as the final content card**, after all preview content. It shows itemized scene/video costs, total estimate, current Wallet balance and estimated remaining balance.
5. A sticky primary CTA labeled exactly **ยืนยันและเริ่ม Generate**.

Do not create a separate References screen, separate cost confirmation screen, or an extra “approve creative plan” step. User approval and price approval happen together through the single primary CTA. Wallet, Projects and Character Library remain secondary navigation items. Generation Progress and Result remain separate status/output screens.

**Billing safety:** no image-generation API is called in v1. R2V video generation starts only after the user confirms the displayed estimate. The backend then atomically reserves the estimate before provider submission. This keeps the one-screen review experience without hidden charges.

# AffiliateVideo — UI / UX Design Specification

Version 1.0 · Flutter / Material 3 · Phone and tablet first

## 1. UX principles

- Designed for ordinary users who work from a phone/tablet and do not know prompt engineering.
- One clear primary action per screen; use plain language, not model/API terminology.
- Always show a full **Creative Preview** before video generation.
- Creative approval and paid generation confirmation are two separate actions.
- Show cost in THB before spending.
- Preserve approved content; editing one item cannot silently change another.
- Provide loading, empty, partial, failure, offline and insufficient-balance states.

## 2. Navigation

Phone bottom navigation: Home, Projects, Wallet, Profile.

Creation stepper:
1. Product
2. Creative
3. References
4. Generate
5. Result

## 3. Screens

### 3.1 Home
- Header with app identity, wallet balance shortcut and profile.
- Primary “Create a video” card.
- Product URL field with paste action.
- Optional “Anything AI should know?” brief.
- Recent projects with thumbnail, product title, update time and status.
- First-use empty state explains that a product link is enough to begin.

### 3.2 Create project / Product analysis
Input: product URL, optional brief, target platform/aspect ratio and optional uploaded product photos.

Show extracted product image/title/details only when reliably available. Separate confirmed facts from unknown/unverified fields. Allow user correction. If extraction is blocked, offer manual product details and image upload. Never fabricate price, discount, specifications or product claims.

### 3.3 Creative Preview — mandatory screen

This is the central review screen. It must show the proposed creative before any video-generation request.

Recommended vertical layout:
- Header: product thumbnail, project name, “Creative Preview”, draft/revision status.
- Creative concept: angle, target audience, customer problem and rationale.
- Character: reference image, appearance, wardrobe/personality and Edit action.
- Visual direction: location, lighting, palette, style and camera language.
- Hook/script: opening line, voiceover, on-screen text and CTA.
- Storyboard: separate scene cards with scene number, duration, purpose, reference thumbnail, visual action, camera movement, voiceover/caption and Edit action.
- Audio: voice, language, music mood and sound effects.
- Sticky bottom button: “Approve creative plan”.

Example scene card:

```text
SCENE 01 · 0–5 sec · HOOK
[Reference image preview]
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

### 3.4 Reference asset review
Group assets into Product, Character, Environment and Style/Composition. Each asset shows preview, intended use, version, and Accept / Replace / Regenerate actions. Generate video only after required references are ready and accepted.

### 3.5 Generation Confirmation
Must distinguish estimate from final charge. Example wireframe (illustrative amounts, not live pricing):

```text
REVIEW & GENERATE
Product video
Reference-to-Video · 1080p
2 scenes · 10 seconds total

Scene 01 (5 sec)              ฿34.00
Scene 02 (5 sec)              ฿34.00
Image / voice / other         ฿ 7.00
Estimated total               ฿75.00

Wallet balance                ฿200.00
Estimated balance after       ฿125.00

[Confirm & Generate]
```

Calculate real estimates from current provider pricing, FX, references, audio and billable items. Display estimate timestamp and explain final usage may vary. If balance is insufficient, show “Top up wallet” and preserve project state. Backend revalidates estimate and balance at confirmation.

### 3.6 Generation progress
- Overall status and stage.
- Individual scene cards: queued / processing / complete / failed.
- Completed scene outputs remain available if another scene fails.
- Retry only failed scene; disclose possible extra cost.
- Restore progress after app restart.

### 3.7 Video result
- Video player and export/share actions.
- Scene outputs and assembled result.
- Receipt with estimate, actual amount, wallet ledger reference and pricing version/time.
- New version creates a new draft; never overwrite previous output.

### 3.8 Wallet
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

### 3.9 Projects
Search/filter by status; show product thumbnail/title, draft/waiting approval/generating/completed/failed status, and resume action.

### 3.10 Character library
Saved character references, description, visual version/continuity details. Reuse only after user selects the character.

## 4. Responsive layout

Phone: single-column cards, sticky bottom action with safe-area inset, large touch targets, focused full-screen editors.

Tablet: two-column Creative Preview where useful (preview left, editable sections right), persistent project navigation, readable storyboard cards.

## 5. Required UI states

- Product extraction failed → manual input/upload.
- Invalid LLM output → safe retry; preserve user input.
- Reference generation failed → retry only failed asset.
- Insufficient wallet → top-up and return to same project/confirmation.
- Payment pending → do not show as available funds.
- Duplicate webhook → one ledger entry only.
- Scene failure → keep successful scenes and retry failed scene only.
- Provider timeout → reconcile before resubmission.
- Offline → preserve local draft and show sync state.
- Estimate expired → refresh and ask user to confirm again.

## 6. Accessibility and localization

Thai-first, English-ready. Format currency as THB. Do not rely on color alone for status. Support scalable text, contrast, screen readers and accessible touch targets.

## 7. Suggested Flutter widgets

AppScaffold, PrimaryActionBar, ProductUrlInput, ProductFactCard, CreativeConceptCard, EditableComponentCard, CharacterReferenceCard, StoryboardSceneCard, ReferenceAssetGrid, CostBreakdownCard, WalletBalanceCard, TopUpAmountSelector, PaymentMethodSelector, TransactionListTile, SceneGenerationStatusCard, EmptyState, ErrorState and LoadingState.

Keep widgets presentation-focused. Use Riverpod for state and typed domain models. Never place wallet calculations or provider API calls inside UI widgets.


## Asset Library — updated requirements

The navigation item is **คลัง Assets** (not only Character Library). It contains reusable assets grouped and filterable by Character, Scene/Environment, Style and Props. Each card shows a preview, name, type, version, last-used/project count, and actions to preview, edit, duplicate, archive/delete, or reuse in the current project. Product references remain linked to the correct product/project unless the user explicitly reuses a verified matching product asset.

### Personal Character from a face photo
Include an optional upload area on the Asset Library screen. Show a local preview, image requirements, a permission/consent checkbox, and a short explanation of processing, provider sharing, retention and deletion. The user can create a personal character from their own face or a person whose image they are authorized to use. Never upload/process until both consent and price confirmation are complete. The resulting character should be saved as a reusable Character asset with multiple reference views when supported, not represented as a single universal sprite/sheet.

### Price confirmation for every paid action
Before any paid Asset action (create, regenerate, upscale, transform) show a confirmation modal/screen with: action name, asset type, quantity/output count, provider/model or quality where relevant, itemized price, Wallet balance, estimated remaining balance, and cancel/confirm actions. The UI must clearly label mock prices in the prototype. Reusing an already-created asset should be free unless a billable transformation is required. Video confirmation continues to show scene-by-scene cost, other costs, total estimate and Wallet balance.


## 8. Simplified creation flow — revised
The app opens directly on **Product Input**, not a Home/Dashboard. Product Input contains the product URL, optional brief, video format and an optional character-face selector:
- **AI designs the face** (default; no upload required);
- **Use my face / authorized person's face** (upload + explicit consent);
- **Reuse saved Character**.

The Product Input primary button is **สร้าง Creative Preview**. It goes directly to Creative Preview; do not show a separate Product Analysis screen.

Creative Preview is a single consolidated screen containing:
1. Creative concept, audience, character, visual style, hook/script and audio direction.
2. Storyboard scenes with per-scene edit actions.
3. Reference Asset previews for Product, Character, Scene/Environment, Style and Props.
4. Optional save-to-library control for reusable Character, Scene and Style assets.
5. The **Cost Estimate card as the final content card**, after all preview content. It shows itemized scene/video and asset costs, total estimate, current Wallet balance and estimated remaining balance.
6. A sticky primary CTA labeled exactly **ยืนยันและเริ่ม Generate**.

Do not create a separate References screen, separate cost confirmation screen, or an extra “approve creative plan” step. User approval and price approval happen together through the single primary CTA. Wallet and Projects remain secondary navigation items. Generation Progress and Result remain separate status/output screens.

**Billing safety:** the preview can show proposed/reference preview cards, but no paid image/reference generation, transformation or video API may be called until the user confirms the displayed estimate. The backend then atomically reserves the estimate before provider submission. This keeps the one-screen review experience without hidden charges.

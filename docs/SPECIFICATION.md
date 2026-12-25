# AffiliateVideo — Master Product & Technical Specification

Version 1.4 · Working project name: AffiliateVideo

## 1. Product vision

Build a mobile-first AI Affiliate Creative Studio for ordinary users working from a phone or tablet. A user pastes a product URL from a supported marketplace. AI acts as the Creative Director: it analyzes the product, decides how the product should be sold, and proposes how the video should be made. The user reviews and edits the idea in **Creative Preview**, then confirms generation. The system generates the video with Reference-to-Video (R2V) and returns the finished video.

The app's job ends at delivering the video. How the user uses the video afterward is outside this app's scope.

**Version 1 scope decisions**

- Supported product URLs: `https://shopee.co.th/` and `https://s.shopee.co.th/` (short link). Thaimart is out of scope for v1 (see §18).
- Creative Preview is an **idea/plan** shown to the user: concept, audience, character, visual direction, hook/script, storyboard, audio direction and rationale.
- **Version 1 does not call image-generation models.** Creative Preview does not contain generated images. Reference inputs are limited to product images from the verified product source and, if the user chooses, the user's uploaded Character photo.
- **Face consent is the only consent/compliance gate in v1.** No moderation, claims-review or analytics workflow is required in v1.
- **No performance measurement or analytics.** AI decides the creative direction; the app does not measure retention, views, sales or conversion.
- **Asset library stores only uploaded Character assets.** No Scene, Style, Props or Product asset library.
- **No manual product-entry fallback in v1.** If extraction from a supported URL fails, show a clear failure state; improve extraction later.
- **Wallet and top-up rules remain unchanged.** The app uses its own provider account and charges the user from the prepaid THB Wallet.

## 2. Non-negotiable rules

1. **Creative Preview before video generation.** Product analysis must never trigger video generation automatically.
2. **R2V, not T2V.** Use available reference inputs (verified product images and, when provided, the uploaded Character photo) with a verified Reference-to-Video endpoint. Never silently fall back to Text-to-Video.
3. **No image generation in v1.** Do not call image-generation, image-editing or reference-image-generation APIs in v1. Creative Preview is text/plan only.
4. **Component-level editing.** Editing one component must not rewrite other approved components. Store component versions and show dependency changes separately for user approval.
5. **Single explicit confirmation.** The primary CTA on Creative Preview is exactly **“ยืนยันและเริ่ม Generate”**. Creative approval and price confirmation happen together through this CTA. There is no separate approve-creative, reference-review or cost-confirmation screen.
6. **Cash Wallet.** Wallet balance is real THB stored as integer satang. No credit/token packages, subscriptions or per-generation card charges.
7. **Minimum top-up ฿100.** Custom amount is allowed. Suggested quick amounts ฿100/฿200/฿500/฿1,000 are convenience amounts, not packages.
8. **Actual-cost accounting.** Estimate before generation; reserve atomically; capture verified actual usage; release unused reservation.
9. **Retry only failed scenes.** Successful scene outputs must be reused.
10. **No fabricated product facts.** If extraction is blocked or incomplete, do not invent specifications, discounts, certifications, ingredients, health benefits or performance claims. Show what is known and what is unknown.
11. **Backend authority.** Never trust client wallet balance, payment status, provider cost or generation state.
12. **Face consent only.** Uploading a face photo requires explicit consent. No other consent, moderation or claims workflow is required in v1.
13. **Character-only asset library.** Only Character assets uploaded by the user are stored for reuse.
14. **No analytics or measurement in v1.** Do not build retention, conversion, view or sales measurement.

## 3. Main user journey (simplified MVP flow)

The primary creation flow has only two user-facing creation screens:

1. **Product Input** is the first screen after entering the creation workspace. User pastes a product URL from `shopee.co.th` or `s.shopee.co.th`, may add a brief, and creates a fixed 9:16 vertical video.
2. On Product Input, user optionally chooses the character face source:
   - AI-designed face/character (default; no user input required);
   - upload the user's own face or a person whose image they are authorized to use, with explicit face consent;
   - reuse a saved Character asset.
3. Selecting an uploaded face requires image selection and explicit face consent before proceeding. The app must disclose processing/provider sharing and retention terms before upload/processing.
4. User taps **สร้าง Creative Preview**. There is no separate Product Analysis screen. Product lookup and Creative Intelligence run as background workflow steps and their verified facts/unknowns appear within Creative Preview where relevant.
5. **Creative Preview** contains the complete creative idea: concept, audience, character, visual direction, hook/script, storyboard, audio direction, rationale, and planned reference inputs. It does **not** contain generated images. There is no separate References screen.
6. User can edit individual components or scenes without silently changing other approved components.
7. Append the complete itemized **Cost Estimate card at the bottom of Creative Preview**, after the storyboard and planned reference inputs. Show wallet balance and estimated remaining balance.
8. The primary CTA on Creative Preview is exactly **“ยืนยันและเริ่ม Generate”**. There is no separate approve-creative, reference-review or cost-confirmation screen.
9. On explicit confirmation, backend validates and atomically reserves the approved estimate. Only then may R2V video generation be submitted. No image-generation API is called in v1.
10. Generate each scene independently via R2V; retry only failed scenes after showing the new cost and getting confirmation.
11. Reconcile verified actual usage, capture actual charge and release unused reservation.
12. Show final result and receipt.

The **Home/Dashboard, Product Analysis, References and separate Generation Confirmation screens are removed from the MVP navigation and creation flow**. Wallet, Projects and Character Library remain secondary destinations, not dashboards.

## 4. Creative Intelligence

### Responsibilities
Creative Intelligence is a separate LLM-powered application layer. Video providers are media generation providers, not the Creative Director.

It must:
- understand available product facts and uncertainty;
- identify a plausible audience and customer problem;
- decide how the product should be sold and select an appropriate creative angle;
- create an original hook/script and coherent storyboard;
- define character, setting, style, lighting, composition and camera language;
- specify per-scene action, duration, continuity and reference inputs;
- plan voice, sound, captions and CTA;
- explain creative rationale without guaranteeing views, sales or conversion.

The AI decides the creative direction. The app does not measure performance or feed back retention/conversion data in v1.

### Evidence and claims
Keep extracted facts separate from AI-generated suggestions. Store source, extraction time and confidence where available. Do not invent specifications, discounts, certifications, ingredients, health benefits or performance claims. Mark uncertain details and request confirmation.

### Structured plan
LLM output must validate against a versioned JSON Schema. Treat the following as an illustrative domain shape, not an external provider payload:

```json
{
  "schemaVersion": "1.4",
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
      "referenceInputs": {
        "productImageIds": [],
        "characterAssetId": null
      },
      "r2vPrompt": "..."
    }]
  },
  "audio": {},
  "cta": {},
  "rationale": "...",
  "approval": { "status": "draft" }
}
```

### Component editing/versioning
Use independently versioned components such as product_summary, audience, concept, character, visual_direction, hook, script, storyboard.scene-01, audio and cta.

An edit command includes target component ID, current version, user instruction and read-only context. The model returns the targeted component only. If another component needs to change, present a proposed dependency diff and ask the user. Never silently apply it. Keep approved revisions immutable; reopening creates a new draft revision. Support diff, undo and restore.

## 5. Reference inputs (no image generation in v1)

Version 1 does not generate reference images. The only reference inputs are:

- **Product images** from the verified product source, when available;
- **Character photo(s)** uploaded by the user, when the user chooses to upload a face and gives face consent.

Scene, environment, style and props are described in text in Creative Preview. They are not generated images and are not stored as reusable assets.

Each reference input stores ID, type, storage URI, source, dimensions, status and version where applicable. Maintain character identity and visual continuity across scenes using the uploaded Character photo and prompt instructions.

If a selected R2V provider requires generated reference images, that provider is out of v1 scope unless the product decision changes. Never silently call an image-generation API.

### Character asset
A Character asset is created only from user-uploaded face photos. It stores the source photo(s), consent record, ownership, timestamps and deletion state. It can be reused in later projects. Do not generate additional character views in v1.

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
- Scene durations must fit the selected provider/model limits. Do not assume a 5-second scene is supported by every model.

## 7. Provider evaluation (verified from official documentation)

This section records what was verified from official provider documentation during the v1 planning pass. Prices change; re-verify before production. These are provider capabilities, not a final provider selection.

### 7.1 Higgsfield

- Official API docs: https://docs.higgsfield.ai/docs
- Console/API keys: https://console.higgsfield.ai
- Base URL: `https://api.higgsfield.ai`
- Auth: `Authorization: Key ${HF_API_KEY_ID}:${HF_API_KEY_SECRET}` (server-side only per provider docs).
- Lifecycle: submit returns `request_id`, `status_url`, `cancel_url`; poll `status_url` or use webhooks. Supports `Idempotency-Key`.
- Billing: pay-as-you-go balance; failed and `nsfw` requests are not charged; canceled queued requests are refunded. Output files are retained for 7 days by default; download to own storage.
- Estimate endpoint: `POST https://api.higgsfield.ai/estimate/{model}` returns a USD estimate for the authenticated account.
- Verified R2V / image-reference endpoints:
  - `POST /wan/v2.7/reference-to-video` — 2–10 s, 720p/1080p, 16:9 or 9:16, combined image+video references ≤ 5.
  - `POST /alibaba/wan-3.0/reference-to-video` — 2–30 s, 480p/720p/1080p, aspect ratios 16:9, 4:3, 1:1, 3:4, 9:16, adaptive; `image_urls` up to 10, `video_urls` up to 5, `audio_urls` up to 5; `generate_audio` defaults to true.
  - `POST /bytedance/seedance-2.5/reference-to-video` — 4–30 s, 480p/720p/1080p, aspect ratios 16:9, 4:3, 1:1, 3:4, 9:16, 21:9; up to 30 images, 10 videos and 10 audio files, max 50 items total.
  - `POST /kling-video/omni/image-reference` — 3–10 s, 16:9/9:16/1:1, `image_urls`, `mode` std/pro.
  - `POST /kling-video/o3/image-reference` — 3–15 s, 16:9/9:16/1:1, `image_urls`, multi-shot up to 6 prompts.
- The public Higgsfield catalog lists a “Happy Wan” model, but the verified model docs above cover Wan 2.6/2.7/3.0, Seedance 2.5, Kling Omni/O3 and Happy Horse. Confirm the exact Happy Wan endpoint and parameters in the console before integrating.

### 7.2 HappyWan (Alibaba Cloud Model Studio) — not integrated in v1

HappyWan is Alibaba Cloud's all-in-one reference video generation model, available through Alibaba Cloud Model Studio (Bailian). It is not the same product as the independent happywan.co website.

- Official model page: https://www.alibabacloud.com/help/en/model-studio/happywan
- Official API reference: https://www.alibabacloud.com/help/en/model-studio/happywan-video-generation-api-reference
- Model IDs: `happywan` (standard), `happywan-prime` (fast version, same capabilities), `happywan-prime-us` (US fast version).
- Capabilities: text-to-video, image-to-video (first frame, last frame, first and last frames), reference-to-video, video editing and video extension. Up to 45 seconds, default 24 fps, 480P/720P/1080P.
- Reference inputs: up to 70 total — 50 `reference_image`, 10 `reference_video` (total ≤ 45 s), 10 `reference_audio` (total ≤ 45 s). `first_frame`/`last_frame` are mutually exclusive with `reference_image`/`reference_video`/`reference_audio`; do not mix them in one request. `reference_image`, `reference_video` and `reference_audio` can be combined freely.
- Parameters: `reference_task_type` (`auto`, `reference`, `edit`, `extend`), `resolution` (`1080P` default, `720P`, `480P`), `ratio` (`adaptive` default, `21:9`, `16:9`, `4:3`, `1:1`, `3:4`, `9:16`), `duration` (integer 2–45, or `-1` for intelligent duration), `audio` (default true; same price with audio on/off), `watermark` (default false), `output_format` (`mp4` default, `mov`).
- Auth: `Authorization: Bearer <API Key>` (Model Studio API key). Requests must use the workspace-specific domain `https://{WorkspaceId}.{region}.maas.aliyuncs.com`; the DashScope domain is not supported. Model, endpoint URL and API key must be in the same region.
- Lifecycle: `POST /api/v1/services/aigc/video-generation/video-synthesis` with header `X-DashScope-Async: enable`; returns `task_id` and `task_status` (`PENDING`, `RUNNING`, `SUCCEEDED`, `FAILED`, `CANCELED`, `UNKNOWN`). Poll `GET /api/v1/tasks/{task_id}` (suggested interval ~15 s). Task can be queried for 24 hours; result video URL is valid for 24 hours — download to own storage promptly. Query API default RPS limit 20; asynchronous task callbacks are available.
- Billing: pay-as-you-go by video seconds. Failed requests do not incur fees. Fee = input video duration × input unit price + output video duration × output unit price; both prices depend on output resolution. Singapore (International) list prices: `happywan` 480P $0.05/s, 720P $0.10/s, 1080P $0.20/s; `happywan-prime` 480P $0.068/s, 720P $0.14/s, 1080P $0.28/s output (input $0.0408/$0.084/$0.168 per second). No free quota. Re-verify current prices in the console.

### 7.3 Kling AI — not integrated in v1

- Official API docs: https://kling.ai/document-api
- API domain outside China: `https://api-singapore.klingai.com`
- Auth: new standard `Authorization: Bearer <API Key>`; legacy Access Key + Secret Key JWT flow also documented.
- Lifecycle: create task returns `task_id` and `task_status` (`submitted`, `processing`, `succeed`, `failed`); query by task ID or `external_task_id`; optional `callback_url` for callbacks. Result URLs are cleared after 30 days.
- Verified reference / multi-image endpoints:
  - `POST /v1/videos/multi-image2video` — model `kling-v1-6`, up to 4 reference images, 5 or 10 s, 16:9/9:16/1:1, std/pro.
  - `POST /omni-video/kling-4.0` — Kling 4.0 Omni, up to 10 images, combined images + videos + Elements + voices ≤ 15, duration up to 30 s, 720p/1080p/4K, aspect ratios 21:9, 16:9, 9:16, 1:1, 4:3, 3:4, adaptive.
  - `POST /image-to-video/kling-4.0` — up to 10 images (first/middle/last frame), 720p/1080p/4K, max 30 s.
  - `POST /v1/videos/omni-video` — models `kling-video-o1`, `kling-v3-omni`.
- Published USD list prices (from Kling pricing page; re-verify): Kling 4.5 Preview 480p $0.049/s, 1080p $0.197/s; Kling 4.0 720p $0.157/s, 1080p $0.235/s, 4K $0.549/s without input video; Kling 3.0 720p $0.084/s without audio and $0.126/s with audio, 1080p $0.112/s and $0.168/s, 4K $0.42/s; Kling 2.6 720p $0.042/s, 1080p $0.07/s without audio and $0.14/s with audio.

### 7.4 Decision (2026-12-17)

**v1 connects to Higgsfield only.** HappyWan and Kling AI are not integrated in v1.

- Higgsfield is the single `VideoGenerator` adapter. The interface stays provider-agnostic so another provider can be added later without touching business logic.
- **No API key yet.** The adapter is implemented against the documented API and tested with a mock HTTP server; it returns `ErrNotConfigured` when credentials are absent. No live provider call is made until `HF_API_KEY_ID` / `HF_API_KEY_SECRET` are provisioned.
- Candidate R2V endpoints (verified from docs on 2026-12-17):
  - `POST /wan/v2.7/reference-to-video` — 2–10 s, 720p/1080p, 16:9 or 9:16, image+video references ≤ 5.
  - `POST /alibaba/wan-3.0/reference-to-video` — 2–30 s, 480p/720p/1080p, aspect ratios 16:9, 4:3, 1:1, 3:4, 9:16, adaptive; `image_urls` ≤ 10, `video_urls` ≤ 5, `audio_urls` ≤ 5, `generate_audio` default true.
  - `POST /bytedance/seedance-2.5/reference-to-video` — 4–30 s, up to 30 images.
  - `POST /kling-video/omni/image-reference` — 3–10 s, 16:9/9:16/1:1.
  - `POST /kling-video/o3/image-reference` — 3–15 s, 16:9/9:16/1:1.
- Shared lifecycle: submit returns `request_id`, `status_url`, `cancel_url`; poll `status_url` or use webhooks. Statuses: `queued`, `in_progress`, `completed`, `failed`, `nsfw`, `canceled`. `Idempotency-Key` header is supported on generation submissions.
- Auth: `Authorization: Key ${HF_API_KEY_ID}:${HF_API_KEY_SECRET}` (server-side only).
- Billing: pay-as-you-go balance; `failed` and `nsfw` requests are not charged; canceled queued requests are refunded. Output files are retained 7 days by default.
- Estimate: `POST https://api.higgsfield.ai/estimate/{model}` returns `{"usd": "..."}` for the authenticated account.
- Default model for v1: `alibaba/happy-wan/reference-to-video` (2–45 s, 480p/720p/1080p, 9:16, native audio). The App exposes 480p and 720p only.

Do not hardcode any provider price from this section. Use the provider's live estimate or a versioned pricing configuration.

## 8. Wallet and payments

### Wallet rules
- Currency THB, integer satang only (฿100 = 10,000 satang).
- Minimum top-up ฿100; custom amounts subject to gateway limits.
- No expiry is the intended product rule.
- No credit/token packs, subscriptions or per-generation card charge.
- Pending payments are not spendable.
- Show transaction ledger and generation receipts.
- Client cannot write wallet balance or ledger.

### Payment methods
Initial candidates: PromptPay QR and credit/debit card through a Thai-compatible gateway such as Opn/Omise. Verify merchant eligibility, supported methods, current fee/VAT, webhook signatures, refunds and disputes. Do not hardcode previously researched fee percentages.

### Reserve / capture / release
1. User confirms estimate.
2. Backend validates wallet and atomically reserves funds in a Firestore transaction.
3. Create generation run with idempotency key.
4. On verified provider completion, calculate actual billable usage using configured pricing.
5. Capture actual amount from reservation and release unused remainder.
6. On failure, release reservation and refund only according to verified provider charges and the disclosed policy.
7. Uncertain provider billing enters reconciliation_required; do not charge an unverified amount.

Ledger is append-only. Each top-up, reserve, capture, release, refund and adjustment has unique reference/idempotency key. Cached available/reserved balances must reconcile to ledger. No floating-point currency math.

## 9. Cost Engine

Central server-side Cost Engine estimates and reconciles:
- provider/model, resolution and output seconds per scene;
- native audio generation where the provider bills for it;
- retries;
- assembly, storage and egress where billable;
- gateway fee allocation policy;
- operating buffer/markup.

**No FX conversion in v1.** Provider prices are quoted in USD and the wallet is THB. v1 does not fetch or apply an exchange rate: the THB price per output second is configured directly in the versioned pricing config (a THB-per-second rate that already includes any buffer/markup). FX conversion is deferred until a later version.

Version 1 has **no image-generation cost line** because no image-generation API is called. LLM/product-lookup cost is an operating cost unless a separate product decision says otherwise.

Show an itemized estimate and estimate timestamp. Final charge uses verified actual usage. Do not hardcode provider prices; use versioned pricing configuration or the provider's live estimate.

## 10. Proposed architecture

### Client
React + TypeScript + Vite is the primary v1 Web client. The Chrome Extension
provides the Shopee extraction bridge. Responsive browser layouts support
desktop and mobile browsers. Flutter + Material 3 remains a later Android
port and is not part of the current Web-first milestone.

### Backend
Go API (orchestration: LLM, video provider, business logic) deployed outside
Cloudflare (Cloud Run, VPS or local dev); Cloudflare Workers + D1 as the data
layer (Shopee feed lookup, wallet, plans, generation runs) via the Worker
state API (`STATE_API_URL` + `STATE_TOKEN`). Firebase Auth; Cloud Storage;
Cloud Tasks or scheduled serverless functions only when needed. Avoid an
always-on VPS/worker for MVP.

### Provider secrets (2026-12-23)

Provider API keys (`LLM_API_KEY`, `HF_API_KEY_ID`, `HF_API_KEY_SECRET`) are
stored as **Wrangler secrets on Cloudflare** (no GCP Secret Manager cost) and
served to the Go API by the Worker endpoint `GET /provider-config`
(authenticated with the same `X-State-Token` as the state API; values are
never logged). The Go API fetches them once at startup
(`statestore.FetchProviderConfig`); plain env vars still take precedence so
local dev works without the Worker. Configure with
`npx wrangler secret put LLM_API_KEY` (etc.) in `worker/`.

### Shopee product data source (POC-verified)

Shopee product pages and public PDP endpoints block generic server-side
fetching. The POC on 2026-12-17 confirmed:

- `s.shopee.co.th` short links do not redirect via HTTP; the real product URL
  is embedded in an inline script (`httpUrl`) and can be extracted with a
  regex. The resolved URL contains `shopid` and `itemid` in its path.
- The public PDP endpoint `GET /api/v4/pdp/get_pc?item_id=...&shop_id=...`
  returns full product JSON when called with browser-like headers
  (`x-api-source: pc`, `af-ac-enc-dat: null`, browser UA, `Referer`).
- Go's default HTTP client is blocked outright (HTTP 403, error 90309999)
  because of its TLS fingerprint.
- After several calls, Shopee returns anti-bot error 90309999 persistently,
  even after multi-minute waits. The endpoint requires a real anti-fraud
  token that a browser generates with JavaScript.

**Conclusion (2026-12-17): direct server-side scraping is not reliable.**
Version 1 used the Shopee Product Feed as the primary product source.

**Update (2026-12-19): client-side anonymous extraction works.** A second POC
on a real Android device (RMX5106, Android 17) proved that the Flutter client
can fetch the product page directly, anonymously, with no login:

- A plain `GET` of the canonical PDP URL
  (`https://shopee.co.th/product/{shopid}/{itemid}`) with a mobile
  `User-Agent` and standard `Accept` / `Accept-Language` headers returns
  HTTP 200 with the full SSR HTML (~700 KB).
- The HTML contains `og:title`, `og:image`, `og:description` and product
  image hashes inside `srcSet` attributes. Base hashes are recovered by
  stripping `@resize_*` suffixes. Image files download directly from
  `down-th.img.susercontent.com` (verified: real 800x800 JPEGs).
- The short-link page is a JS-only interstitial: its `httpUrl` target is not
  fetchable directly. The client must parse `shopid`/`itemid` from the
  short-link HTML and then build the canonical PDP URL itself.
- Anti-bot triggers only on suspicious headers (e.g. a fake
  `X-API-SOURCE`); a plain browser-like request passes.
- Limitation: price is not present in the SSR HTML (Shopee loads it via a
  client-side API call afterwards).

**Current Web-first architecture:**

1. User pastes a Shopee URL, including a `s.shopee.co.th` short link.
2. The Web client (`shopeeClientExtractor.ts`) and Chrome Extension bridge
   resolve the short link, build the canonical PDP URL, fetch it anonymously
   and parse `og:title` / `og:image` / `og:description` plus image hashes.
3. The user reviews the extracted product (title, image grid) and selects
   which images to use as R2V reference inputs (SPEC §5). The user may also
   add extra images: a public image URL from another site, or a local file
   uploaded straight to Higgsfield storage via a presigned URL
   (`POST /v1/uploads/image` → client PUTs the file → the returned
   `publicUrl` is used like any other image URL). The server never stores
   uploaded images.
4. The selected images are sent to the backend as `productImages` on
   `POST /v1/projects/{id}/creative-preview`; the LLM sees up to 3 of them
   (`maxProductImages`) to ground the creative plan in the real product.
5. The same images become `product_image` references for Higgsfield R2V at
   generation time.

The D1 feed remains available as a fallback and as a source of price data
that the SSR HTML does not contain. The server-side Worker lookup
(`worker/`) and the Go `ShopeeExtractor` stay in place for that purpose.
The feed is only a partial product snapshot: it contains only the item IDs
present in the imported CSV files, not every Shopee item ID. A missing D1 row
does not mean that the product does not exist.

The D1 table is populated from Shopee `Product Feed All Global Category` CSV
snapshots. The import process keeps only fields required for Creative Preview:

- `shopid`, `itemid`;
- `title`, `description`;
- `sale_price`, `price`, `discount_percentage`, `item_rating`;
- `global_brand`, `global_category1`;
- `model_names`, `model_prices`;
- `image_link` and additional image-link fields;
- `product_link`.

The default import keeps the first 500 description characters and the first 5
product images. A payload flag records when either value was truncated. The
full CSV is never returned to the client.

Each feed import is a full snapshot replacement. Old product rows are deleted
before the new snapshot is inserted. The import is an administrative
batch process; it is not performed by the Web client and is not a request-time
operation.

Product facts must retain their source (`shopee_product_feed`) and feed snapshot
metadata where available. The product feed is a partial snapshot, not a
guarantee of current live inventory, price or availability, and it does not
cover every Shopee item ID. If a lookup returns no row, the backend shows a
clear extraction failure and does not invent product facts.

The short-link resolver and D1 query remain server-side. The Go backend may
call the Worker lookup endpoint, or use another server-side D1 access method.
The Web client may display an image URL from `cf.shopee.co.th`, but it must not
perform the Shopee short-link redirect or query D1 directly.

**Fallback options if the feed misses a product** (in priority order):

1. Client-side anonymous PDP extraction (2026-12-19 POC) — now the primary
   path for title + images; see the update above.
2. Shopee OpenPlatform / Affiliate API — not available for this project
   because it does not have Shopee API permission. Do not use it as a
   production dependency or assume that access will be granted.
3. Headless browser with a real browser fingerprint — heavier and fragile;
   use only as a last resort.
4. No scraping fallback in v1. If all paths fail, show a clear no-result
   error and do not fabricate product facts.

The POC spike code lives in
`backend/internal/adapter/product/shopee.go` and `backend/cmd/poc`. It
resolves short links and can call the PDP endpoint, but it is a spike only
and must not be used in production. The production client-side extractor
lives in `app/lib/features/product_input/data/shopee_client_extractor.dart`
with tests in `app/test/unit/shopee_client_extractor_test.dart`.

### Provider interfaces
ProductExtractor, CreativeLLM, VideoGenerator (explicit R2V capability), PaymentGateway. v1 has no ExchangeRateSource (no FX conversion).

Keep secrets server-side using managed secret storage. Never embed provider/payment secrets in the Web client. Keep business logic independent of provider adapters.

## 11. Core data model

Suggested collections/entities:
- users
- wallets (cached balance; server-write only)
- wallet_transactions (append-only ledger)
- payment_intents (gateway reference, amount, status, webhook verification)
- projects (owner, product URL, product facts, status)
- creative_plans (schema version, active revision, approval)
- creative_components (component ID, version, content, status)
- character_assets (uploaded face photos only; owner, consent record, status, version)
- face_consents (user, character asset, consent text version, timestamp, provider-sharing acknowledgement)
- generation_runs (approved plan revision, estimate, reservation, status)
- generation_scenes (scene ID, provider job ID, status, output URI, duration, actual cost)
- provider_pricing (rules, currency, effective dates, version)
- usage_receipts (estimate, actual cost, ledger references, pricing version)

Include ownership, timestamps and schema versions as appropriate. Firestore rules must prevent clients from changing financial records or privileged workflow state.

## 12. Logical API surface

These are proposed application routes, not third-party provider endpoints:
- POST /v1/projects
- POST /v1/projects/{id}/creative-preview
- GET /v1/projects/{id}/creative-plans/{revision}
- PATCH /v1/projects/{id}/creative-components/{componentId}
- POST /v1/projects/{id}/confirm-and-generate
- GET /v1/generation-runs/{id}
- POST /v1/generation-runs/{id}/scenes/{sceneId}/retry
- GET /v1/characters
- POST /v1/characters
- DELETE /v1/characters/{id}
- GET /v1/wallet
- GET /v1/wallet/transactions
- POST /v1/wallet/topups
- POST /v1/payments/webhooks/{provider}

Define typed request/response schemas, auth, ownership and idempotency before implementation. `confirm-and-generate` validates the displayed estimate, atomically reserves funds and creates the generation run; there is no separate approve endpoint.

## 13. Screens

Primary creation flow:
- Product Input (default entry screen; includes optional character-face selection/upload/reuse)
- Creative Preview (includes creative idea, storyboard, planned reference inputs, and the itemized cost estimate card at the bottom)
- Generation Progress
- Video Result

Secondary screens:
- Projects
- Wallet / Top-up / Transaction History
- Character Library (uploaded Character assets only)

Do not add Home/Dashboard, Product Analysis, a separate References screen, or a separate Generation Confirmation screen to the MVP flow. See [UI_DESIGN.md](UI_DESIGN.md).

## 14. Security and reliability

- Verify Firebase ID tokens on protected API calls.
- Authorize every project/asset by owner.
- Verify webhook signatures and idempotency.
- Server-only wallet operations; append-only ledger.
- Integer satang; no floating point for money.
- Rate-limit expensive generation and prevent duplicate submissions.
- Validate upload size/type/ownership.
- Protect product-URL fetching against SSRF: allow only HTTPS, restrict to supported domains, block private IP ranges, limit response size/time and use a controlled egress path.
- Treat product-feed fields and scraped product-page content as untrusted data;
  do not let page or feed text override system/developer instructions
  (prompt-injection defense).
- Do not log secrets.
- Provide deletion/export flows for user data and Character assets.
- Monitor provider latency, errors, retries, cost variance and stuck reservations.
- Reconcile pending jobs/reservations with scheduled serverless tasks.

## 15. Acceptance criteria

- Product URL workflow works for `shopee.co.th` and `s.shopee.co.th`;
  unsupported domains (including `thaimart.com` in v1) are rejected with a clear message.
- Extraction or feed lookup failure shows a clear error and does not fabricate
  product facts; v1 has no manual product-entry fallback.
- A Shopee short link resolves to `shopid`/`itemid` server-side and is looked up
  in D1; the client does not query D1 or scrape the Shopee PDP endpoint.
- D1 product payloads contain only selected Creative Preview fields, capped
  description/images where configured.
- Product facts are distinguished from AI suggestions/unknowns.
- Complete Creative Preview is shown before any video API request.
- No image-generation API is called in v1; Creative Preview contains no generated images.
- Editing one component preserves all other component versions.
- User explicitly confirms through the single CTA “ยืนยันและเริ่ม Generate”; approval and price confirmation happen together.
- R2V uses available reference inputs; no silent T2V fallback.
- Scenes are independent; retrying one failed scene does not regenerate successful scenes.
- Cost estimate and breakdown appear before confirmation; no image-generation line items.
- Minimum top-up ฿100; wallet uses integer satang.
- Client cannot alter wallet balance.
- Duplicate webhooks/submissions cannot double-credit or double-charge.
- Reservations are captured/released and reconciled correctly.
- Uploaded face requires explicit face consent; only Character assets are stored in the asset library.
- No analytics, retention measurement or conversion measurement is implemented in v1.
- Tests cover concurrency, idempotency, component isolation, provider failure,
  pricing and product lookup/extraction.

## 16. MVP exclusions

Do not build in v1:
- image generation or generated reference assets;
- manual product-entry/upload fallback;
- product-link, caption/description package, affiliate-link handling or export/share package;
- analytics, retention measurement, conversion measurement or performance feedback loop;
- moderation, claims-review or compliance workflows beyond face consent;
- Scene, Style, Props or Product asset library;
- creator marketplace, complex timeline editor, guaranteed conversion prediction, auto-publishing, user-supplied provider keys, token packs or subscriptions.

Keep architecture extensible without implementing these prematurely.

## 17. Simplified creation UX — mandatory

- Product Input is the default entry screen; there is no Home/Dashboard.
- Product Input accepts `shopee.co.th` and `s.shopee.co.th` URLs, optional
  brief and optional character identity input. Video format is fixed to 9:16.
  Default is AI-designed face/character. Other choices are upload authorized
  face photo with face consent or reuse a saved Character.
- Product Input proceeds directly to Creative Preview; no Product Analysis screen.
- Product lookup/analysis is an internal step and relevant facts/uncertainties
  are surfaced inside Creative Preview.
- Creative Preview is an idea/plan: concept, audience, character, visual direction, hook/script, storyboard, audio direction and rationale. It contains no generated images.
- Creative Preview shows planned reference inputs: verified product images when
  available, uploaded Character photo when provided, and text descriptions
  for scene/style/props.
- The cost estimate is the final card at the bottom of Creative Preview, after the creative plan, storyboard and planned reference inputs.
- The primary action on Creative Preview is exactly “ยืนยันและเริ่ม Generate”.
- No billable image-generation API may run in v1. R2V video generation starts only after the user confirms the displayed total and the backend reserves funds.
- Wallet, Projects and Character Library remain accessible as secondary navigation destinations.

## 18. Open questions and risks

- **Shopee product lookup:** The primary Shopee source is client-side
  anonymous PDP extraction: the Web client/Chrome Extension fetches the
  canonical product page with a browser UA and
  standard headers, parses `og:title` / `og:image` / `og:description` and
  image hashes, and sends the user-selected images to the backend as
  `productImages`. The D1 Product Feed remains a fallback and the source of
  price data (price is not present in the SSR HTML). Feed snapshots may be
  stale, incomplete or omit a product because the D1 CSV contains only a
  subset of Shopee item IDs; keep a clear no-result error and do not
  fabricate data. This project does not have permission to use Shopee
  OpenPlatform / Affiliate API, so API access is not a supported fallback.
  Server-side direct PDP scraping is still blocked by anti-bot
  (error 90309999) and Go TLS fingerprinting.
- **Thaimart product extraction (out of scope for v1):** Spike on 2026-12-17
  showed `app.thaimart.com/p/{code}` is an app-launcher page (no product data),
  and `thaimart.com/p/{code}` redirects (307) to a Next.js storefront page
  whose product JSON is embedded in the RSC flight payload. Extraction is
  technically possible but fragile (depends on internal Next.js payload
  format) and not needed for the first vertical slice. Thaimart is removed
  from v1 scope; revisit later with a dedicated adapter if needed.
- **Provider selection:** confirm exact R2V model, duration limits, reference-image limits, Thai audio support and actual cost.
- **Scene duration:** storyboard scene durations must fit the selected provider/model. Do not assume 5-second scenes are supported.
- **Pricing:** provider prices change; use versioned pricing and live estimates where available. v1 does not convert FX — THB per-second rates are configured directly.
- **CreativeLLM:** v1 uses an OpenAI-compatible chat completions adapter (`backend/internal/adapter/llm/openai_compat.go`) pointed at Deploy.com (`https://api.deploy.com/api/v1`, models `deepseek-ai/deepseek-v4.1-flash-1214` or `zai-org/glm-5.3-flash`; see `contracts/provider/deploy.md`). Env: `LLM_API_KEY`, `LLM_BASE_URL`, `LLM_MODEL`, `LLM_JSON_MODE`. No API key yet; the adapter is implemented against the documented API and tested with a mock HTTP server, and returns `ErrNotConfigured` when `LLM_API_KEY` is absent. Secrets are stored as Wrangler secrets on Cloudflare and fetched by the Go API at startup via `GET /provider-config` (see "Provider secrets" under §10).
- **Prototype:** `prototype/index.html` is an illustrative UX/UI example, not a production app. Its mock data, prices and interactions are not acceptance criteria.

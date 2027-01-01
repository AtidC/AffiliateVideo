# Higgsfield provider notes (v1 — only video provider)

Verified from https://docs.higgsfield.ai/docs on 2026-12-25.

## Auth
- `Authorization: Key ${HF_API_KEY_ID}:${HF_API_KEY_SECRET}` (server-side only)
- Console: https://console.higgsfield.ai

## Base URL
- `https://api.higgsfield.ai`

## R2V endpoints
| Endpoint | Duration | Resolution | Aspect | References |
|---|---|---|---|---|
| `POST /wan/v2.7/reference-to-video` | 2–10 s | 720p/1080p | 16:9, 9:16 | image+video ≤ 5 |
| `POST /alibaba/wan-3.0/reference-to-video` | 2–30 s | 480p/720p/1080p | 16:9, 4:3, 1:1, 3:4, 9:16, adaptive | image_urls ≤ 10, video_urls ≤ 5, audio_urls ≤ 5 |
| `POST /alibaba/happy-wan/reference-to-video` | 2–45 s | 480p/720p/1080p | auto, 21:9, 16:9, 4:3, 1:1, 3:4, 9:16 | image_urls ≤ 50, video_urls ≤ 10, audio_urls ≤ 10 |
| `POST /bytedance/seedance-2.5/reference-to-video` | 4–30 s | 480p/720p/1080p | 16:9, 4:3, 1:1, 3:4, 9:16, 21:9 | up to 30 images |
| `POST /kling-video/omni/image-reference` | 3–10 s | — | 16:9, 9:16, 1:1 | image_urls |
| `POST /kling-video/o3/image-reference` | 3–15 s | — | 16:9, 9:16, 1:1 | image_urls |

Default v1 model: `alibaba/happy-wan/reference-to-video`.

Official references:
- Higgsfield Happy Wan R2V API: https://docs.higgsfield.ai/docs/models/happy-wan/reference-to-video
- Alibaba Cloud Model Studio Prompt Guide: https://www.alibabacloud.com/help/en/model-studio/happywan-video-generation-prompt-guide

**App-level `image_urls` quota (enforced by Web + Go Backend):**
- API maximum: `50` `image_urls` per request.
- **Product Reference Images:** mandatory **min `1`**, **max `49`** in adapter (`1–10` in app UI).
- **Character Sheet Reference Image:** **`0–5`**.
- Total submitted `image_urls`: **`1–50`**.
- **Audio quota:** `voice_audio ≤ 7`, total `audio_urls ≤ 10`.

## Request body (Happy Wan R2V)
```json
{
  "prompt": "...",
  "image_urls": ["https://..."],
  "duration": 5,
  "resolution": "720p",
  "aspect_ratio": "9:16",
  "generate_audio": true
}
```
Header `Idempotency-Key` is supported on generation submissions.
The App exposes only 480p and 720p and fixes aspect ratio to 9:16.

## Lifecycle
- Submit → `{status, request_id, status_url, cancel_url}`
- Poll `GET /requests/{request_id}/status` (or webhooks)
- Statuses: `queued`, `in_progress`, `completed`, `failed`, `nsfw`, `canceled`
- Completed video: `{"video": {"url": "..."}}`
- Output retained 7 days by default; download to own storage.

## Billing
- Pay-as-you-go balance; `failed` and `nsfw` not charged; canceled queued requests refunded.
- Estimate: `POST /estimate/{model}` with same body → `{"usd": "0.094"}`.

## File uploads (verified 2026-12-23)

For input media that is not already a public URL, Higgsfield issues presigned
upload URLs (`POST /files/generate-upload-url` with `{"content_type":...}` →
`{public_url, upload_url, upload_headers}`; upload URL expires after 1 hour).
The client PUTs the raw file to `upload_url` with the returned headers
(without Higgsfield credentials), then passes `public_url` as the model input
(`image_urls` etc.). Supported image types: `image/jpeg`, `image/jpg`,
`image/png`, `image/webp`, `image/gif`. Uploads are tagged
`retention=temporary`; see the data-retention docs for deletion behavior.

Adapter: `video.Uploader` interface + `HiggsfieldGenerator.CreateUploadURL`
(`backend/internal/adapter/video/higgsfield_upload.go`); backend endpoint
`POST /v1/uploads/image` returns the presigned URLs so the client uploads
directly to provider storage — the server never stores the image.

## Status in this repo
- Adapter: `backend/internal/adapter/video/higgsfield.go` (+ `higgsfield_upload.go` for presigned uploads)
- Image adapter: `backend/internal/adapter/image/higgsfield.go` (Storyboard Shot Grid)
- No API key provisioned yet → returns `ErrNotConfigured`; tested with mock HTTP server.

## Storyboard Shot Grid Image Generation (Muse Image 2.0)

Used solely to generate a single multi-panel Storyboard Shot Grid keyframe image from `LLM_CREATIVE`'s `shots[]` to serve as `@Image1` for Happy Wan R2V (locking character face, hair, and real body proportions instead of borrowing body shape from store-model product images).

### Configuration
- Default model: `meta/muse-image-2.0/edit` (configurable via `HF_IMAGE_MODEL` in env / Worker `/provider-config`)
- Default resolution: `"2k"` (configurable via `HF_IMAGE_RESOLUTION`)
- Enable toggle: `HF_IMAGE_ENABLED` (default enabled whenever `HF_API_KEY_ID` + `HF_API_KEY_SECRET` are configured)

### Submit
- `POST https://api.higgsfield.ai/{model}`
- Headers:
  - `Authorization: Key ${HF_API_KEY_ID}:${HF_API_KEY_SECRET}`
  - `Content-Type: application/json`
- Body (flat JSON):
```json
{
  "prompt": "...",
  "image_urls": ["https://..."],
  "resolution": "2k",
  "aspect_ratio": "9:16"
}
```
  - Up to `10` reference URLs in `image_urls` (character image slots reserved first, then product images).
  - If `HF_IMAGE_MODEL` points to an `image-to-image` model (e.g. single-image endpoint), the adapter sends singular `"image_url": image_urls[0]` instead of `"image_urls"`.
  - If `HF_IMAGE_MODEL` points to a `text-to-image` model, reference image fields are omitted.

### Poll & Lifecycle
- `GET https://api.higgsfield.ai/requests/{request_id}/status`
- Statuses: `queued`, `in_progress`, `completed`, `failed`, `nsfw`, `canceled`
- Completed image URL extracted defensively from `images[0].url`, `payload.images[0].url`, `image.url`, or `payload.image.url`.
- If `status == "completed"` without a usable image URL, treat as `failed`.

# Higgsfield provider notes (v1 — only video provider)

Verified from https://docs.higgsfield.ai/docs on 2026-12-17.

## Auth
- `Authorization: Key ${HF_API_KEY_ID}:${HF_API_KEY_SECRET}` (server-side only)
- Console: https://console.higgsfield.ai

## Base URL
- `https://api.higgsfield.ai`

## R2V endpoints (candidates)
| Endpoint | Duration | Resolution | Aspect | References |
|---|---|---|---|---|
| `POST /wan/v2.7/reference-to-video` | 2–10 s | 720p/1080p | 16:9, 9:16 | image+video ≤ 5 |
| `POST /alibaba/wan-3.0/reference-to-video` | 2–30 s | 480p/720p/1080p | 16:9, 4:3, 1:1, 3:4, 9:16, adaptive | image_urls ≤ 10, video_urls ≤ 5, audio_urls ≤ 5 |
| `POST /bytedance/seedance-2.5/reference-to-video` | 4–30 s | 480p/720p/1080p | 16:9, 4:3, 1:1, 3:4, 9:16, 21:9 | up to 30 images |
| `POST /kling-video/omni/image-reference` | 3–10 s | — | 16:9, 9:16, 1:1 | image_urls |
| `POST /kling-video/o3/image-reference` | 3–15 s | — | 16:9, 9:16, 1:1 | image_urls |

Default v1 model: `alibaba/wan-3.0/reference-to-video`.

## Request body (Wan 3.0 R2V)
```json
{
  "prompt": "...",
  "image_urls": ["https://..."],
  "duration": 5,
  "resolution": "1080p",
  "aspect_ratio": "9:16",
  "generate_audio": true
}
```
Header `Idempotency-Key` is supported on generation submissions.

## Lifecycle
- Submit → `{status, request_id, status_url, cancel_url}`
- Poll `GET /requests/{request_id}/status` (or webhooks)
- Statuses: `queued`, `in_progress`, `completed`, `failed`, `nsfw`, `canceled`
- Completed video: `{"video": {"url": "..."}}`
- Output retained 7 days by default; download to own storage.

## Billing
- Pay-as-you-go balance; `failed` and `nsfw` not charged; canceled queued requests refunded.
- Estimate: `POST /estimate/{model}` with same body → `{"usd": "0.094"}`.

## Status in this repo
- Adapter: `backend/internal/adapter/video/higgsfield.go`
- No API key provisioned yet → returns `ErrNotConfigured`; tested with mock HTTP server.

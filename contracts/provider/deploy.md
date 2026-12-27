# Deploy.com provider notes (v1 — CreativeLLM)

Verified from https://docs.deploy.com on 2026-12-18.

## Auth
- `Authorization: Bearer ${LLM_API_KEY}` (server-side only)
- Keys: https://portal.deploy.com/?api_keys=1 (Secret Key, shown once at creation)

## Base URL (region-dependent)
- Closest: `https://api.deploy.com/api/v1`
- SF: `https://api-sf1.deploy.com/api/v1`
- VA: `https://api-va1.deploy.com/api/v1`
- Outside US (lower latency): `https://api-cdn.deploy.com/api/v1`

## Endpoint
- `POST {base}/chat/completions` (OpenAI-compatible; use the OpenAI SDK or plain HTTP)

## Models (verified 2026-12-18)
| Model | Key | Context | Input | Pricing (in/out per 1M) |
|---|---|---|---|---|
| DeepSeek-V4.1-Flash-1214 | `deepseek-ai/deepseek-v4.1-flash-1214` | 1M | text, image | $0.10 / $0.35 |
| DeepSeek-V4.1-Flash-1017 | `deepseek-ai/deepseek-v4.1-flash-1017` | 1M | text, image | $0.10 / $0.35 |
| Z.AI GLM-5.3-Flash | `zai-org/glm-5.3-flash` | 1M | text, image, video | $0.05 / $0.17 |

## Request parameters (documented)
`model`, `messages`, `stream` (default false), `max_completion_tokens`, `temperature` (default 1),
`top_p`, `top_k`, `reasoning_effort` (`none|low|high|max`; GLM supports `low|high|max`, default `max`),
`n` (only 1), `presence_penalty`, `frequency_penalty`, `logprobs`, `max_thinking_tokens`,
`cache_preference` (DeepSeek only, default 8).

## Looping / runaway reasoning mitigation (2026-12-18; streaming update 2026-12-26)
Reasoning models can spend excessive thinking tokens (billed as output) and appear to "loop".
Adapter controls (env → `cmd/api`):
- `LLM_STREAM` → `stream` (default `true`; Backend consumes SSE and returns the complete response to
  Frontend unchanged. Set `LLM_STREAM=false` to fall back to non-streaming JSON).
- `LLM_IDLE_TIMEOUT_SECONDS` → per-chunk SSE idle timeout (default `45s`; resets on every SSE line
  received).
- `LLM_TIMEOUT_SECONDS` → overall request hard ceiling (default `180s`; enforced via request context,
  NOT `http.Client.Timeout`).
- `LLM_REASONING_EFFORT` → `reasoning_effort` (`none` disables thinking; `low` is the cheapest
  thinking mode; GLM minimum is `low`, DeepSeek supports `none`).
- `LLM_MAX_COMPLETION_TOKENS` → `max_completion_tokens` hard cap on output (e.g. `4000`).
- `LLM_MAX_THINKING_TOKENS` → `max_thinking_tokens` cap on thinking tokens (e.g. `2048`; `0` = omit).
- A runaway/stalled request fails cleanly with an explicit idle-timeout or total-timeout error and is
  not retried automatically.

Recommended starting point for DeepSeek V4.1 Flash creative plans:
- `LLM_MODEL=deepseek-ai/deepseek-v4.1-flash-1214`
- `LLM_BASE_URL=https://api-cdn.deploy.com/api/v1` (lower latency outside US)
- `LLM_REASONING_EFFORT=low`
- `LLM_MAX_COMPLETION_TOKENS=4000`
- `LLM_MAX_THINKING_TOKENS=2048`
- `LLM_FREQUENCY_PENALTY=0.3`
- `LLM_PRESENCE_PENALTY=0.2`
- `LLM_STREAM=true`
- `LLM_TIMEOUT_SECONDS=180`
- `LLM_IDLE_TIMEOUT_SECONDS=45`

### Anti-repetition sampling (third-party serving risk)
Deploy.com serves quantized models with generic sampling defaults; repetition loops are a known
failure mode vs official DeepSeek serving. Adapter exposes (all optional, nil = omit):
- `LLM_FREQUENCY_PENALTY` → `frequency_penalty` (-2..2; e.g. `0.3`)
- `LLM_PRESENCE_PENALTY` → `presence_penalty` (-2..2; e.g. `0.2`)
- `LLM_TEMPERATURE` → `temperature` (0..2; lower = more deterministic)
Suggested anti-loop starting point: `LLM_FREQUENCY_PENALTY=0.3`, `LLM_PRESENCE_PENALTY=0.2`.
Note: JSON output mode + high penalties can degrade schema fidelity — tune gradually.

## JSON output mode — NOT documented
- The parameter tables do not list `response_format`. Structured output is not documented for Deploy.
- Adapter default: `JSONMode = true` sends `response_format: {"type":"json_object"}` (works with
  OpenAI-compatible providers that support it). If Deploy rejects the parameter (HTTP 400
  `Invalid payload`), set `LLM_JSON_MODE=false` — the system prompt already instructs JSON-only
  output and `parsePlan` tolerates code fences.
- `reasoning_content` (DeepSeek) / `reasoning` (GLM) appear in the response alongside `content`;
  the adapter reads `choices[0].message.content` only.

## Errors (documented shapes)
- OpenAI-style: `{"error":{"message":"..."}}`
- Deploy-style: `{"status_code":401,"message":"Invalid or expired token"}` (also 405 out-of-balance,
  400 `Invalid payload`, 429 `Too many requests`)
- Rate limit: 5 requests/second default.

## Vision input (verified 2026-12-18)
- Docs: media can be sent as a URL or Base64 data URI in a multimodal content array:
  `content: [{"type":"text","text":"..."},{"type":"image_url","image_url":{"url":"https://..."}}]`
- Both v1 models accept image input (`deepseek-ai/deepseek-v4.1-flash-1214`: text+image;
  `zai-org/glm-5.3-flash`: text+image+video).
- Image token cost is not documented; the usage response exposes
  `prompt_tokens_details.multimodal_tokens` — log it on the first real call to calibrate.
- Shopee CDN URLs (`https://cf.shopee.co.th/file/...`) are publicly fetchable (verified HTTP 200).
- Adapter behavior: `CreativeRequest.ProductImages` (URLs) → user message becomes a multimodal
  array; non-blank URLs capped at `maxProductImages = 3`; text-only request stays a plain string.

## Status in this repo
- Interface: `backend/internal/adapter/llm/client.go`
- Adapter: `backend/internal/adapter/llm/openai_compat.go` (generic OpenAI-compatible client)
- Env: `LLM_API_KEY`, `LLM_BASE_URL` (default Deploy closest), `LLM_MODEL` (default
  `deepseek-ai/deepseek-v4.1-flash-1214`), `LLM_JSON_MODE` (default true)
- No API key provisioned yet → returns `ErrNotConfigured`; tested with mock HTTP server.

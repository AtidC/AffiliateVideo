# DeepSeek provider notes (superseded by deploy.md)

> v1 now calls DeepSeek/GLM through Deploy.com — see `contracts/provider/deploy.md`.
> These notes remain for direct DeepSeek API access if the provider is switched back.

Verified from https://api-docs.deepseek.com on 2026-12-17.

## Auth
- `Authorization: Bearer ${DEEPSEEK_API_KEY}`
- Keys: https://platform.deepseek.com/api_keys

## Endpoint
- `POST https://api.deepseek.com/chat/completions` (OpenAI-compatible)
- Models: `deepseek-flash` (default v1), `deepseek-v4-pro`

## Request
```json
{
  "model": "deepseek-flash",
  "messages": [
    {"role": "system", "content": "..."},
    {"role": "user", "content": "..."}
  ],
  "response_format": {"type": "json_object"},
  "stream": false
}
```
- JSON output mode requires the prompt to instruct the model to produce JSON.
- `thinking` / `reasoning_effort` control thinking mode (default enabled when omitted).

## Response
- `choices[0].message.content` contains the JSON string.

## Status in this repo
- Superseded: v1 uses `backend/internal/adapter/llm/openai_compat.go` via Deploy.com (`contracts/provider/deploy.md`).

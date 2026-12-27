// Cloudflare Worker: provider-config endpoint for the Go backend.
//
// GET /provider-config
// Header: X-State-Token: <STATE_TOKEN> (required)
//
// Returns provider API keys stored as Wrangler secrets so the Go API can
// call LLM/video providers without GCP Secret Manager. Values are never
// logged; the endpoint requires the same token as the state API.
//
// Configure with:
//   npx wrangler secret put LLM_API_KEY
//   npx wrangler secret put HF_API_KEY_ID
//   npx wrangler secret put HF_API_KEY_SECRET

const JSON_HEADERS = { 'content-type': 'application/json; charset=utf-8' };

function json(status, body) {
  return new Response(JSON.stringify(body), { status, headers: JSON_HEADERS });
}

export function handleProviderConfig(request, env) {
  if (request.method !== 'GET') {
    return json(405, { error: { code: 'method_not_allowed', message: 'GET only' } });
  }
  const expected = env.STATE_TOKEN || '';
  if (!expected) {
    return json(503, { error: { code: 'not_configured', message: 'STATE_TOKEN not configured' } });
  }
  const provided = request.headers.get('X-State-Token') || '';
  if (provided !== expected) {
    return json(401, { error: { code: 'unauthorized', message: 'invalid state token' } });
  }
  return json(200, {
    llm: {
      apiKey: env.LLM_API_KEY || '',
      baseUrl: env.LLM_BASE_URL || '',
      model: env.LLM_MODEL || '',
      jsonMode: env.LLM_JSON_MODE || '',
      reasoningEffort: env.LLM_REASONING_EFFORT || '',
      maxCompletionTokens: env.LLM_MAX_COMPLETION_TOKENS || '',
      frequencyPenalty: env.LLM_FREQUENCY_PENALTY || '',
      presencePenalty: env.LLM_PRESENCE_PENALTY || '',
      temperature: env.LLM_TEMPERATURE || '',
      stream: env.LLM_STREAM || '',
      maxThinkingTokens: env.LLM_MAX_THINKING_TOKENS || '',
      timeoutSeconds: env.LLM_TIMEOUT_SECONDS || '',
      idleTimeoutSeconds: env.LLM_IDLE_TIMEOUT_SECONDS || '',
    },
    higgsfield: {
      keyId: env.HF_API_KEY_ID || '',
      keySecret: env.HF_API_KEY_SECRET || '',
    },
  });
}

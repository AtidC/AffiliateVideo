// Cloudflare Worker: app-state API over D1 for the Go backend.
// The Go backend performs all wallet/plan/run/project/character reads and
// writes through these endpoints; Web clients never touch D1.
//
// Auth: X-State-Token header must match env.STATE_TOKEN (required).
//
// Endpoints (all JSON):
//   GET  /state/...                -> app state API (see src/state.js)
//   GET  /provider-config          -> provider secrets for the Go API startup
//   GET  /healthz                  -> health check

import { handleState } from './state.js';
import { handleProviderConfig } from './provider_config.js';

const JSON_HEADERS = { 'content-type': 'application/json; charset=utf-8' };

function json(status, body) {
  return new Response(JSON.stringify(body), { status, headers: JSON_HEADERS });
}

export default {
  async fetch(request, env) {
    const url = new URL(request.url);
    if (url.pathname.startsWith('/state/')) {
      return handleState(request, env);
    }
    if (url.pathname === '/provider-config') {
      return handleProviderConfig(request, env);
    }
    if (url.pathname === '/healthz') {
      return json(200, { status: 'ok' });
    }
    return json(404, { error: { code: 'not_found', message: 'unknown route' } });
  },
};

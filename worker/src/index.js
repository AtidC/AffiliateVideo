// Cloudflare Worker: server-side Shopee product lookup from D1.
// The Go backend calls this endpoint; Flutter never queries D1 directly.
//
// GET /lookup?shopid=123&itemid=456  (both) or ?itemid=456 (itemid only)
// Header: X-Lookup-Token: <LOOKUP_TOKEN> (when LOOKUP_TOKEN is configured)

const JSON_HEADERS = { 'content-type': 'application/json; charset=utf-8' };

function json(status, body) {
  return new Response(JSON.stringify(body), { status, headers: JSON_HEADERS });
}

function parseId(value) {
  if (value === null || value === undefined || value === '') return null;
  if (!/^\d+$/.test(value)) return null;
  const n = Number(value);
  if (!Number.isSafeInteger(n) || n <= 0) return null;
  return n;
}

export async function handleLookup(request, env) {
  if (request.method !== 'GET') {
    return json(405, { error: { code: 'method_not_allowed', message: 'GET only' } });
  }
  const expected = env.LOOKUP_TOKEN || '';
  if (expected) {
    const provided = request.headers.get('X-Lookup-Token') || '';
    if (provided !== expected) {
      return json(401, { error: { code: 'unauthorized', message: 'invalid lookup token' } });
    }
  }
  const url = new URL(request.url);
  const itemid = parseId(url.searchParams.get('itemid'));
  const shopidRaw = url.searchParams.get('shopid');
  const shopid = shopidRaw === null ? null : parseId(shopidRaw);
  if (itemid === null) {
    return json(400, { error: { code: 'invalid_request', message: 'itemid must be a positive integer' } });
  }
  if (shopidRaw !== null && shopid === null) {
    return json(400, { error: { code: 'invalid_request', message: 'shopid must be a positive integer' } });
  }

  let row;
  if (shopid !== null) {
    row = await env.DB.prepare(
      'SELECT shopid, itemid, payload_json FROM shopee_products WHERE shopid = ? AND itemid = ?'
    ).bind(shopid, itemid).first();
  } else {
    row = await env.DB.prepare(
      'SELECT shopid, itemid, payload_json FROM shopee_products WHERE itemid = ? LIMIT 1'
    ).bind(itemid).first();
  }
  if (!row) {
    return json(404, { error: { code: 'not_found', message: 'product not found in feed snapshot' } });
  }
  let payload;
  try {
    payload = JSON.parse(row.payload_json);
  } catch {
    return json(500, { error: { code: 'corrupt_payload', message: 'stored payload is not valid JSON' } });
  }
  return json(200, {
    source: 'shopee_product_feed',
    shopid: row.shopid,
    itemid: row.itemid,
    payload,
  });
}

import { handleState } from './state.js';
import { handleProviderConfig } from './provider_config.js';

export default {
  async fetch(request, env) {
    const url = new URL(request.url);
    if (url.pathname === '/lookup') {
      return handleLookup(request, env);
    }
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

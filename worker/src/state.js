// Cloudflare Worker: app-state API over D1 for the Go backend.
// The Go backend performs all wallet/plan/run reads and writes through these
// endpoints; Web clients never touch D1.
//
// Auth: X-State-Token header must match env.STATE_TOKEN (required).
//
// Endpoints (all JSON):
//   GET  /state/wallet?userId=...                 -> wallet row (404 if absent)
//   POST /state/wallet/topup                      {userId, amount, ref, key, description}
//   POST /state/wallet/reserve                    {userId, amount, ref, key, description}
//   POST /state/wallet/capture                    {userId, reserved, actual, ref, key, description}
//   POST /state/wallet/release                    {userId, amount, ref, key, description}
//   GET  /state/transactions?userId=...           -> ledger entries
//   GET  /state/plan?projectId=...&revision=0     -> plan (revision 0 = latest)
//   POST /state/plan                              {plan, components}
//   POST /state/plan/approve                      {projectId}
//   GET  /state/components?projectId=...          -> latest component per kind
//   GET  /state/component-history?projectId=...&kind=...
//   POST /state/run                               {run, scenes, request}
//   GET  /state/run?id=...                        -> {run, scenes}
//   POST /state/run/update                        {run, scenes}
//   GET  /state/run/by-key?key=...                -> run id or 404

//   GET  /state/pricing?provider=...&model=...    -> active pricing rates
//   POST /state/payment-intent                    {id, userId, amount, status, ...}
//   GET  /state/payment-intent?id=... | ?chargeId=... | ?key=...

function stateDB(env) {
  return env.STATE_DB;
}

const JSON_HEADERS = { 'content-type': 'application/json; charset=utf-8' };

function json(status, body) {
  return new Response(JSON.stringify(body), { status, headers: JSON_HEADERS });
}

function err(status, code, message) {
  return json(status, { error: { code, message } });
}

function checkAuth(request, env) {
  const expected = env.STATE_TOKEN || '';
  if (!expected) return 'state token not configured';
  const provided = request.headers.get('X-State-Token') || '';
  if (provided !== expected) return 'invalid state token';
  return null;
}

async function readBody(request) {
  try {
    return await request.json();
  } catch {
    return null;
  }
}

function isMissingColumnError(e) {
  const msg = String((e && e.message) || e).toLowerCase();
  return msg.includes('no such column') || msg.includes('has no column named');
}

function nowISO() {
  return new Date().toISOString();
}

// ---- wallet ----

async function getWallet(env, url) {
  const userId = url.searchParams.get('userId');
  if (!userId) return err(400, 'invalid_request', 'userId is required');
  const row = await stateDB(env).prepare(
    'SELECT user_id, available, reserved, updated_at FROM wallets WHERE user_id = ?'
  ).bind(userId).first();
  if (!row) return err(404, 'not_found', 'wallet not found');
  return json(200, {
    userId: row.user_id,
    available: row.available,
    reserved: row.reserved,
    updatedAt: row.updated_at,
  });
}

// Applies one ledger mutation atomically: insert the transaction (unique
// idempotency key) and update the wallet row in the same D1 batch.
// kind: topup | reserve | capture | release
// body: {userId, amount(signed for ledger), ref, key, description, wallet: {available, reserved}}
async function mutateWallet(env, body, kind) {
  if (!body || !body.userId || !Number.isInteger(body.amount) || !body.ref) {
    return err(400, 'invalid_request', 'userId, integer amount and ref are required');
  }
  const w = body.wallet || {};
  if (!Number.isInteger(w.available) || !Number.isInteger(w.reserved)) {
    return err(400, 'invalid_request', 'wallet.available and wallet.reserved integers are required');
  }
  if (w.available < 0 || w.reserved < 0) {
    return err(409, 'insufficient_funds', 'wallet balance would go negative');
  }
  const now = nowISO();
  const txId = body.txId || body.key || `${kind}:${body.ref}:${now}`;
  const stmts = [];
  stmts.push(stateDB(env).prepare(
    `INSERT INTO wallets (user_id, available, reserved, updated_at) VALUES (?, ?, ?, ?)
     ON CONFLICT(user_id) DO UPDATE SET available = excluded.available, reserved = excluded.reserved, updated_at = excluded.updated_at`
  ).bind(body.userId, w.available, w.reserved, now));
  stmts.push(stateDB(env).prepare(
    `INSERT INTO wallet_transactions (id, user_id, type, amount, reference_id, idempotency_key, description, created_at)
     VALUES (?, ?, ?, ?, ?, ?, ?, ?)`
  ).bind(txId, body.userId, kind, body.amount, body.ref, body.key || null, body.description || kind, now));
  try {
    await stateDB(env).batch(stmts);
  } catch (e) {
    const msg = String(e && e.message || e);
    if (msg.includes('idx_wallet_tx_idem') || msg.includes('UNIQUE')) {
      return err(409, 'duplicate_key', 'duplicate idempotency key');
    }
    return err(500, 'internal_error', msg);
  }
  return json(200, { userId: body.userId, available: w.available, reserved: w.reserved, updatedAt: now });
}

async function capture(env, body) {
  if (!body || !Number.isInteger(body.reserved) || !Number.isInteger(body.actual)) {
    return err(400, 'invalid_request', 'integer reserved and actual are required');
  }
  if (body.actual < 0 || body.actual > body.reserved) {
    return err(422, 'invalid_amount', 'actual must be within [0, reserved]');
  }
  return mutateWallet(env, body, 'capture');
}

async function transactions(env, url) {
  const userId = url.searchParams.get('userId');
  if (!userId) return err(400, 'invalid_request', 'userId is required');
  const limit = Math.min(parseInt(url.searchParams.get('limit') || '200', 10) || 200, 500);
  const rows = await stateDB(env).prepare(
    `SELECT id, user_id, type, amount, reference_id, idempotency_key, description, created_at
     FROM wallet_transactions WHERE user_id = ? ORDER BY created_at DESC, id DESC LIMIT ?`
  ).bind(userId, limit).all();
  const out = (rows.results || []).map((r) => ({
    id: r.id, userId: r.user_id, type: r.type, amount: r.amount,
    referenceId: r.reference_id, idempotencyKey: r.idempotency_key || '',
    description: r.description, createdAt: r.created_at,
  }));
  return json(200, { transactions: out });
}

// ---- creative plans ----

async function getPlan(env, url) {
  const projectId = url.searchParams.get('projectId');
  if (!projectId) return err(400, 'invalid_request', 'projectId is required');
  const rev = parseInt(url.searchParams.get('revision') || '0', 10) || 0;
  let row;
  if (rev > 0) {
    row = await stateDB(env).prepare(
      'SELECT plan_json FROM creative_plans WHERE project_id = ? AND revision = ?'
    ).bind(projectId, rev).first();
  } else {
    row = await stateDB(env).prepare(
      'SELECT plan_json FROM creative_plans WHERE project_id = ? ORDER BY revision DESC LIMIT 1'
    ).bind(projectId).first();
  }
  if (!row) return err(404, 'not_found', 'plan not found');
  return new Response(row.plan_json, { status: 200, headers: JSON_HEADERS });
}

async function putPlan(env, body) {
  if (!body || !body.plan || !body.plan.projectId || !body.plan.revision) {
    return err(400, 'invalid_request', 'plan with projectId and revision is required');
  }
  const plan = body.plan;
  const components = Array.isArray(body.components) ? body.components : [];
  const now = nowISO();
  const stmts = [stateDB(env).prepare(
    `INSERT INTO creative_plans (project_id, revision, plan_json, status, created_at)
     VALUES (?, ?, ?, ?, ?)
     ON CONFLICT(project_id, revision) DO UPDATE SET plan_json = excluded.plan_json, status = excluded.status`
  ).bind(plan.projectId, plan.revision, JSON.stringify(plan), plan.status || 'draft', plan.createdAt || now)];
  for (const c of components) {
    if (!c.kind || !Number.isInteger(c.version)) {
      return err(400, 'invalid_request', 'each component needs kind and integer version');
    }
    stmts.push(stateDB(env).prepare(
      `INSERT INTO creative_components (project_id, kind, version, content, updated_at)
       VALUES (?, ?, ?, ?, ?)
       ON CONFLICT(project_id, kind, version) DO UPDATE SET content = excluded.content, updated_at = excluded.updated_at`
    ).bind(plan.projectId, c.kind, c.version, c.content || '', c.updatedAt || now));
  }
  await stateDB(env).batch(stmts);
  return json(201, { ok: true });
}

async function approvePlan(env, body) {
  if (!body || !body.projectId) return err(400, 'invalid_request', 'projectId is required');
  const row = await stateDB(env).prepare(
    'SELECT revision, plan_json FROM creative_plans WHERE project_id = ? ORDER BY revision DESC LIMIT 1'
  ).bind(body.projectId).first();
  if (!row) return err(404, 'not_found', 'plan not found');
  const plan = JSON.parse(row.plan_json);
  if (plan.status !== 'approved') {
    plan.status = 'approved';
    await stateDB(env).prepare(
      'UPDATE creative_plans SET plan_json = ?, status = ? WHERE project_id = ? AND revision = ?'
    ).bind(JSON.stringify(plan), 'approved', body.projectId, row.revision).run();
  }
  return json(200, plan);
}

async function components(env, url) {
  const projectId = url.searchParams.get('projectId');
  if (!projectId) return err(400, 'invalid_request', 'projectId is required');
  const rows = await stateDB(env).prepare(
    `SELECT kind, version, content, updated_at FROM creative_components
     WHERE project_id = ? AND version = (SELECT MAX(version) FROM creative_components c2 WHERE c2.project_id = creative_components.project_id AND c2.kind = creative_components.kind)`
  ).bind(projectId).all();
  const out = (rows.results || []).map((r) => ({
    id: projectId + ':' + r.kind, projectId, kind: r.kind,
    version: r.version, content: r.content, updatedAt: r.updated_at,
  }));
  return json(200, { components: out });
}

async function componentHistory(env, url) {
  const projectId = url.searchParams.get('projectId');
  const kind = url.searchParams.get('kind');
  if (!projectId || !kind) return err(400, 'invalid_request', 'projectId and kind are required');
  const rows = await stateDB(env).prepare(
    `SELECT kind, version, content, updated_at FROM creative_components
     WHERE project_id = ? AND kind = ? ORDER BY version ASC`
  ).bind(projectId, kind).all();
  if (!rows.results || rows.results.length === 0) return err(404, 'not_found', 'component not found');
  const out = rows.results.map((r) => ({
    id: projectId + ':' + r.kind, projectId, kind: r.kind,
    version: r.version, content: r.content, updatedAt: r.updated_at,
  }));
  return json(200, { components: out });
}

// ---- generation runs ----

async function putRun(env, body) {
  if (!body || !body.run || !body.run.id) return err(400, 'invalid_request', 'run with id is required');
  const run = body.run;
  const scenes = Array.isArray(body.scenes) ? body.scenes : [];
  const now = nowISO();
  const stmts = [stateDB(env).prepare(
    `INSERT INTO generation_runs (id, project_id, owner_id, plan_revision, estimate, reserved, actual, status, idempotency_key, request_json, outstanding, reconciled, created_at, updated_at)
     VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
     ON CONFLICT(id) DO UPDATE SET estimate = excluded.estimate, reserved = excluded.reserved,
       actual = excluded.actual, status = excluded.status, request_json = excluded.request_json,
       outstanding = excluded.outstanding, reconciled = excluded.reconciled, updated_at = excluded.updated_at`
  ).bind(run.id, run.projectId, run.ownerId, run.planRevision, run.estimate, run.reserved,
    run.actual || 0, run.status, run.idempotencyKey || null,
    typeof body.request === 'string' ? body.request : JSON.stringify(body.request || {}),
    body.outstanding ?? run.reserved, body.reconciled ?? 0, run.createdAt || now, run.updatedAt || now)];
  for (const sc of scenes) {
    if (!sc.id || !sc.sceneId) return err(400, 'invalid_request', 'each scene needs id and sceneId');
    stmts.push(stateDB(env).prepare(
      `INSERT INTO generation_scenes (id, run_id, scene_id, provider_job_id, status, output_uri, duration_sec, actual_cost, error_message, updated_at)
       VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
       ON CONFLICT(id) DO UPDATE SET provider_job_id = excluded.provider_job_id, status = excluded.status,
         output_uri = excluded.output_uri, actual_cost = excluded.actual_cost, error_message = excluded.error_message, updated_at = excluded.updated_at`
    ).bind(sc.id, sc.runId || run.id, sc.sceneId, sc.providerJobId || null, sc.status,
      sc.outputUri || null, sc.durationSeconds || 0, sc.actualCost || 0, sc.errorMessage || null, sc.updatedAt || now));
  }
  try {
    await stateDB(env).batch(stmts);
  } catch (e) {
    const msg = String(e && e.message || e);
    if (msg.includes('idx_runs_idem') || msg.includes('UNIQUE')) {
      return err(409, 'duplicate_key', 'duplicate idempotency key');
    }
    return err(500, 'internal_error', msg);
  }
  return json(201, { ok: true });
}

async function getRun(env, url) {
  const id = url.searchParams.get('id');
  if (!id) return err(400, 'invalid_request', 'id is required');
  const run = await stateDB(env).prepare(
    `SELECT id, project_id, owner_id, plan_revision, estimate, reserved, actual, status, idempotency_key, request_json, outstanding, reconciled, created_at, updated_at
     FROM generation_runs WHERE id = ?`
  ).bind(id).first();
  if (!run) return err(404, 'not_found', 'run not found');
  const scenes = await stateDB(env).prepare(
    `SELECT id, run_id, scene_id, provider_job_id, status, output_uri, duration_sec, actual_cost, error_message, updated_at
     FROM generation_scenes WHERE run_id = ? ORDER BY scene_id ASC`
  ).bind(id).all();
  return json(200, {
    run: {
      id: run.id, projectId: run.project_id, ownerId: run.owner_id,
      planRevision: run.plan_revision, estimate: run.estimate, reserved: run.reserved,
      actual: run.actual, status: run.status, idempotencyKey: run.idempotency_key || '',
      createdAt: run.created_at, updatedAt: run.updated_at,
    },
    request: JSON.parse(run.request_json || '{}'),
    outstanding: run.outstanding,
    reconciled: run.reconciled,
    scenes: (scenes.results || []).map((s) => ({
      id: s.id, runId: s.run_id, sceneId: s.scene_id,
      providerJobId: s.provider_job_id || '', status: s.status,
      outputUri: s.output_uri || '', durationSeconds: s.duration_sec,
      actualCost: s.actual_cost, errorMessage: s.error_message || '', updatedAt: s.updated_at,
    })),
  });
}

async function runByKey(env, url) {
  const key = url.searchParams.get('key');
  if (!key) return err(400, 'invalid_request', 'key is required');
  const row = await stateDB(env).prepare(
    'SELECT id FROM generation_runs WHERE idempotency_key = ?'
  ).bind(key).first();
  if (!row) return err(404, 'not_found', 'run not found');
  return json(200, { id: row.id });
}

function formatRunRow(run, scenesRows) {
  return {
    run: {
      id: run.id, projectId: run.project_id, ownerId: run.owner_id,
      planRevision: run.plan_revision, estimate: run.estimate, reserved: run.reserved,
      actual: run.actual, status: run.status, idempotencyKey: run.idempotency_key || '',
      createdAt: run.created_at, updatedAt: run.updated_at,
    },
    request: JSON.parse(run.request_json || '{}'),
    outstanding: run.outstanding,
    reconciled: run.reconciled,
    scenes: (scenesRows || []).map((s) => ({
      id: s.id, runId: s.run_id, sceneId: s.scene_id,
      providerJobId: s.provider_job_id || '', status: s.status,
      outputUri: s.output_uri || '', durationSeconds: s.duration_sec,
      actualCost: s.actual_cost, errorMessage: s.error_message || '', updatedAt: s.updated_at,
    })),
  };
}

async function listRuns(env, url) {
  const projectId = url.searchParams.get('projectId');
  if (!projectId) return err(400, 'invalid_request', 'projectId is required');
  const limit = Math.min(parseInt(url.searchParams.get('limit') || '50', 10) || 50, 200);
  const rows = await stateDB(env).prepare(
    `SELECT id, project_id, owner_id, plan_revision, estimate, reserved, actual, status, idempotency_key, request_json, outstanding, reconciled, created_at, updated_at
     FROM generation_runs WHERE project_id = ? ORDER BY created_at DESC LIMIT ?`
  ).bind(projectId, limit).all();
  const runs = [];
  for (const run of rows.results || []) {
    const scenes = await stateDB(env).prepare(
      `SELECT id, run_id, scene_id, provider_job_id, status, output_uri, duration_sec, actual_cost, error_message, updated_at
       FROM generation_scenes WHERE run_id = ? ORDER BY scene_id ASC`
    ).bind(run.id).all();
    runs.push(formatRunRow(run, scenes.results || []));
  }
  return json(200, { runs });
}

// ---- projects ----

async function putProject(env, body) {
  if (!body || !body.id || !body.ownerId || !body.status) {
    return err(400, 'invalid_request', 'id, ownerId and status are required');
  }
  const now = nowISO();
  const refImages = Array.isArray(body.referenceImages) ? JSON.stringify(body.referenceImages) : null;
  try {
    await stateDB(env).prepare(
      `INSERT INTO projects (id, owner_id, product_url, product_title, thumbnail_url, reference_images_json, brief, format, character_id, voice_audio_url, status, latest_plan_revision, latest_run_id, created_at, updated_at)
       VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
       ON CONFLICT(id) DO UPDATE SET product_url = excluded.product_url, product_title = excluded.product_title,
         thumbnail_url = excluded.thumbnail_url, reference_images_json = excluded.reference_images_json,
         brief = excluded.brief, format = excluded.format, character_id = excluded.character_id,
         voice_audio_url = excluded.voice_audio_url,
         status = excluded.status, latest_plan_revision = excluded.latest_plan_revision,
         latest_run_id = excluded.latest_run_id, updated_at = excluded.updated_at`
    ).bind(
      body.id, body.ownerId, body.productUrl || null, body.productTitle || null,
      body.thumbnailUrl || null,
      refImages,
      body.brief || null, body.format || null, body.characterId || null,
      body.voiceAudioUrl || null,
      body.status, body.latestPlanRevision ?? null, body.latestRunId || null,
      body.createdAt || now, body.updatedAt || now,
    ).run();
  } catch (e) {
    if (!isMissingColumnError(e)) throw e;
    // Zero-downtime fallback before D1 migration 003_voice_references.sql.
    await stateDB(env).prepare(
      `INSERT INTO projects (id, owner_id, product_url, product_title, thumbnail_url, reference_images_json, brief, format, character_id, status, latest_plan_revision, latest_run_id, created_at, updated_at)
       VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
       ON CONFLICT(id) DO UPDATE SET product_url = excluded.product_url, product_title = excluded.product_title,
         thumbnail_url = excluded.thumbnail_url, reference_images_json = excluded.reference_images_json,
         brief = excluded.brief, format = excluded.format, character_id = excluded.character_id,
         status = excluded.status, latest_plan_revision = excluded.latest_plan_revision,
         latest_run_id = excluded.latest_run_id, updated_at = excluded.updated_at`
    ).bind(
      body.id, body.ownerId, body.productUrl || null, body.productTitle || null,
      body.thumbnailUrl || null,
      refImages,
      body.brief || null, body.format || null, body.characterId || null,
      body.status, body.latestPlanRevision ?? null, body.latestRunId || null,
      body.createdAt || now, body.updatedAt || now,
    ).run();
  }
  return json(201, { ok: true });
}

function projectRowToJSON(r) {
  let referenceImages = null;
  if (r.reference_images_json) {
    try {
      referenceImages = JSON.parse(r.reference_images_json);
    } catch {
      referenceImages = null;
    }
  }
  return {
    id: r.id,
    ownerId: r.owner_id,
    productUrl: r.product_url || '',
    productTitle: r.product_title || '',
    thumbnailUrl: r.thumbnail_url || '',
    referenceImages: referenceImages || [],
    brief: r.brief || '',
    format: r.format || '',
    characterId: r.character_id || '',
    voiceAudioUrl: r.voice_audio_url || '',
    status: r.status,
    latestPlanRevision: r.latest_plan_revision ?? 0,
    latestRunId: r.latest_run_id || '',
    createdAt: r.created_at,
    updatedAt: r.updated_at,
  };
}

async function getProject(env, url) {
  const id = url.searchParams.get('id');
  if (!id) return err(400, 'invalid_request', 'id is required');
  const row = await stateDB(env).prepare(
    'SELECT * FROM projects WHERE id = ?'
  ).bind(id).first();
  if (!row) return err(404, 'not_found', 'project not found');
  return json(200, projectRowToJSON(row));
}

async function listProjects(env, url) {
  const ownerId = url.searchParams.get('ownerId');
  if (!ownerId) return err(400, 'invalid_request', 'ownerId is required');
  const status = url.searchParams.get('status');
  const q = url.searchParams.get('q');
  let sql = 'SELECT * FROM projects WHERE owner_id = ?';
  const binds = [ownerId];
  if (status) {
    sql += ' AND status = ?';
    binds.push(status);
  }
  if (q) {
    sql += ' AND product_title LIKE ?';
    binds.push('%' + q + '%');
  }
  sql += ' ORDER BY updated_at DESC';
  const rows = await stateDB(env).prepare(sql).bind(...binds).all();
  const out = (rows.results || []).map(projectRowToJSON);
  return json(200, { projects: out });
}

// ---- character assets ----

async function putCharacter(env, body) {
  if (!body || !body.id || !body.ownerId || !body.name || !body.sourceUri || !body.status) {
    return err(400, 'invalid_request', 'id, ownerId, name, sourceUri and status are required');
  }
  const now = nowISO();
  try {
    await stateDB(env).prepare(
      `INSERT INTO character_assets (id, owner_id, name, source_uri, voice_audio_uri, status, version, consent_version, consent_accepted_at, created_at, updated_at, deleted_at)
       VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
       ON CONFLICT(id) DO UPDATE SET name = excluded.name, source_uri = excluded.source_uri,
         voice_audio_uri = excluded.voice_audio_uri,
         status = excluded.status, version = excluded.version, consent_version = excluded.consent_version,
         consent_accepted_at = excluded.consent_accepted_at, updated_at = excluded.updated_at,
         deleted_at = excluded.deleted_at`
    ).bind(
      body.id, body.ownerId, body.name, body.sourceUri, body.voiceAudioUri || null,
      body.status, body.version ?? 1,
      body.consentVersion || null, body.consentAcceptedAt || null,
      body.createdAt || now, body.updatedAt || now, body.deletedAt || null,
    ).run();
  } catch (e) {
    if (!isMissingColumnError(e)) throw e;
    // Zero-downtime fallback before D1 migration 003_voice_references.sql.
    await stateDB(env).prepare(
      `INSERT INTO character_assets (id, owner_id, name, source_uri, status, version, consent_version, consent_accepted_at, created_at, updated_at, deleted_at)
       VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
       ON CONFLICT(id) DO UPDATE SET name = excluded.name, source_uri = excluded.source_uri,
         status = excluded.status, version = excluded.version, consent_version = excluded.consent_version,
         consent_accepted_at = excluded.consent_accepted_at, updated_at = excluded.updated_at,
         deleted_at = excluded.deleted_at`
    ).bind(
      body.id, body.ownerId, body.name, body.sourceUri, body.status, body.version ?? 1,
      body.consentVersion || null, body.consentAcceptedAt || null,
      body.createdAt || now, body.updatedAt || now, body.deletedAt || null,
    ).run();
  }
  return json(201, { ok: true });
}

function characterRowToJSON(r) {
  return {
    id: r.id,
    ownerId: r.owner_id,
    name: r.name,
    sourceUri: r.source_uri,
    voiceAudioUri: r.voice_audio_uri || '',
    status: r.status,
    version: r.version,
    consentVersion: r.consent_version || '',
    // NULL must stay null: Go's time.Time cannot unmarshal an empty string.
    consentAcceptedAt: r.consent_accepted_at || null,
    createdAt: r.created_at,
    updatedAt: r.updated_at,
    deletedAt: r.deleted_at || null,
  };
}

async function getCharacter(env, url) {
  const id = url.searchParams.get('id');
  if (!id) return err(400, 'invalid_request', 'id is required');
  const row = await stateDB(env).prepare(
    'SELECT * FROM character_assets WHERE id = ?'
  ).bind(id).first();
  if (!row) return err(404, 'not_found', 'character not found');
  return json(200, characterRowToJSON(row));
}

async function listCharacters(env, url) {
  const ownerId = url.searchParams.get('ownerId');
  if (!ownerId) return err(400, 'invalid_request', 'ownerId is required');
  const rows = await stateDB(env).prepare(
    `SELECT * FROM character_assets
     WHERE owner_id = ? AND deleted_at IS NULL AND status != 'deleted'
     ORDER BY created_at DESC`
  ).bind(ownerId).all();
  const out = (rows.results || []).map(characterRowToJSON);
  return json(200, { characters: out });
}

// ---- pricing ----

async function getPricing(env, url) {
  const provider = (url.searchParams.get('provider') || '').trim();
  const model = (url.searchParams.get('model') || '').trim();
  const clauses = ['is_active = 1'];
  const binds = [];
  if (provider) {
    clauses.push('provider = ?');
    binds.push(provider);
  }
  if (model) {
    clauses.push('model = ?');
    binds.push(model);
  }
  const sql = `SELECT id, provider, model, resolution, user_price_satang_sec, cost_usd_micros_sec, markup_bps, version, effective_from, effective_to, notes, updated_at
     FROM pricing_rates WHERE ${clauses.join(' AND ')}
     ORDER BY effective_from DESC, updated_at DESC`;
  let rows;
  try {
    rows = await stateDB(env).prepare(sql).bind(...binds).all();
  } catch (e) {
    const msg = String((e && e.message) || e);
    if (msg.includes('no such table')) {
      return err(404, 'not_found', 'pricing table not initialized');
    }
    return err(500, 'internal_error', msg);
  }
  const rates = (rows.results || []).map((r) => ({
    id: r.id,
    provider: r.provider,
    model: r.model,
    resolution: r.resolution,
    userPriceSatangSec: r.user_price_satang_sec,
    costUsdMicrosSec: r.cost_usd_micros_sec,
    markupBps: r.markup_bps,
    version: r.version,
    effectiveFrom: r.effective_from,
    effectiveTo: r.effective_to || null,
    notes: r.notes || '',
    updatedAt: r.updated_at,
  }));
  return json(200, { rates });
}

// ---- payment intents ----

function paymentIntentRowToJSON(r) {
  return {
    id: r.id,
    userId: r.user_id,
    amount: r.amount_satang,
    status: r.status,
    provider: r.provider || 'omise',
    gatewayRef: r.provider_charge_id || '',
    sourceId: r.provider_source_id || '',
    qrImageUrl: r.qr_image_url || '',
    // NULL must stay null: Go's time.Time cannot unmarshal an empty string.
    expiresAt: r.expires_at || null,
    idempotencyKey: r.idempotency_key || '',
    createdAt: r.created_at,
    updatedAt: r.updated_at,
  };
}

async function putPaymentIntent(env, body) {
  if (!body || !body.id || !body.userId || !Number.isInteger(body.amount) || body.amount < 10000 || !body.status) {
    return err(400, 'invalid_request', 'id, userId, integer amount >= 10000 and status are required');
  }
  const allowedStatuses = new Set(['pending', 'succeeded', 'failed', 'expired']);
  if (!allowedStatuses.has(body.status)) {
    return err(400, 'invalid_request', 'invalid payment intent status');
  }
  const now = nowISO();
  try {
    await stateDB(env).prepare(
      `INSERT INTO payment_intents (id, user_id, amount_satang, status, provider, provider_charge_id, provider_source_id, qr_image_url, expires_at, idempotency_key, created_at, updated_at)
       VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
       ON CONFLICT(id) DO UPDATE SET status = excluded.status,
         provider_charge_id = excluded.provider_charge_id,
         provider_source_id = excluded.provider_source_id,
         qr_image_url = excluded.qr_image_url,
         expires_at = excluded.expires_at,
         updated_at = excluded.updated_at`
    ).bind(
      body.id,
      body.userId,
      body.amount,
      body.status,
      body.provider || 'omise',
      body.gatewayRef || null,
      body.sourceId || null,
      body.qrImageUrl || null,
      body.expiresAt || null,
      body.idempotencyKey || null,
      body.createdAt || now,
      body.updatedAt || now,
    ).run();
  } catch (e) {
    const msg = String((e && e.message) || e);
    if (msg.includes('idx_payment_intents_idem') || msg.includes('idx_payment_intents_charge') || msg.includes('UNIQUE')) {
      return err(409, 'duplicate_key', 'duplicate payment intent key');
    }
    return err(500, 'internal_error', msg);
  }
  return json(201, { ok: true });
}

async function getPaymentIntent(env, url) {
  const id = (url.searchParams.get('id') || '').trim();
  const chargeId = (url.searchParams.get('chargeId') || '').trim();
  const key = (url.searchParams.get('key') || '').trim();
  if (!id && !chargeId && !key) {
    return err(400, 'invalid_request', 'id, chargeId or key is required');
  }
  let row;
  if (id) {
    row = await stateDB(env).prepare('SELECT * FROM payment_intents WHERE id = ?').bind(id).first();
  } else if (chargeId) {
    row = await stateDB(env).prepare('SELECT * FROM payment_intents WHERE provider_charge_id = ?').bind(chargeId).first();
  } else {
    row = await stateDB(env).prepare('SELECT * FROM payment_intents WHERE idempotency_key = ?').bind(key).first();
  }
  if (!row) return err(404, 'not_found', 'payment intent not found');
  return json(200, paymentIntentRowToJSON(row));
}

export async function handleState(request, env) {
  const authErr = checkAuth(request, env);
  if (authErr) return err(401, 'unauthorized', authErr);
  const url = new URL(request.url);
  const path = url.pathname.replace(/^\/state/, '');
  const method = request.method;

  try {
    if (method === 'GET' && path === '/wallet') return await getWallet(env, url);
    if (method === 'GET' && path === '/transactions') return await transactions(env, url);
    if (method === 'GET' && path === '/plan') return await getPlan(env, url);
    if (method === 'GET' && path === '/components') return await components(env, url);
    if (method === 'GET' && path === '/component-history') return await componentHistory(env, url);
    if (method === 'GET' && path === '/run') return await getRun(env, url);
    if (method === 'GET' && path === '/runs') return await listRuns(env, url);
    if (method === 'GET' && path === '/run/by-key') return await runByKey(env, url);
    if (method === 'GET' && path === '/project') return await getProject(env, url);
    if (method === 'GET' && path === '/projects') return await listProjects(env, url);
    if (method === 'GET' && path === '/character') return await getCharacter(env, url);
    if (method === 'GET' && path === '/characters') return await listCharacters(env, url);
    if (method === 'GET' && path === '/pricing') return await getPricing(env, url);
    if (method === 'GET' && path === '/payment-intent') return await getPaymentIntent(env, url);

    if (method === 'POST') {
      const body = await readBody(request);
      if (body === null) return err(400, 'invalid_request', 'invalid JSON body');
      if (path === '/wallet/topup') return await mutateWallet(env, body, 'topup');
      if (path === '/wallet/reserve') return await mutateWallet(env, body, 'reserve');
      if (path === '/wallet/capture') return await capture(env, body);
      if (path === '/wallet/release') return await mutateWallet(env, body, 'release');
      if (path === '/plan') return await putPlan(env, body);
      if (path === '/plan/approve') return await approvePlan(env, body);
      if (path === '/run') return await putRun(env, body);
      if (path === '/run/update') return await putRun(env, body);
      if (path === '/project') return await putProject(env, body);
      if (path === '/character') return await putCharacter(env, body);
      if (path === '/payment-intent') return await putPaymentIntent(env, body);
    }
    return err(404, 'not_found', 'unknown state route');
  } catch (e) {
    return err(500, 'internal_error', String((e && e.message) || e));
  }
}

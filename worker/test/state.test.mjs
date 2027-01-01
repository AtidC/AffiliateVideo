import { test } from 'node:test';
import assert from 'node:assert/strict';
import { handleState } from '../src/state.js';
import { handleProviderConfig } from '../src/provider_config.js';

// Minimal in-memory D1 stub. Supports the prepared statements used by
// state.js: first(), all(), run() and batch(). SQL matching is loose
// (substring) so the stub stays readable while still routing statements to
// the right in-memory table.
function fakeDB() {
  const tables = {
    wallets: [],
    wallet_transactions: [],
    creative_plans: [],
    creative_components: [],
    generation_runs: [],
    generation_scenes: [],
    projects: [],
    character_assets: [],
    pricing_rates: [],
    payment_intents: [],
  };
  let txSeq = 0;

  function upsert(table, keyCols, row) {
    const list = tables[table];
    const idx = list.findIndex((r) => keyCols.every((k) => r[k] === row[k]));
    if (idx >= 0) list[idx] = { ...list[idx], ...row };
    else list.push({ ...row });
  }

  function makeStatement(sql) {
    let bound = [];
    const stmt = {
      sql,
      bind(...args) {
        bound = args;
        stmt._bound = args;
        return stmt;
      },
      async first() {
        if (sql.includes('FROM wallets WHERE user_id = ?')) {
          return tables.wallets.find((r) => r.user_id === bound[0]) ?? null;
        }
        if (sql.includes('FROM projects WHERE id = ?')) {
          return tables.projects.find((r) => r.id === bound[0]) ?? null;
        }
        if (sql.includes('FROM character_assets WHERE id = ?')) {
          return tables.character_assets.find((r) => r.id === bound[0]) ?? null;
        }
        if (sql.includes('FROM payment_intents WHERE id = ?')) {
          return tables.payment_intents.find((r) => r.id === bound[0]) ?? null;
        }
        if (sql.includes('FROM payment_intents WHERE provider_charge_id = ?')) {
          return tables.payment_intents.find((r) => r.provider_charge_id === bound[0]) ?? null;
        }
        if (sql.includes('FROM payment_intents WHERE idempotency_key = ?')) {
          return tables.payment_intents.find((r) => r.idempotency_key === bound[0]) ?? null;
        }
        if (sql.includes('FROM creative_plans WHERE project_id = ? AND revision = ?')) {
          return tables.creative_plans.find((r) => r.project_id === bound[0] && r.revision === bound[1]) ?? null;
        }
        if (sql.includes('ORDER BY revision DESC LIMIT 1')) {
          const rows = tables.creative_plans
            .filter((r) => r.project_id === bound[0])
            .sort((a, b) => b.revision - a.revision);
          return rows[0] ?? null;
        }
        if (sql.includes('FROM generation_runs WHERE id = ?')) {
          return tables.generation_runs.find((r) => r.id === bound[0]) ?? null;
        }
        if (sql.includes('FROM generation_runs WHERE idempotency_key = ?')) {
          return tables.generation_runs.find((r) => r.idempotency_key === bound[0]) ?? null;
        }
        return null;
      },
      async all() {
        if (sql.includes('FROM wallet_transactions')) {
          const rows = tables.wallet_transactions
            .filter((r) => r.user_id === bound[0])
            .sort((a, b) => (a.created_at < b.created_at ? 1 : a.created_at > b.created_at ? -1 : (a.id < b.id ? 1 : -1)))
            .slice(0, bound[1]);
          return { results: rows };
        }
        if (sql.includes('FROM creative_components') && sql.includes('MAX(version)')) {
          const latest = new Map();
          for (const r of tables.creative_components) {
            if (r.project_id !== bound[0]) continue;
            const prev = latest.get(r.kind);
            if (!prev || r.version > prev.version) latest.set(r.kind, r);
          }
          return { results: [...latest.values()] };
        }
        if (sql.includes('FROM creative_components') && sql.includes('ORDER BY version ASC')) {
          return {
            results: tables.creative_components
              .filter((r) => r.project_id === bound[0] && r.kind === bound[1])
              .sort((a, b) => a.version - b.version),
          };
        }
        if (sql.includes('FROM generation_runs WHERE project_id = ?')) {
          const rows = tables.generation_runs
            .filter((r) => r.project_id === bound[0])
            .sort((a, b) => (a.created_at < b.created_at ? 1 : a.created_at > b.created_at ? -1 : (a.id < b.id ? 1 : -1)))
            .slice(0, bound[1]);
          return { results: rows };
        }
        if (sql.includes('FROM generation_scenes')) {
          return {
            results: tables.generation_scenes
              .filter((r) => r.run_id === bound[0])
              .sort((a, b) => (a.scene_id < b.scene_id ? -1 : 1)),
          };
        }
        if (sql.includes('FROM projects WHERE owner_id = ?')) {
          let rows = tables.projects.filter((r) => r.owner_id === bound[0]);
          if (sql.includes('AND status = ?')) {
            rows = rows.filter((r) => r.status === bound[1]);
          }
          if (sql.includes('AND product_title LIKE ?')) {
            const qIdx = sql.includes('AND status = ?') ? 2 : 1;
            const needle = String(bound[qIdx]).replace(/%/g, '');
            rows = rows.filter((r) => (r.product_title || '').includes(needle));
          }
          rows = rows.sort((a, b) => (a.updated_at < b.updated_at ? 1 : -1));
          return { results: rows };
        }
        if (sql.includes('FROM pricing_rates')) {
          let rows = tables.pricing_rates.filter((r) => r.is_active === 1);
          let bIdx = 0;
          if (sql.includes('provider = ?')) {
            const provider = bound[bIdx++];
            rows = rows.filter((r) => r.provider === provider);
          }
          if (sql.includes('model = ?')) {
            const model = bound[bIdx++];
            rows = rows.filter((r) => r.model === model);
          }
          rows = rows.sort((a, b) =>
            a.effective_from < b.effective_from
              ? 1
              : a.effective_from > b.effective_from
                ? -1
                : a.updated_at < b.updated_at
                  ? 1
                  : -1,
          );
          return { results: rows };
        }
        if (sql.includes('FROM character_assets')) {
          const rows = tables.character_assets
            .filter((r) => r.owner_id === bound[0] && r.deleted_at === null && r.status !== 'deleted')
            .sort((a, b) => (a.created_at < b.created_at ? 1 : -1));
          return { results: rows };
        }
        return { results: [] };
      },
      async run() {
        return exec();
      },
    };

    function exec() {
      if (sql.includes('INSERT INTO wallets')) {
        upsert('wallets', ['user_id'], {
          user_id: bound[0], available: bound[1], reserved: bound[2], updated_at: bound[3],
        });
        return { success: true };
      }
      if (sql.includes('INSERT INTO wallet_transactions')) {
        tables.wallet_transactions.push({
          id: bound[0], user_id: bound[1], type: bound[2], amount: bound[3],
          reference_id: bound[4], idempotency_key: bound[5], description: bound[6], created_at: bound[7],
        });
        return { success: true };
      }
      if (sql.includes('INSERT INTO creative_plans')) {
        upsert('creative_plans', ['project_id', 'revision'], {
          project_id: bound[0], revision: bound[1], plan_json: bound[2], status: bound[3], created_at: bound[4],
        });
        return { success: true };
      }
      if (sql.includes('INSERT INTO creative_components')) {
        upsert('creative_components', ['project_id', 'kind', 'version'], {
          project_id: bound[0], kind: bound[1], version: bound[2], content: bound[3], updated_at: bound[4],
        });
        return { success: true };
      }
      if (sql.includes('UPDATE creative_plans SET plan_json')) {
        const row = tables.creative_plans.find((r) => r.project_id === bound[2] && r.revision === bound[3]);
        if (row) {
          row.plan_json = bound[0];
          row.status = bound[1];
        }
        return { success: true };
      }
      if (sql.includes('INSERT INTO generation_runs')) {
        upsert('generation_runs', ['id'], {
          id: bound[0], project_id: bound[1], owner_id: bound[2], plan_revision: bound[3],
          estimate: bound[4], reserved: bound[5], actual: bound[6], status: bound[7],
          idempotency_key: bound[8], request_json: bound[9], outstanding: bound[10],
          reconciled: bound[11], created_at: bound[12], updated_at: bound[13],
        });
        return { success: true };
      }
      if (sql.includes('INSERT INTO generation_scenes')) {
        upsert('generation_scenes', ['id'], {
          id: bound[0], run_id: bound[1], scene_id: bound[2], provider_job_id: bound[3],
          status: bound[4], output_uri: bound[5], duration_sec: bound[6], actual_cost: bound[7],
          error_message: bound[8], updated_at: bound[9],
        });
        return { success: true };
      }
      if (sql.includes('INSERT INTO projects')) {
        if (sql.includes('voice_audio_url')) {
          upsert('projects', ['id'], {
            id: bound[0], owner_id: bound[1], product_url: bound[2], product_title: bound[3],
            thumbnail_url: bound[4], reference_images_json: bound[5], brief: bound[6],
            format: bound[7], character_id: bound[8], voice_audio_url: bound[9], status: bound[10],
            latest_plan_revision: bound[11], latest_run_id: bound[12],
            created_at: bound[13], updated_at: bound[14],
          });
        } else {
          upsert('projects', ['id'], {
            id: bound[0], owner_id: bound[1], product_url: bound[2], product_title: bound[3],
            thumbnail_url: bound[4], reference_images_json: bound[5], brief: bound[6],
            format: bound[7], character_id: bound[8], status: bound[9],
            latest_plan_revision: bound[10], latest_run_id: bound[11],
            created_at: bound[12], updated_at: bound[13],
          });
        }
        return { success: true };
      }
      if (sql.includes('INSERT INTO character_assets')) {
        if (sql.includes('voice_audio_uri')) {
          upsert('character_assets', ['id'], {
            id: bound[0], owner_id: bound[1], name: bound[2], source_uri: bound[3],
            voice_audio_uri: bound[4],
            status: bound[5], version: bound[6], consent_version: bound[7],
            consent_accepted_at: bound[8], created_at: bound[9], updated_at: bound[10],
            deleted_at: bound[11],
          });
        } else {
          upsert('character_assets', ['id'], {
            id: bound[0], owner_id: bound[1], name: bound[2], source_uri: bound[3],
            status: bound[4], version: bound[5], consent_version: bound[6],
            consent_accepted_at: bound[7], created_at: bound[8], updated_at: bound[9],
            deleted_at: bound[10],
          });
        }
        return { success: true };
      }
      if (sql.includes('INSERT INTO payment_intents')) {
        const id = bound[0];
        const chargeId = bound[5];
        const idemKey = bound[9];
        const dupCharge = chargeId && tables.payment_intents.find((r) => r.id !== id && r.provider_charge_id === chargeId);
        if (dupCharge) throw new Error('UNIQUE constraint failed: payment_intents.provider_charge_id (idx_payment_intents_charge)');
        const dupIdem = idemKey && tables.payment_intents.find((r) => r.id !== id && r.idempotency_key === idemKey);
        if (dupIdem) throw new Error('UNIQUE constraint failed: payment_intents.idempotency_key (idx_payment_intents_idem)');
        upsert('payment_intents', ['id'], {
          id,
          user_id: bound[1],
          amount_satang: bound[2],
          status: bound[3],
          provider: bound[4],
          provider_charge_id: chargeId,
          provider_source_id: bound[6],
          qr_image_url: bound[7],
          expires_at: bound[8],
          idempotency_key: idemKey,
          created_at: bound[10],
          updated_at: bound[11],
        });
        return { success: true };
      }
      throw new Error('unsupported sql in stub: ' + sql);
    }

    return stmt;
  }

  return {
    prepare(sql) {
      return makeStatement(sql);
    },
    async batch(stmts) {
      // Emulate the primary key and unique idempotency indexes enforced by D1.
      const seen = new Set();
      const seenTxIds = new Set();
      for (const r of tables.wallet_transactions) {
        if (r.id) seenTxIds.add(r.id);
        if (r.idempotency_key) seen.add('tx:' + r.idempotency_key);
      }
      for (const r of tables.generation_runs) {
        if (r.idempotency_key) seen.add('run:' + r.idempotency_key);
      }
      for (const s of stmts) {
        const sql = s && s.sql;
        if (!sql) continue;
        if (sql.includes('INSERT INTO wallet_transactions')) {
          const id = s._bound && s._bound[0];
          if (id) {
            if (seenTxIds.has(id)) {
              throw new Error('UNIQUE constraint failed: wallet_transactions.id');
            }
            seenTxIds.add(id);
          }
          const key = s._bound && s._bound[5];
          if (key) {
            if (seen.has('tx:' + key)) {
              throw new Error('UNIQUE constraint failed: wallet_transactions.idempotency_key (idx_wallet_tx_idem)');
            }
            seen.add('tx:' + key);
          }
        }
        if (sql.includes('INSERT INTO generation_runs')) {
          const key = s._bound && s._bound[8];
          if (key) {
            if (seen.has('run:' + key)) {
              throw new Error('UNIQUE constraint failed: generation_runs.idempotency_key (idx_runs_idem)');
            }
            seen.add('run:' + key);
          }
        }
      }
      for (const s of stmts) {
        await s.run();
      }
      return stmts.map(() => ({ success: true }));
    },
    _tables: tables,
    _txSeq: () => ++txSeq,
  };
}

function stateEnv(db) {
  return { STATE_DB: db, STATE_TOKEN: 'test-token' };
}

function post(path, body) {
  return new Request('https://worker.test/state' + path, {
    method: 'POST',
    headers: { 'content-type': 'application/json', 'X-State-Token': 'test-token' },
    body: JSON.stringify(body),
  });
}

test('wallet topup works with STATE_DB only (env.DB undefined)', async () => {
  const db = fakeDB();
  const res = await handleState(post('/wallet/topup', {
    userId: 'u1', amount: 10000, ref: 'ref-1', key: 'topup-1', description: 'topup',
    wallet: { available: 10000, reserved: 0 },
  }), stateEnv(db));
  assert.equal(res.status, 200);
  const body = await res.json();
  assert.equal(body.available, 10000);
  assert.equal(body.reserved, 0);
  assert.equal(db._tables.wallets.length, 1);
  assert.equal(db._tables.wallet_transactions.length, 1);
});

test('wallet reserve then capture works with STATE_DB only', async () => {
  const db = fakeDB();
  const env = stateEnv(db);
  const reserve = await handleState(post('/wallet/reserve', {
    userId: 'u1', amount: -3500, ref: 'run-1', key: 'reserve-1',
    wallet: { available: 6500, reserved: 3500 },
  }), env);
  assert.equal(reserve.status, 200);

  const capture = await handleState(post('/wallet/capture', {
    userId: 'u1', reserved: 3500, actual: 3500, amount: -3500, ref: 'run-1', key: 'capture-1',
    wallet: { available: 6500, reserved: 0 },
  }), env);
  assert.equal(capture.status, 200);

  const tx = await handleState(
    new Request('https://worker.test/state/transactions?userId=u1', { headers: { 'X-State-Token': 'test-token' } }),
    env,
  );
  assert.equal(tx.status, 200);
  const body = await tx.json();
  assert.equal(body.transactions.length, 2);
  assert.deepEqual([...body.transactions.map((t) => t.type)].sort(), ['capture', 'reserve']);
  assert.deepEqual(body.transactions.map((t) => t.referenceId), ['run-1', 'run-1']);
  assert.notEqual(body.transactions[0].id, body.transactions[1].id);
});

test('duplicate wallet idempotency key returns 409', async () => {
  const db = fakeDB();
  const env = stateEnv(db);
  const first = await handleState(post('/wallet/topup', {
    userId: 'u1', amount: 10000, ref: 'ref-1', key: 'same-key',
    wallet: { available: 10000, reserved: 0 },
  }), env);
  assert.equal(first.status, 200);
  const second = await handleState(post('/wallet/topup', {
    userId: 'u1', amount: 10000, ref: 'ref-2', key: 'same-key',
    wallet: { available: 20000, reserved: 0 },
  }), env);
  assert.equal(second.status, 409);
  const body = await second.json();
  assert.equal(body.error.code, 'duplicate_key');
});

test('negative wallet balance returns 409 insufficient_funds', async () => {
  const db = fakeDB();
  const res = await handleState(post('/wallet/reserve', {
    userId: 'u1', amount: -500, ref: 'run-x', key: 'reserve-x',
    wallet: { available: -500, reserved: 0 },
  }), stateEnv(db));
  assert.equal(res.status, 409);
  assert.equal((await res.json()).error.code, 'insufficient_funds');
});

test('putPlan and getPlan work with STATE_DB only', async () => {
  const db = fakeDB();
  const env = stateEnv(db);
  const plan = {
    projectId: 'p1', revision: 1, status: 'draft', createdAt: '2026-12-25T00:00:00Z',
    overview: 'plan body',
  };
  const put = await handleState(post('/plan', {
    plan,
    components: [{ kind: 'hook', version: 1, content: 'hook text' }],
  }), env);
  assert.equal(put.status, 201);

  const get = await handleState(
    new Request('https://worker.test/state/plan?projectId=p1&revision=1', { headers: { 'X-State-Token': 'test-token' } }),
    env,
  );
  assert.equal(get.status, 200);
  assert.deepEqual(await get.json(), plan);

  const comps = await handleState(
    new Request('https://worker.test/state/components?projectId=p1', { headers: { 'X-State-Token': 'test-token' } }),
    env,
  );
  assert.equal(comps.status, 200);
  const compBody = await comps.json();
  assert.equal(compBody.components.length, 1);
  assert.equal(compBody.components[0].kind, 'hook');
  assert.equal(compBody.components[0].content, 'hook text');
});

test('putPlan rejects component without integer version', async () => {
  const db = fakeDB();
  const res = await handleState(post('/plan', {
    plan: { projectId: 'p1', revision: 1 },
    components: [{ kind: 'hook', version: 'one', content: 'x' }],
  }), stateEnv(db));
  assert.equal(res.status, 400);
  assert.equal((await res.json()).error.code, 'invalid_request');
});

test('approvePlan flips draft to approved with STATE_DB only', async () => {
  const db = fakeDB();
  const env = stateEnv(db);
  await handleState(post('/plan', {
    plan: { projectId: 'p1', revision: 1, status: 'draft' },
    components: [],
  }), env);
  const approved = await handleState(post('/plan/approve', { projectId: 'p1' }), env);
  assert.equal(approved.status, 200);
  assert.equal((await approved.json()).status, 'approved');
});

test('putRun and getRun work with STATE_DB only', async () => {
  const db = fakeDB();
  const env = stateEnv(db);
  const run = {
    id: 'run-0001', projectId: 'p1', ownerId: 'u1', planRevision: 1,
    estimate: 10500, reserved: 10500, actual: 0, status: 'reserved',
    idempotencyKey: 'confirm-1', createdAt: '2026-12-25T00:00:00Z', updatedAt: '2026-12-25T00:00:00Z',
  };
  const scenes = [{
    id: 'run-0001-scene-01', runId: 'run-0001', sceneId: 'scene-01',
    providerJobId: 'job-1', status: 'processing', durationSeconds: 5,
    actualCost: 0, updatedAt: '2026-12-25T00:00:00Z',
  }];
  const put = await handleState(post('/run', { run, scenes, request: { resolution: '720p' } }), env);
  assert.equal(put.status, 201);

  const get = await handleState(
    new Request('https://worker.test/state/run?id=run-0001', { headers: { 'X-State-Token': 'test-token' } }),
    env,
  );
  assert.equal(get.status, 200);
  const body = await get.json();
  assert.equal(body.run.id, 'run-0001');
  assert.equal(body.run.estimate, 10500);
  assert.equal(body.outstanding, 10500);
  assert.equal(body.scenes.length, 1);
  assert.equal(body.scenes[0].sceneId, 'scene-01');
  assert.equal(body.scenes[0].status, 'processing');
  assert.deepEqual(body.request, { resolution: '720p' });
});

test('duplicate run idempotency key returns 409', async () => {
  const db = fakeDB();
  const env = stateEnv(db);
  const mkRun = (id, key) => ({
    id, projectId: 'p1', ownerId: 'u1', planRevision: 1,
    estimate: 10500, reserved: 10500, actual: 0, status: 'reserved',
    idempotencyKey: key, createdAt: '2026-12-25T00:00:00Z', updatedAt: '2026-12-25T00:00:00Z',
  });
  const first = await handleState(post('/run', { run: mkRun('run-1', 'confirm-1'), scenes: [] }), env);
  assert.equal(first.status, 201);
  const second = await handleState(post('/run', { run: mkRun('run-2', 'confirm-1'), scenes: [] }), env);
  assert.equal(second.status, 409);
  assert.equal((await second.json()).error.code, 'duplicate_key');
});

test('run by-key lookup works with STATE_DB only', async () => {
  const db = fakeDB();
  const env = stateEnv(db);
  await handleState(post('/run', {
    run: {
      id: 'run-1', projectId: 'p1', ownerId: 'u1', planRevision: 1,
      estimate: 100, reserved: 100, actual: 0, status: 'reserved',
      idempotencyKey: 'confirm-key-9', createdAt: '2026-12-25T00:00:00Z', updatedAt: '2026-12-25T00:00:00Z',
    },
    scenes: [],
  }), env);
  const res = await handleState(
    new Request('https://worker.test/state/run/by-key?key=confirm-key-9', { headers: { 'X-State-Token': 'test-token' } }),
    env,
  );
  assert.equal(res.status, 200);
  assert.equal((await res.json()).id, 'run-1');
});

test('listRuns returns all runs for a project newest first with scenes', async () => {
  const db = fakeDB();
  const env = stateEnv(db);
  await handleState(post('/run', {
    run: {
      id: 'run-old', projectId: 'p1', ownerId: 'u1', planRevision: 1,
      estimate: 7000, reserved: 7000, actual: 7000, status: 'succeeded',
      idempotencyKey: 'k-old', createdAt: '2026-12-25T00:00:00Z', updatedAt: '2026-12-25T00:01:00Z',
    },
    scenes: [{
      id: 'run-old-scene-01', runId: 'run-old', sceneId: 'scene-01',
      providerJobId: 'j1', status: 'succeeded', outputUri: 'https://cdn/1.mp4',
      durationSeconds: 10, actualCost: 7000, updatedAt: '2026-12-25T00:01:00Z',
    }],
  }), env);
  await handleState(post('/run', {
    run: {
      id: 'run-new', projectId: 'p1', ownerId: 'u1', planRevision: 2,
      estimate: 10500, reserved: 10500, actual: 10500, status: 'succeeded',
      idempotencyKey: 'k-new', createdAt: '2026-12-26T00:00:00Z', updatedAt: '2026-12-26T00:02:00Z',
    },
    scenes: [{
      id: 'run-new-scene-01', runId: 'run-new', sceneId: 'scene-01',
      providerJobId: 'j2', status: 'succeeded', outputUri: 'https://cdn/2.mp4',
      durationSeconds: 15, actualCost: 10500, updatedAt: '2026-12-26T00:02:00Z',
    }],
  }), env);
  await handleState(post('/run', {
    run: {
      id: 'run-other', projectId: 'p2', ownerId: 'u1', planRevision: 1,
      estimate: 7000, reserved: 7000, actual: 0, status: 'processing',
      idempotencyKey: 'k-other', createdAt: '2026-12-27T00:00:00Z', updatedAt: '2026-12-27T00:00:00Z',
    },
    scenes: [],
  }), env);

  const res = await handleState(
    new Request('https://worker.test/state/runs?projectId=p1', { headers: { 'X-State-Token': 'test-token' } }),
    env,
  );
  assert.equal(res.status, 200);
  const body = await res.json();
  assert.equal(body.runs.length, 2);
  assert.deepEqual(body.runs.map((r) => r.run.id), ['run-new', 'run-old']);
  assert.equal(body.runs[0].scenes[0].outputUri, 'https://cdn/2.mp4');
  assert.equal(body.runs[1].scenes[0].outputUri, 'https://cdn/1.mp4');
});

test('run update upserts estimate, reserved, actual, status, request, outstanding and reconciled', async () => {
  const db = fakeDB();
  const env = stateEnv(db);
  await handleState(post('/run', {
    run: {
      id: 'run-9', projectId: 'p1', ownerId: 'u1', planRevision: 1,
      estimate: 10500, reserved: 10500, actual: 0, status: 'reserved',
      idempotencyKey: 'confirm-9', createdAt: '2026-12-25T00:00:00Z', updatedAt: '2026-12-25T00:00:00Z',
    },
    scenes: [],
    request: { resolution: '720p' },
  }), env);

  const updated = await handleState(post('/run/update', {
    run: {
      id: 'run-9', projectId: 'p1', ownerId: 'u1', planRevision: 1,
      estimate: 14000, reserved: 14000, actual: 7000, status: 'succeeded',
      idempotencyKey: null, createdAt: '2026-12-25T00:00:00Z', updatedAt: '2026-12-25T01:00:00Z',
    },
    scenes: [],
    request: { resolution: '720p', retried: true },
    outstanding: 0,
    reconciled: 7000,
  }), env);
  assert.equal(updated.status, 201);

  const got = await handleState(
    new Request('https://worker.test/state/run?id=run-9', { headers: { 'X-State-Token': 'test-token' } }),
    env,
  );
  assert.equal(got.status, 200);
  const body = await got.json();
  assert.equal(body.run.estimate, 14000);
  assert.equal(body.run.reserved, 14000);
  assert.equal(body.run.actual, 7000);
  assert.equal(body.run.status, 'succeeded');
  assert.equal(body.outstanding, 0);
  assert.equal(body.reconciled, 7000);
  assert.deepEqual(body.request, { resolution: '720p', retried: true });
});

test('state token is enforced', async () => {
  const db = fakeDB();
  const env = { STATE_DB: db, STATE_TOKEN: 'test-token' };
  const noToken = await handleState(
    new Request('https://worker.test/state/wallet?userId=u1'),
    env,
  );
  assert.equal(noToken.status, 401);
  const badToken = await handleState(
    new Request('https://worker.test/state/wallet?userId=u1', { headers: { 'X-State-Token': 'wrong' } }),
    env,
  );
  assert.equal(badToken.status, 401);
});


test('project upsert, get and list with filters work with STATE_DB only', async () => {
  const db = fakeDB();
  const env = stateEnv(db);
  const mkProject = (id, title, status, updatedAt) => ({
    id, ownerId: 'u1', productUrl: 'https://shopee.co.th/x', productTitle: title,
    thumbnailUrl: 'https://img/1.jpg', referenceImages: ['https://img/1.jpg'],
    brief: 'brief', format: '9:16', characterId: '', status,
    latestPlanRevision: 2, latestRunId: 'run-1',
    createdAt: '2026-12-25T00:00:00Z', updatedAt,
  });
  const put = await handleState(post('/project', mkProject('proj-1', 'Serum A', 'draft', '2026-12-25T01:00:00Z')), env);
  assert.equal(put.status, 201);
  await handleState(post('/project', mkProject('proj-2', 'Cream B', 'completed', '2026-12-25T02:00:00Z')), env);

  const got = await handleState(
    new Request('https://worker.test/state/project?id=proj-1', { headers: { 'X-State-Token': 'test-token' } }),
    env,
  );
  assert.equal(got.status, 200);
  const project = await got.json();
  assert.equal(project.productTitle, 'Serum A');
  assert.equal(project.latestPlanRevision, 2);
  assert.equal(project.latestRunId, 'run-1');
  assert.deepEqual(project.referenceImages, ['https://img/1.jpg']);

  const missing = await handleState(
    new Request('https://worker.test/state/project?id=nope', { headers: { 'X-State-Token': 'test-token' } }),
    env,
  );
  assert.equal(missing.status, 404);

  const all = await handleState(
    new Request('https://worker.test/state/projects?ownerId=u1', { headers: { 'X-State-Token': 'test-token' } }),
    env,
  );
  assert.equal(all.status, 200);
  const allBody = await all.json();
  assert.equal(allBody.projects.length, 2);
  assert.equal(allBody.projects[0].id, 'proj-2');

  const filtered = await handleState(
    new Request('https://worker.test/state/projects?ownerId=u1&status=completed', { headers: { 'X-State-Token': 'test-token' } }),
    env,
  );
  const filteredBody = await filtered.json();
  assert.equal(filteredBody.projects.length, 1);
  assert.equal(filteredBody.projects[0].id, 'proj-2');

  const searched = await handleState(
    new Request('https://worker.test/state/projects?ownerId=u1&q=Serum', { headers: { 'X-State-Token': 'test-token' } }),
    env,
  );
  const searchedBody = await searched.json();
  assert.equal(searchedBody.projects.length, 1);
  assert.equal(searchedBody.projects[0].id, 'proj-1');
});

test('character upsert, get, list and soft-delete filtering work with STATE_DB only', async () => {
  const db = fakeDB();
  const env = stateEnv(db);
  const mkCharacter = (id, name, status, deletedAt) => ({
    id, ownerId: 'u1', name, sourceUri: 'https://img/face.jpg', status, version: 1,
    consentVersion: 'v1', consentAcceptedAt: '2026-12-25T00:00:00Z',
    createdAt: '2026-12-25T00:00:00Z', updatedAt: '2026-12-25T00:00:00Z', deletedAt: deletedAt ?? null,
  });
  const put = await handleState(post('/character', mkCharacter('char-1', 'เสื้อผ้า & ของใช้', 'active')), env);
  assert.equal(put.status, 201);
  await handleState(post('/character', mkCharacter('char-2', 'Second', 'active')), env);

  const got = await handleState(
    new Request('https://worker.test/state/character?id=char-1', { headers: { 'X-State-Token': 'test-token' } }),
    env,
  );
  assert.equal(got.status, 200);
  const character = await got.json();
  assert.equal(character.name, 'เสื้อผ้า & ของใช้');
  assert.equal(character.consentVersion, 'v1');

  const listed = await handleState(
    new Request('https://worker.test/state/characters?ownerId=u1', { headers: { 'X-State-Token': 'test-token' } }),
    env,
  );
  const listedBody = await listed.json();
  assert.equal(listedBody.characters.length, 2);
  assert.equal(listedBody.characters[0].id, 'char-2');

  // Soft-delete char-2: it must disappear from the list but stay fetchable.
  await handleState(post('/character', mkCharacter('char-2', 'Second', 'deleted', '2026-12-25T03:00:00Z')), env);
  const afterDelete = await handleState(
    new Request('https://worker.test/state/characters?ownerId=u1', { headers: { 'X-State-Token': 'test-token' } }),
    env,
  );
  const afterDeleteBody = await afterDelete.json();
  assert.equal(afterDeleteBody.characters.length, 1);
  assert.equal(afterDeleteBody.characters[0].id, 'char-1');

  const deletedRow = await handleState(
    new Request('https://worker.test/state/character?id=char-2', { headers: { 'X-State-Token': 'test-token' } }),
    env,
  );
  assert.equal(deletedRow.status, 200);
  const deletedBody = await deletedRow.json();
  assert.equal(deletedBody.status, 'deleted');
  assert.equal(deletedBody.deletedAt, '2026-12-25T03:00:00Z');
});

test('character with NULL consent columns returns null timestamps', async () => {
  const db = fakeDB();
  const env = stateEnv(db);
  await handleState(post('/character', {
    id: 'char-null', ownerId: 'u1', name: 'No Consent Yet', sourceUri: 'https://img/face.jpg',
    status: 'active', version: 1,
    consentVersion: '', consentAcceptedAt: null,
    createdAt: '2026-12-25T00:00:00Z', updatedAt: '2026-12-25T00:00:00Z', deletedAt: null,
  }), env);
  const res = await handleState(
    new Request('https://worker.test/state/character?id=char-null', { headers: { 'X-State-Token': 'test-token' } }),
    env,
  );
  assert.equal(res.status, 200);
  const body = await res.json();
  assert.equal(body.consentAcceptedAt, null);
  assert.equal(body.deletedAt, null);
});

test('provider-config returns new LLM tuning vars and enforces token', async () => {
  const env = {
    STATE_TOKEN: 'test-token',
    LLM_API_KEY: 'sk-secret',
    LLM_MODEL: 'deepseek-ai/deepseek-v4.1-flash-1214',
    LLM_SOCIAL_MODEL: 'google/gemini-2.5-flash',
    LLM_SOCIAL_API_KEY: 'sk-social',
    LLM_SOCIAL_BASE_URL: 'https://openrouter.ai/api/v1',
    LLM_SOCIAL_TEMPERATURE: '0.8',
    LLM_CREATIVE_REASONING_EFFORT: 'none',
    LLM_CREATIVE_MAX_THINKING_TOKENS: '0',
    OPENROUTER_API_KEY: 'sk-or-test',
    LLM_CREATIVE_API_KEY: 'sk-creative',
    LLM_CREATIVE_BASE_URL: 'https://openrouter.ai/api/v1',
    LLM_SOCIAL_REASONING_EFFORT: 'low',
    LLM_STORY_REASONING_EFFORT: 'low',
    LLM_STREAM: 'true',
    LLM_MAX_THINKING_TOKENS: '1024',
    LLM_TIMEOUT_SECONDS: '180',
    LLM_IDLE_TIMEOUT_SECONDS: '45',
    HF_IMAGE_MODEL: 'meta/muse-image-2.0/edit',
    HF_IMAGE_RESOLUTION: '2k',
  };
  const req = () => new Request('https://worker.test/provider-config', {
    headers: { 'X-State-Token': 'test-token' },
  });

  const res = await handleProviderConfig(req(), env);
  assert.equal(res.status, 200);
  const body = await res.json();
  assert.equal(body.llm.model, 'deepseek-ai/deepseek-v4.1-flash-1214');
  assert.equal(body.llm.socialModel, 'google/gemini-2.5-flash');
  assert.equal(body.llm.socialApiKey, 'sk-social');
  assert.equal(body.llm.socialBaseUrl, 'https://openrouter.ai/api/v1');
  assert.equal(body.llm.socialTemperature, '0.8');
  assert.equal(body.llm.creativeReasoningEffort, 'none');
  assert.equal(body.llm.creativeMaxThinkingTokens, '0');
  assert.equal(body.llm.openrouterApiKey, 'sk-or-test');
  assert.equal(body.llm.creativeApiKey, 'sk-creative');
  assert.equal(body.llm.creativeBaseUrl, 'https://openrouter.ai/api/v1');
  assert.equal(body.llm.socialReasoningEffort, 'low');
  assert.equal(body.llm.storyReasoningEffort, 'low');
  assert.equal(body.llm.polisherModel, undefined);
  assert.equal(body.llm.stream, 'true');
  assert.equal(body.llm.maxThinkingTokens, '1024');
  assert.equal(body.llm.timeoutSeconds, '180');
  assert.equal(body.llm.idleTimeoutSeconds, '45');
  assert.equal(body.higgsfield.imageModel, 'meta/muse-image-2.0/edit');
  assert.equal(body.higgsfield.imageResolution, '2k');

  // Invalid or missing token must be rejected.
  const bad = await handleProviderConfig(
    new Request('https://worker.test/provider-config', { headers: { 'X-State-Token': 'wrong' } }),
    env,
  );
  assert.equal(bad.status, 401);
  const missing = await handleProviderConfig(
    new Request('https://worker.test/provider-config'),
    env,
  );
  assert.equal(missing.status, 401);
});

test('getPricing returns active rates filtered by provider and model', async () => {
  const db = fakeDB();
  db._tables.pricing_rates.push(
    {
      id: 'happy-wan-r2v:480p:v1',
      provider: 'higgsfield',
      model: 'alibaba/happy-wan/reference-to-video',
      resolution: '480p',
      user_price_satang_sec: 200,
      cost_usd_micros_sec: 50000,
      markup_bps: 0,
      version: 'v1',
      is_active: 1,
      effective_from: '2026-12-27T00:00:00Z',
      effective_to: null,
      notes: '480p rate',
      updated_at: '2026-12-27T00:00:00Z',
    },
    {
      id: 'happy-wan-r2v:720p:v1',
      provider: 'higgsfield',
      model: 'alibaba/happy-wan/reference-to-video',
      resolution: '720p',
      user_price_satang_sec: 400,
      cost_usd_micros_sec: 100000,
      markup_bps: 0,
      version: 'v1',
      is_active: 1,
      effective_from: '2026-12-27T00:00:00Z',
      effective_to: null,
      notes: '720p rate',
      updated_at: '2026-12-27T00:00:00Z',
    },
    {
      id: 'happy-wan-r2v:720p:old',
      provider: 'higgsfield',
      model: 'alibaba/happy-wan/reference-to-video',
      resolution: '720p',
      user_price_satang_sec: 700,
      cost_usd_micros_sec: 100000,
      markup_bps: 0,
      version: 'v0',
      is_active: 0,
      effective_from: '2026-01-01T00:00:00Z',
      effective_to: '2026-12-26T23:59:59Z',
      notes: 'retired',
      updated_at: '2026-01-01T00:00:00Z',
    },
  );
  const res = await handleState(
    new Request(
      'https://worker.test/state/pricing?provider=higgsfield&model=alibaba/happy-wan/reference-to-video',
      { headers: { 'X-State-Token': 'test-token' } },
    ),
    stateEnv(db),
  );
  assert.equal(res.status, 200);
  const body = await res.json();
  assert.equal(body.rates.length, 2);
  const r480 = body.rates.find((r) => r.resolution === '480p');
  const r720 = body.rates.find((r) => r.resolution === '720p');
  assert.equal(r480.userPriceSatangSec, 200);
  assert.equal(r480.costUsdMicrosSec, 50000);
  assert.equal(r720.userPriceSatangSec, 400);
  assert.equal(r720.costUsdMicrosSec, 100000);
});

test('payment_intents upsert, lookups, and uniqueness enforcement', async () => {
  const db = fakeDB();
  const env = stateEnv(db);

  const createRes = await handleState(post('/payment-intent', {
    id: 'pay-1',
    userId: 'u1',
    amount: 10000,
    status: 'pending',
    provider: 'omise',
    gatewayRef: 'chrg_test_1',
    sourceId: 'src_test_1',
    qrImageUrl: 'https://api.omise.co/charges/chrg_test_1/documents/qr',
    expiresAt: '2026-12-27T12:00:00Z',
    idempotencyKey: 'idem-pay-1',
  }), env);
  assert.equal(createRes.status, 201);

  for (const qs of ['id=pay-1', 'chargeId=chrg_test_1', 'key=idem-pay-1']) {
    const getRes = await handleState(
      new Request('https://worker.test/state/payment-intent?' + qs, {
        headers: { 'X-State-Token': 'test-token' },
      }),
      env,
    );
    assert.equal(getRes.status, 200);
    const body = await getRes.json();
    assert.equal(body.id, 'pay-1');
    assert.equal(body.amount, 10000);
    assert.equal(body.status, 'pending');
    assert.equal(body.gatewayRef, 'chrg_test_1');
    assert.equal(body.expiresAt, '2026-12-27T12:00:00Z');
  }

  // Status update via upsert
  const updRes = await handleState(post('/payment-intent', {
    id: 'pay-1',
    userId: 'u1',
    amount: 10000,
    status: 'succeeded',
    provider: 'omise',
    gatewayRef: 'chrg_test_1',
    sourceId: 'src_test_1',
    qrImageUrl: 'https://api.omise.co/charges/chrg_test_1/documents/qr',
    expiresAt: '2026-12-27T12:00:00Z',
    idempotencyKey: 'idem-pay-1',
  }), env);
  assert.equal(updRes.status, 201);

  const afterRes = await handleState(
    new Request('https://worker.test/state/payment-intent?id=pay-1', {
      headers: { 'X-State-Token': 'test-token' },
    }),
    env,
  );
  assert.equal((await afterRes.json()).status, 'succeeded');

  // Duplicate idempotency key with different id returns 409
  const dupRes = await handleState(post('/payment-intent', {
    id: 'pay-2',
    userId: 'u1',
    amount: 10000,
    status: 'pending',
    idempotencyKey: 'idem-pay-1',
  }), env);
  assert.equal(dupRes.status, 409);

  // Missing amount or below minimum returns 400
  const lowRes = await handleState(post('/payment-intent', {
    id: 'pay-low',
    userId: 'u1',
    amount: 5000,
    status: 'pending',
  }), env);
  assert.equal(lowRes.status, 400);
});

test('provider-config exposes firebase and omise fields', async () => {
  const env = {
    STATE_TOKEN: 'test-token',
    FIREBASE_PROJECT_ID: 'my-fb-proj',
    OMISE_SECRET_KEY: 'skey_test_123',
    OMISE_WEBHOOK_SECRET: 'whsec_test_456',
  };
  const res = await handleProviderConfig(
    new Request('https://worker.test/provider-config', {
      headers: { 'X-State-Token': 'test-token' },
    }),
    env,
  );
  assert.equal(res.status, 200);
  const body = await res.json();
  assert.equal(body.firebase.projectId, 'my-fb-proj');
  assert.equal(body.omise.secretKey, 'skey_test_123');
  assert.equal(body.omise.webhookSecret, 'whsec_test_456');
});

test('voiceAudioUri on character and voiceAudioUrl on project round-trip', async () => {
  const db = fakeDB();
  const env = stateEnv(db);

  await handleState(post('/character', {
    id: 'char-voice', ownerId: 'u1', name: 'Voice Host', sourceUri: 'https://img/face.jpg',
    voiceAudioUri: 'https://cdn/voice.wav', status: 'active', version: 1,
    consentVersion: 'v1', consentAcceptedAt: '2026-12-28T00:00:00Z',
    createdAt: '2026-12-28T00:00:00Z', updatedAt: '2026-12-28T00:00:00Z', deletedAt: null,
  }), env);
  const cRes = await handleState(
    new Request('https://worker.test/state/character?id=char-voice', {
      headers: { 'X-State-Token': 'test-token' },
    }),
    env,
  );
  assert.equal(cRes.status, 200);
  const cBody = await cRes.json();
  assert.equal(cBody.voiceAudioUri, 'https://cdn/voice.wav');

  await handleState(post('/project', {
    id: 'proj-voice', ownerId: 'u1', productTitle: 'Serum', status: 'draft',
    voiceAudioUrl: 'https://cdn/narrator.wav',
    createdAt: '2026-12-28T00:00:00Z', updatedAt: '2026-12-28T00:00:00Z',
  }), env);
  const pRes = await handleState(
    new Request('https://worker.test/state/project?id=proj-voice', {
      headers: { 'X-State-Token': 'test-token' },
    }),
    env,
  );
  assert.equal(pRes.status, 200);
  const pBody = await pRes.json();
  assert.equal(pBody.voiceAudioUrl, 'https://cdn/narrator.wav');
});

test('putProject and putCharacter fall back on SQLite "has no column named" error', async () => {
  const db = fakeDB();
  const basePrepare = db.prepare.bind(db);
  db.prepare = (sql) => {
    const stmt = basePrepare(sql);
    if (sql.includes('INSERT INTO projects') && sql.includes('voice_audio_url')) {
      return {
        bind() { return this; },
        async run() {
          throw new Error('D1_ERROR: table projects has no column named voice_audio_url: SQLITE_ERROR');
        },
      };
    }
    if (sql.includes('INSERT INTO character_assets') && sql.includes('voice_audio_uri')) {
      return {
        bind() { return this; },
        async run() {
          throw new Error('D1_ERROR: table character_assets has no column named voice_audio_uri: SQLITE_ERROR');
        },
      };
    }
    return stmt;
  };
  const env = stateEnv(db);

  const pRes = await handleState(post('/project', {
    id: 'proj-legacy', ownerId: 'u1', productTitle: 'Skirt', status: 'draft',
    voiceAudioUrl: 'https://cdn/narrator.wav',
    createdAt: '2026-12-31T00:00:00Z', updatedAt: '2026-12-31T00:00:00Z',
  }), env);
  assert.equal(pRes.status, 201);

  const cRes = await handleState(post('/character', {
    id: 'char-legacy', ownerId: 'u1', name: 'Host', sourceUri: 'https://img/face.jpg',
    voiceAudioUri: 'https://cdn/voice.wav', status: 'active', version: 1,
    consentVersion: 'v1', consentAcceptedAt: '2026-12-31T00:00:00Z',
    createdAt: '2026-12-31T00:00:00Z', updatedAt: '2026-12-31T00:00:00Z', deletedAt: null,
  }), env);
  assert.equal(cRes.status, 201);
});

test('handleState returns 500 JSON on unexpected D1 error instead of throwing', async () => {
  const db = fakeDB();
  db.prepare = () => ({
    bind() { return this; },
    async run() {
      throw new Error('D1_ERROR: database temporarily locked');
    },
  });
  const env = stateEnv(db);

  const res = await handleState(post('/project', {
    id: 'proj-err', ownerId: 'u1', productTitle: 'Skirt', status: 'draft',
  }), env);
  assert.equal(res.status, 500);
  const body = await res.json();
  assert.equal(body.error.code, 'internal_error');
  assert.match(body.error.message, /database temporarily locked/);
});

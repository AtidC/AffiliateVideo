import { test } from 'node:test';
import assert from 'node:assert/strict';
import { handleLookup } from '../src/index.js';

function fakeDB(rows) {
  return {
    prepare(sql) {
      return {
        bind(...args) {
          return {
            async first() {
              if (sql.includes('shopid = ?')) {
                return rows.find((r) => r.shopid === args[0] && r.itemid === args[1]) ?? null;
              }
              return rows.find((r) => r.itemid === args[0]) ?? null;
            },
          };
        },
      };
    },
  };
}

const rows = [
  { shopid: 100, itemid: 200, payload_json: JSON.stringify({ title: 'Serum', images: ['https://img/1.jpg'] }) },
];

test('lookup by shopid and itemid', async () => {
  const req = new Request('https://worker.test/lookup?shopid=100&itemid=200');
  const res = await handleLookup(req, { DB: fakeDB(rows) });
  assert.equal(res.status, 200);
  const body = await res.json();
  assert.equal(body.source, 'shopee_product_feed');
  assert.equal(body.payload.title, 'Serum');
});

test('lookup by itemid only', async () => {
  const req = new Request('https://worker.test/lookup?itemid=200');
  const res = await handleLookup(req, { DB: fakeDB(rows) });
  assert.equal(res.status, 200);
  assert.equal((await res.json()).shopid, 100);
});

test('not found returns 404', async () => {
  const req = new Request('https://worker.test/lookup?itemid=999');
  const res = await handleLookup(req, { DB: fakeDB(rows) });
  assert.equal(res.status, 404);
});

test('invalid itemid returns 400', async () => {
  const req = new Request('https://worker.test/lookup?itemid=abc');
  const res = await handleLookup(req, { DB: fakeDB(rows) });
  assert.equal(res.status, 400);
});

test('token enforced when configured', async () => {
  const env = { DB: fakeDB(rows), LOOKUP_TOKEN: 'secret' };
  const noToken = await handleLookup(new Request('https://worker.test/lookup?itemid=200'), env);
  assert.equal(noToken.status, 401);
  const withToken = await handleLookup(
    new Request('https://worker.test/lookup?itemid=200', { headers: { 'X-Lookup-Token': 'secret' } }),
    env,
  );
  assert.equal(withToken.status, 200);
});

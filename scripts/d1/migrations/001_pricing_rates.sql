-- Configurable video generation pricing & provider cost table.
-- All money values use integer units (no floating point):
--   user_price_satang_sec : THB satang per output second (200 = 2.00 THB/sec, 400 = 4.00 THB/sec)
--   cost_usd_micros_sec   : USD micro-dollars per output second ($1.00 = 1,000,000; 50000 = $0.05/sec, 100000 = $0.10/sec)

CREATE TABLE IF NOT EXISTS pricing_rates (
  id                    TEXT NOT NULL PRIMARY KEY,
  provider              TEXT NOT NULL,
  model                 TEXT NOT NULL,
  resolution            TEXT NOT NULL,
  user_price_satang_sec INTEGER NOT NULL CHECK (user_price_satang_sec > 0),
  cost_usd_micros_sec   INTEGER NOT NULL CHECK (cost_usd_micros_sec >= 0),
  markup_bps            INTEGER NOT NULL DEFAULT 0 CHECK (markup_bps >= 0),
  version               TEXT NOT NULL,
  is_active             INTEGER NOT NULL DEFAULT 1 CHECK (is_active IN (0, 1)),
  effective_from        TEXT NOT NULL,
  effective_to          TEXT,
  notes                 TEXT NOT NULL DEFAULT '',
  created_at            TEXT NOT NULL,
  updated_at            TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_pricing_rates_lookup
ON pricing_rates(provider, model, resolution, is_active, effective_from);

INSERT OR IGNORE INTO pricing_rates (
  id, provider, model, resolution,
  user_price_satang_sec, cost_usd_micros_sec, markup_bps,
  version, is_active, effective_from, effective_to, notes,
  created_at, updated_at
) VALUES
  (
    'happy-wan-r2v:480p:v1',
    'higgsfield',
    'alibaba/happy-wan/reference-to-video',
    '480p',
    200,
    50000,
    0,
    'v1',
    1,
    '2026-12-27T00:00:00Z',
    NULL,
    'User price 2 THB/sec; Higgsfield cost $0.05/sec',
    '2026-12-27T00:00:00Z',
    '2026-12-27T00:00:00Z'
  ),
  (
    'happy-wan-r2v:720p:v1',
    'higgsfield',
    'alibaba/happy-wan/reference-to-video',
    '720p',
    400,
    100000,
    0,
    'v1',
    1,
    '2026-12-27T00:00:00Z',
    NULL,
    'User price 4 THB/sec; Higgsfield cost $0.10/sec',
    '2026-12-27T00:00:00Z',
    '2026-12-27T00:00:00Z'
  );

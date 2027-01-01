-- AffiliateVideo app state schema (wallet, creative plans, generation runs).
-- All money values are integer satang. Timestamps are RFC3339 UTC strings.

CREATE TABLE IF NOT EXISTS wallets (
  user_id   TEXT NOT NULL PRIMARY KEY,
  available INTEGER NOT NULL DEFAULT 0 CHECK (available >= 0),
  reserved  INTEGER NOT NULL DEFAULT 0 CHECK (reserved >= 0),
  updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS wallet_transactions (
  id              TEXT NOT NULL PRIMARY KEY,
  user_id         TEXT NOT NULL,
  type            TEXT NOT NULL CHECK (type IN ('topup','reserve','capture','release','refund','adjustment')),
  amount          INTEGER NOT NULL, -- signed: positive credits, negative debits
  reference_id    TEXT NOT NULL,
  idempotency_key TEXT,
  description     TEXT NOT NULL,
  created_at      TEXT NOT NULL
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_wallet_tx_idem
ON wallet_transactions(idempotency_key)
WHERE idempotency_key IS NOT NULL AND idempotency_key != '';

CREATE INDEX IF NOT EXISTS idx_wallet_tx_user
ON wallet_transactions(user_id, created_at);

CREATE TABLE IF NOT EXISTS creative_plans (
  project_id     TEXT NOT NULL,
  revision       INTEGER NOT NULL,
  plan_json      TEXT NOT NULL, -- full domain.CreativePlan as JSON
  status         TEXT NOT NULL CHECK (status IN ('draft','approved')),
  created_at     TEXT NOT NULL,
  PRIMARY KEY (project_id, revision)
);

CREATE TABLE IF NOT EXISTS creative_components (
  project_id TEXT NOT NULL,
  kind       TEXT NOT NULL,
  version    INTEGER NOT NULL,
  content    TEXT NOT NULL,
  updated_at TEXT NOT NULL,
  PRIMARY KEY (project_id, kind, version)
);

CREATE TABLE IF NOT EXISTS generation_runs (
  id              TEXT NOT NULL PRIMARY KEY,
  project_id      TEXT NOT NULL,
  owner_id        TEXT NOT NULL,
  plan_revision   INTEGER NOT NULL,
  estimate        INTEGER NOT NULL,
  reserved        INTEGER NOT NULL,
  actual          INTEGER NOT NULL DEFAULT 0,
  status          TEXT NOT NULL,
  idempotency_key TEXT,
  request_json    TEXT NOT NULL, -- ConfirmRequest needed for scene retry
  outstanding     INTEGER NOT NULL DEFAULT 0,
  reconciled      INTEGER NOT NULL DEFAULT 0,
  created_at      TEXT NOT NULL,
  updated_at      TEXT NOT NULL
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_runs_idem
ON generation_runs(idempotency_key)
WHERE idempotency_key IS NOT NULL AND idempotency_key != '';

CREATE INDEX IF NOT EXISTS idx_runs_owner
ON generation_runs(owner_id, created_at);

CREATE TABLE IF NOT EXISTS generation_scenes (
  id              TEXT NOT NULL PRIMARY KEY,
  run_id          TEXT NOT NULL REFERENCES generation_runs(id),
  scene_id        TEXT NOT NULL,
  provider_job_id TEXT,
  status          TEXT NOT NULL,
  output_uri      TEXT,
  duration_sec    INTEGER NOT NULL,
  actual_cost     INTEGER NOT NULL DEFAULT 0,
  error_message   TEXT,
  updated_at      TEXT NOT NULL,
  UNIQUE (run_id, scene_id)
);

CREATE INDEX IF NOT EXISTS idx_scenes_run
ON generation_scenes(run_id);

CREATE TABLE IF NOT EXISTS projects (
  id                    TEXT NOT NULL PRIMARY KEY,
  owner_id              TEXT NOT NULL,
  product_url           TEXT,
  product_title         TEXT,
  thumbnail_url         TEXT,
  reference_images_json TEXT,
  brief                 TEXT,
  format                TEXT,
  character_id          TEXT,
  voice_audio_url       TEXT,
  status                TEXT NOT NULL,
  latest_plan_revision  INTEGER,
  latest_run_id         TEXT,
  created_at            TEXT NOT NULL,
  updated_at            TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_projects_owner
ON projects(owner_id, updated_at);

CREATE TABLE IF NOT EXISTS character_assets (
  id                 TEXT NOT NULL PRIMARY KEY,
  owner_id           TEXT NOT NULL,
  name               TEXT NOT NULL,
  source_uri         TEXT NOT NULL,
  voice_audio_uri    TEXT,
  status             TEXT NOT NULL,
  version            INTEGER NOT NULL,
  consent_version    TEXT,
  consent_accepted_at TEXT,
  created_at         TEXT NOT NULL,
  updated_at         TEXT NOT NULL,
  deleted_at         TEXT
);

CREATE INDEX IF NOT EXISTS idx_characters_owner
ON character_assets(owner_id, created_at);

-- Configurable video generation pricing & provider cost table.
-- user_price_satang_sec : THB satang/sec (200 = 2.00 THB/sec, 400 = 4.00 THB/sec)
-- cost_usd_micros_sec   : USD micro-dollars/sec (50000 = $0.05/sec, 100000 = $0.10/sec)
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

-- Payment intents for Omise PromptPay top-ups.
-- All money values are integer satang (minimum ฿100 = 10000 satang).
CREATE TABLE IF NOT EXISTS payment_intents (
  id                 TEXT NOT NULL PRIMARY KEY,
  user_id            TEXT NOT NULL,
  amount_satang      INTEGER NOT NULL CHECK (amount_satang >= 10000),
  status             TEXT NOT NULL CHECK (status IN ('pending','succeeded','failed','expired')),
  provider           TEXT NOT NULL DEFAULT 'omise',
  provider_charge_id TEXT,
  provider_source_id TEXT,
  qr_image_url       TEXT,
  expires_at         TEXT,
  idempotency_key    TEXT,
  created_at         TEXT NOT NULL,
  updated_at         TEXT NOT NULL
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_payment_intents_idem
ON payment_intents(idempotency_key)
WHERE idempotency_key IS NOT NULL AND idempotency_key != '';

CREATE UNIQUE INDEX IF NOT EXISTS idx_payment_intents_charge
ON payment_intents(provider_charge_id)
WHERE provider_charge_id IS NOT NULL AND provider_charge_id != '';

CREATE INDEX IF NOT EXISTS idx_payment_intents_user
ON payment_intents(user_id, created_at);

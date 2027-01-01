-- Migration 002: payment_intents for Omise PromptPay top-ups.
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

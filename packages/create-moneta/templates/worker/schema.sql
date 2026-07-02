CREATE TABLE IF NOT EXISTS subscriptions (
  id TEXT PRIMARY KEY, customer TEXT NOT NULL, currency TEXT NOT NULL, lines TEXT NOT NULL,
  interval_seconds INTEGER NOT NULL, next_due_at INTEGER NOT NULL,
  lease_owner TEXT, lease_until INTEGER, attempts INTEGER NOT NULL DEFAULT 0,
  status TEXT NOT NULL DEFAULT 'active');
CREATE INDEX IF NOT EXISTS idx_sub_due ON subscriptions(status, next_due_at);
CREATE TABLE IF NOT EXISTS ledger (
  subscription TEXT NOT NULL, period_start INTEGER NOT NULL, amount INTEGER NOT NULL,
  status TEXT NOT NULL, provider_ref TEXT, charged_at INTEGER NOT NULL,
  PRIMARY KEY (subscription, period_start));

-- You own the store. Webhooks populate it; check() reads the plan from it.
CREATE TABLE IF NOT EXISTS subscriptions (
  customer        TEXT PRIMARY KEY,
  product_key     TEXT,
  subscription_id TEXT
);

# Self-managed billing on Cloudflare Workers

Run recurring subscriptions on a **pure gateway** — charge saved cards on your own
schedule and skip Stripe Billing's ~0.5–0.8% fee. At **$3,000 MRR** that fee is
~**$21/month**; this runs on Cloudflare's free tier, so it pays for itself
immediately.

A single Worker:

- **Cron Trigger → `scheduled()`** runs one engine tick: claim due subscriptions
  from **D1**, rate each period (per-unit / tiered / metered), **charge off-session**
  via Stripe, and record the outcome in an idempotent ledger.
- **`fetch()`** registers subscriptions, serves the ledger, and ingests Stripe
  webhooks (verified via `@monetakit/sdk`).

No server, no ops. The engine (`@monetakit/engine`) is the TS twin of the Go
`planfiled` daemon — same rating math, kept in lockstep by shared conformance
vectors, so the numbers match Stripe.

## Deploy

```bash
npm install
wrangler d1 create monetakit-billing          # paste the database_id into wrangler.jsonc
npm run migrate                                # create the tables (schema.sql)
wrangler secret put STRIPE_API_KEY             # test mode to start
wrangler secret put STRIPE_WEBHOOK_SECRET
wrangler deploy
```

## Register a subscription

`customer` is the Stripe customer (its default saved card is charged), or
`"cus_x:pm_y"` for a specific method. `lines` is the billing template.

```bash
curl -X POST https://<your-worker>/subscriptions -d '{
  "id": "sub_alice",
  "customer": "cus_123",
  "currency": "usd",
  "intervalSeconds": 2592000,
  "nextDueAt": 1735689600,
  "lines": [{ "key": "pro", "price": { "amount": 2000 }, "quantity": 1 }]
}'

curl -X POST https://<your-worker>/tick                 # or wait for the cron
curl https://<your-worker>/subscriptions/sub_alice/ledger
```

## Honest scope

Self-managing billing is **not a full Stripe Billing replacement** — the saved $21
isn't pure profit, you take on some billing logic:

- **Dunning is built in**: a declined charge is retried on a backoff schedule
  (default 1d/3d/5d), and the subscription is marked `past_due` once the schedule
  is exhausted — configure it with `tick(..., { retrySchedule })`. A `notify` hook
  fires on `past_due` / `recovered` (and `charged` / `failed` / `skipped`) so you
  can email or downgrade — see `scheduled()` in `src/index.ts`.
- **SCA / 3-D Secure**: an off-session charge on a card that needs authentication
  fails and can't be recovered off-session — it needs an on-session flow you build.
  Low exposure for US cards, high for EU.
- **Invoicing / tax / proration / customer portal**: Stripe Billing has these;
  this doesn't (the ledger is the invoice basis).

Best for **saved-card recurring charges with low SCA exposure** where you want the
fee savings *and* to own your billing data. Start in Stripe **test mode**.

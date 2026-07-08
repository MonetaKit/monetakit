# Conformance vectors

Language-neutral test vectors that every implementation must satisfy, so behavior
agrees bit-for-bit across languages and adapters. Go is the reference for money
semantics (the rater is live-verified against Stripe invoices); the TS twins are
certified ports held to these files.

- **`rating/`** — price version + quantity (licensed) or usage+formula (metered)
  → amount. Consumers: `rating/conformance_test.go` (Go, reference) and
  `packages/engine/test/conformance.test.ts` (TS).
- **`gateway/`** — off-session charge classification: canned PSP responses →
  ChargeResult, or a thrown system fault. Only an error carrying a
  `payment_intent` is a decline (consumes a dunning attempt). Consumers:
  `adapters/stripe/stripe_gateway_conformance_test.go` (Go) and
  `packages/engine/test/stripe_conformance.test.ts` (TS).
- **`webhooks/`** — Stripe event → the neutral `WebhookEvent` (type mapping,
  customer/subscription extraction, the `pac.key` priceKey scan). `events/` holds
  real captured events (also driving the Go replay/drift tests). Signature
  verification stays per-language. Consumers:
  `adapters/stripe/stripe_webhook_conformance_test.go` (Go) and
  `packages/sdk/test/webhook_conformance.test.ts` (TS).
- **`entitlements/`** — `check(plan, customer, feature) → CheckResult` (the TS SDK
  is the reference impl). Consumers: `packages/sdk/test/conformance.test.ts` (TS,
  reference) and `entitlements/conformance_test.go` (Go); future generated SDKs
  (Ruby/PHP/Python/…) must run these too.
- **`adapters/`** *(planned)* — scenarios each PSP adapter must pass via the
  `adapterkit` conformance harness.

Vectors are plain JSON so any language can load them. Adding a behavior means adding
a vector here first — the CI **vector-first guard** (`scripts/conformance-guard.sh`)
fails a change that touches behavior-defining source without touching `conformance/`.
For a pure refactor with no behavior change, escape it with `[no-conformance]` in a
commit message (or the `no-conformance` PR label).

`rating/fuzz-corpus.jsonl` is machine-generated: `make fuzz-corpus` random-samples
price/quantity cases, rates them with the Go reference, and writes the corpus that
both raters replay — catching rounding/tier disagreements the hand-written vectors
don't reach.

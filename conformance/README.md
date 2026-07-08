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
- **`entitlements/`** — `check(plan, customer, feature) → CheckResult`. Consumer:
  the reference TS SDK (`@monetakit/sdk`); future generated SDKs
  (Go/Ruby/PHP/Python/…) must run these too.
- **`adapters/`** — scenarios each PSP adapter must pass via the `adapterkit`
  conformance harness. PromptPay ships the first vectors (`adapters/promptpay/`).

Vectors are plain JSON so any language can load them. Adding a behavior means adding
a vector here first.

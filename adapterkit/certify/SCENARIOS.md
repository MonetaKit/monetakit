# Adapter certification — scenario catalog

`certify.Run` derives an adapter's battery from the capabilities it declares:
**declaration is the standard, the standard is the test.** This file is the
shared vocabulary between adapter authors and reviewers — "you're missing
CHG-03" is actionable; "needs more tests" is not.

Two kinds of checks:

- **Laws** — invariants the harness asserts with no fixture needed.
- **Scenarios** — named wire fixtures the ADAPTER supplies (canned PSP
  responses in its scenarios file); the harness owns the assertions.

## Laws (automatic)

| Law | Applies | Invariant |
|---|---|---|
| `CAP-ENUM` | always | declared capabilities use the schema vocabulary (recurringEngine, tieredPricing, chargeModes, currency keys/bounds) |
| `CAP-USAGE` | always | `usageMetering` ⇔ implements `UsageReporter` — no silent or phantom capability |
| `CAT-NOOP` | `hasCatalog: false` | `Read` returns an empty state without error; `Diff` yields no changes; no network |
| `WHK-CLOSED` | implements `WebhookParser` | a bogus signature/secret errors — signed rails fail verification, unsigned rails refuse to pretend |
| `CUR-REJECT` | `currencies` declared | a charge in an undeclared currency errors BEFORE any wire call |
| `SCN-REQUIRED` | always | every scenario the capabilities demand is present in the fixture file |
| `NET-QUIET` | always | the wire-free laws above triggered no network traffic |

## Scenarios (adapter-supplied fixtures)

| ID | Required when | Harness-owned invariant |
|---|---|---|
| `CHG-01` immediate success | always | no error; `status "succeeded"`; non-empty `providerRef` |
| `CHG-02` async accepted | optional | no error; `status "pending"` |
| `CHG-03` business decline | always | **no error**; `status "failed"` — a decline consumes a dunning attempt; it is a result, not an exception |
| `CHG-04` transport failure | always | **an error** — rate limits / 5xx must reach the scheduler's lease-retry path, never dunning |
| `PSH-01` push charge | `chargeModes` includes `push` | no error; `pending`; populated `Action{type, value}` |
| `WHK-PAID` inbound payment | optional (recommended for push rails) | `type "paid"` with `paymentRef` + `amount` + `currency` set together |
| `WHK-IGNORED` unrecognized event | optional (recommended with `WebhookParser`) | `type "ignored"`, no error — unknown events must not break the webhook endpoint |

## Fixture file shape

```json
{
  "scenarios": [
    {
      "id": "CHG-01",
      "charge": { "token": "cus_1:pm_1", "amount": 1250, "currency": "usd", "idempotencyKey": "sub_1:1700000000:0" },
      "responses": {
        "/v1/payment_intents": { "status": 200, "body": { "id": "pi_ok", "status": "succeeded" } }
      }
    },
    {
      "id": "WHK-IGNORED",
      "webhook": { "payload": { "type": "price.updated" }, "signature": "...", "secret": "..." }
    }
  ]
}
```

`responses` maps request paths to canned replies on a harness-owned test
server; `Target.New` receives its base URL. Requests to paths without a canned
reply get a 500 — an adapter that calls unexpected endpoints fails its own
scenario.

## What certification does NOT cover (v1)

- **Catalog laws for `hasCatalog: true`** (apply idempotence, version chains,
  archive-never-delete) — exercised by the adapter's own apply tests until the
  harness grows a catalog battery.
- **Idempotent-replay wire semantics** (`CHG-05`, reserved) — needs an
  injectable clock/nonce to compare wire requests; verify in the sandbox for
  now and document the PSP's duplicate-key behavior in the adapter README.
- **Amount bounds at charge time** — bounds are declared in
  `Capabilities.Currencies` and enforced centrally (plan-time `Negotiate`;
  engine-side checks to follow), NOT per adapter.
- **Live sandbox runs** — keep an opt-in, env-gated test (see
  contrib's `adapters/paypay/live_test.go`) and date-stamp the run in the
  adapter README.

# PromptPay one-time adapter — design

**Date:** 2026-07-08
**Status:** Approved (design), pending implementation plan
**Scope:** The first Thailand beachhead deliverable — a `promptpay` adapter that accepts **one-time** PromptPay payments. No subscriptions, no engine changes, no live PSP wiring, no card vaulting.

## Context & motivation

MonetaKit's strategy is to win Thailand as a beachhead. PromptPay is Thailand's dominant national payment rail (QR push payments, analogous to PIX/UPI), so PromptPay support is the wedge. This spec is the first, tightly-scoped slice of that: **one-time** payments only.

PromptPay is a **push** rail — the customer scans a QR and pushes money — not a **pull** rail. There is no vaulted instrument to charge off-session. This is deliberately the opposite of the self-managed subscription engine's model (`engine.Gateway.Charge(token, ...)` against a saved method), and that mismatch is the point: as the third adapter (after Stripe and the PayPal stub), PromptPay is the Rule-of-Three that forces PSP-specific ("Stripe-ism") assumptions out of the shared `adapterkit` contract.

Confirmed technical facts (from repo inspection):
- `adapterkit.Capabilities` already models `recurringEngine: "none"` and `hasCatalog: false`; `Negotiate()` already forces self-managed mode when there's no native engine. The contract is already capability-gated.
- `adapterkit.ChargeResult.Status` already allows `"pending"` (async callback), and `WebhookParser` already exists. The repo is already leaning toward async/push, but the result carries no field for a "next action" (the QR), and `WebhookEvent.Type` is subscription-flavored.

## Non-goals (explicit)

- Subscriptions / recurring billing on PromptPay (a separate future slice would add an "invoice-push / collect-by-reminder" engine mode).
- Any change to `engine/`, `scheduler/`, `store/`, or `rating/`.
- Wiring a live acquirer (Omise / GBPrimePay / bank) for settlement webhooks — the confirmation port is *designed and fixture-tested*, not connected to a real PSP.
- Card vaulting (`Vault`) for PromptPay.

## Architecture

New package `adapters/promptpay/` (an **official-tier** adapter, installed on demand, same shape as `adapters/paypal/`). Plus two **additive, non-breaking** changes to the shared `adapterkit` contract.

```
one-time payment flow:
  app --Charge(ref, amount)--> promptpay adapter
      <-- ChargeResult{ Status: "pending", ProviderRef, Action: <QR payload> }
  customer scans QR, pushes money via their bank app
  acquirer --webhook--> promptpay.ParseWebhook --> WebhookEvent{ Type: "paid", ... }
      app reconciles: pending -> paid
```

### Component 1 — PromptPay QR payload generator (the heart)

A pure, offline, deterministic function. No credentials, no network. This is the primary unit of value and the most testable.

- Format: EMVCo Merchant-Presented QR (MPQR), TLV (tag / length / value) encoding.
- PromptPay specifics: Application ID `A000000677010111`; Merchant Account Information (tag 29) carrying a proxy — mobile number, national ID (13 digits), or e-wallet ID; point-of-initiation dynamic (amount present) vs static; country `TH`; transaction currency `764` (THB); transaction amount; CRC16-CCITT (`0x1021`, init `0xFFFF`) checksum as the final tag `63`.
- Input: `{ proxyType, proxyValue, amount (smallest unit, satang) }` → output: the QR string.
- Verified against known reference vectors (Bank of Thailand spec + widely-published community test values).

**What it does:** turns a merchant PromptPay proxy + amount into a scannable QR string.
**How you use it:** call it from `Charge`; also exportable for callers that only want the QR.
**Depends on:** nothing (stdlib only).

### Component 2 — additive `adapterkit` contract changes (the Rule-of-Three payoff)

These are the *only* changes to shared code. Both are additive; Stripe/PayPal adapters leave the new field zero-valued and are unaffected.

1. `ChargeResult` grows an optional field to carry a "next action" — the QR payload / payment link a push PSP returns instead of a synchronous settle. Working name: `Action` (a small struct `{ Type string; Value string }`, e.g. `{Type:"promptpay_qr", Value:"<emv payload>"}`), or the simpler `QR string`. Final naming decided in the plan; card PSPs return it nil/empty.
2. `WebhookEvent.Type` gains a one-time inbound-payment value `"paid"` (existing values are subscription-flavored: `subscribed/updated/canceled/payment_failed/ignored`). Carries `Customer`, a payment/charge ref, and amount.

### Component 3 — the `PaymentProvider` implementation

`adapters/promptpay/promptpay.go`, mirroring the `paypal` stub's shape:

- `Name() => "promptpay"`.
- `Capabilities()` from `capability.json`: `recurringEngine: none`, `hasCatalog: false`, `immutablePrices: false`, `usageMetering: false`, `nativeEntitlements: false`, `apiCreatablePlans: false`, `tieredPricing: "none"`, `multiPhase: false`.
- `Charge(token, amount, opts)`: `token` is the merchant/customer reference (NOT a vaulted card). Generates the QR via Component 1, returns `ChargeResult{ Status: "pending", ProviderRef: <generated charge id>, Action: <qr> }`. Never returns `succeeded` synchronously — PromptPay confirmation is always async.
- `Vault(...)`: returns a clear "not supported" error (PromptPay one-time has nothing to vault).
- `Read/Diff/Apply`: no-ops (no catalog), matching the self-managed pattern — `Read` returns empty `CanonicalState`, `Diff` returns an empty plan, `Apply` an empty result.
- Implements `WebhookParser`: parses a documented acquirer inbound-payment webhook shape into `WebhookEvent{ Type: "paid", ... }`. First slice validates against local fixtures, not a live PSP.
- `capability.json` alongside the package, mirroring `adapters/stripe|paypal`.

### Component 4 — conformance

`conformance/adapters/promptpay/` (the `adapters/` conformance dir is currently "planned" per `conformance/README.md`):
- QR vectors: `{proxy, amount} -> expected QR string`.
- A one-time-charge scenario: `Charge` yields `pending` + a non-empty `Action`; a fixture webhook parses to a `paid` event.

## Error handling

- Invalid proxy (bad mobile/national-ID/e-wallet format) or out-of-range amount → error from the generator, surfaced by `Charge` as a transport error (not a `failed` ChargeResult — nothing was attempted).
- Malformed / signature-invalid webhook → error from `ParseWebhook` (signature handling documented; real crypto deferred to the live-acquirer slice, consistent with the repo rule "never roll your own crypto — use the PSP's official verification").
- `Vault` → explicit not-supported error.

## Testing

- Unit: QR generator against reference vectors (TLV structure, CRC16, dynamic vs static, each proxy type); `Charge` returns `pending` + populated `Action`; `Vault` errors; catalog no-ops.
- Conformance: the vectors in Component 4, wired into the (new) `adapters/` conformance harness.
- Regression: Stripe/PayPal adapters still compile and pass with the additive `ChargeResult`/`WebhookEvent` changes (zero-valued new field).

## Follow-up slices (out of scope here, for the roadmap)

1. Wire a live acquirer (Omise/GBPrimePay) for real settlement webhooks + signature verification.
2. "Invoice-push" subscription mode in the engine (per-period QR + notify-hook reminder + webhook reconcile) — subscriptions on push rails.
3. Conformance-as-certification so a Thai PSP can self-certify its adapter.

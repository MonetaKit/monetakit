import { test } from "node:test";
import assert from "node:assert/strict";
import { stripeGateway } from "../src/stripe.ts";

test("stripeGateway charges off_session with a specific PM + idempotency key", async () => {
  let seen: any;
  const fakeFetch = (async (url: string, init: any) => {
    seen = { url, init };
    return { ok: true, json: async () => ({ id: "pi_1", status: "succeeded" }) };
  }) as unknown as typeof fetch;

  const gw = stripeGateway("sk_test", fakeFetch);
  const r = await gw({ customer: "cus_1:pm_1", amount: 1250, currency: "usd", idempotencyKey: "sub:100", description: "period" });

  assert.equal(r.status, "succeeded");
  assert.equal(r.providerRef, "pi_1");
  assert.equal(seen.url, "https://api.stripe.com/v1/payment_intents");
  const body = seen.init.body as URLSearchParams;
  assert.equal(body.get("amount"), "1250");
  assert.equal(body.get("customer"), "cus_1");
  assert.equal(body.get("payment_method"), "pm_1");
  assert.equal(body.get("off_session"), "true");
  assert.equal(body.get("confirm"), "true");
  assert.equal(seen.init.headers["Idempotency-Key"], "sub:100");
});

test("stripeGateway resolves the customer's default PM for a customer-only token", async () => {
  const urls: string[] = [];
  const fakeFetch = (async (url: string) => {
    urls.push(url);
    if (url.includes("/customers/")) {
      return { ok: true, json: async () => ({ invoice_settings: { default_payment_method: "pm_def" } }) };
    }
    return { ok: true, json: async () => ({ id: "pi_2", status: "succeeded" }) };
  }) as unknown as typeof fetch;

  const gw = stripeGateway("sk_test", fakeFetch);
  const r = await gw({ customer: "cus_1", amount: 500, currency: "usd", idempotencyKey: "k" });
  assert.equal(r.status, "succeeded");
  assert.ok(urls.some((u) => u.includes("/customers/cus_1")));
});

test("stripeGateway reports a decline as failed (not thrown)", async () => {
  const fakeFetch = (async () => ({
    ok: false,
    json: async () => ({ error: { code: "card_declined", payment_intent: { id: "pi_dead" } } }),
  })) as unknown as typeof fetch;

  const gw = stripeGateway("sk_test", fakeFetch);
  const r = await gw({ customer: "cus_1:pm", amount: 500, currency: "usd", idempotencyKey: "k" });
  assert.equal(r.status, "failed");
  assert.equal(r.providerRef, "pi_dead");
});

// Only an error carrying a PaymentIntent is a decline. Everything else is a system
// fault that must throw (scheduler lease-retry), never "failed" (dunning) — else a
// transient Stripe outage would freeze healthy subscriptions past_due. Mirrors the
// Go adapter: adapters/stripe/stripe.go Charge.
test("stripeGateway throws on a non-decline error (rate limit / 5xx), not failed", async () => {
  const fakeFetch = (async () => ({
    ok: false,
    status: 429,
    json: async () => ({ error: { type: "rate_limit_error", message: "Too many requests" } }),
  })) as unknown as typeof fetch;

  const gw = stripeGateway("sk_test", fakeFetch);
  await assert.rejects(
    gw({ customer: "cus_1:pm", amount: 500, currency: "usd", idempotencyKey: "k" }),
    /Too many requests/,
  );
});

test("stripeGateway throws when the customer lookup fails (no charge attempted)", async () => {
  const urls: string[] = [];
  const fakeFetch = (async (url: string) => {
    urls.push(url);
    return { ok: false, status: 404, json: async () => ({ error: { message: "No such customer" } }) };
  }) as unknown as typeof fetch;

  const gw = stripeGateway("sk_test", fakeFetch);
  await assert.rejects(
    gw({ customer: "cus_gone", amount: 500, currency: "usd", idempotencyKey: "k" }),
    /No such customer/,
  );
  assert.ok(!urls.some((u) => u.includes("/payment_intents")));
});

test("stripeGateway throws when the customer has no default payment method", async () => {
  const fakeFetch = (async () => ({
    ok: true,
    json: async () => ({ invoice_settings: {} }),
  })) as unknown as typeof fetch;

  const gw = stripeGateway("sk_test", fakeFetch);
  await assert.rejects(
    gw({ customer: "cus_1", amount: 500, currency: "usd", idempotencyKey: "k" }),
    /no default payment method/,
  );
});

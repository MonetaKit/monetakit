import type { Gateway } from "./engine.ts";

// stripeGateway charges a saved payment method off-session via the Stripe REST API
// (fetch) — the edge-native twin of the Go adapter's Charge. token is "customer"
// (charge the default payment method) or "customer:paymentMethod". Only a decline /
// authentication-required is reported as status "failed" (a business outcome the
// scheduler answers with dunning); every other failure — bad API key, rate limit,
// Stripe 5xx, a failed customer lookup, a missing default payment method — is
// thrown, so the scheduler treats it as a system fault (lease retry) instead of
// consuming a dunning attempt. Mirrors the Go adapter's Charge error classification.
export function stripeGateway(apiKey: string, fetchImpl: typeof fetch = fetch): Gateway {
  const auth = { Authorization: `Bearer ${apiKey}` };

  return async ({ customer, amount, currency, idempotencyKey, description }) => {
    let cust = customer;
    let pm = "";
    const sep = customer.indexOf(":");
    if (sep >= 0) {
      cust = customer.slice(0, sep);
      pm = customer.slice(sep + 1);
    }
    if (!cust) throw new Error(`stripe: invalid charge token "${customer}"`);

    // Off-session PaymentIntents need an explicit method — resolve the customer's
    // default when the token is customer-only.
    if (!pm) {
      const cres = await fetchImpl(`https://api.stripe.com/v1/customers/${cust}`, { headers: auth });
      const c: any = await cres.json();
      if (!cres.ok) throw new Error(`stripe: get customer ${cust}: ${c?.error?.message ?? `HTTP ${cres.status}`}`);
      pm = c?.invoice_settings?.default_payment_method ?? "";
      if (!pm) throw new Error(`stripe: customer ${cust} has no default payment method (use "customer:paymentMethod")`);
    }

    const body = new URLSearchParams({
      amount: String(amount),
      currency,
      customer: cust,
      payment_method: pm,
      off_session: "true",
      confirm: "true",
    });
    if (description) body.set("description", description);

    const res = await fetchImpl("https://api.stripe.com/v1/payment_intents", {
      method: "POST",
      headers: { ...auth, "Content-Type": "application/x-www-form-urlencoded", "Idempotency-Key": idempotencyKey },
      body,
    });
    const pi: any = await res.json();

    if (!res.ok) {
      // A decline / authentication-required is a business outcome, not a transport
      // error — Stripe attaches the PaymentIntent to it. Anything without one
      // (401/429/5xx/invalid params) must not burn a dunning attempt: throw.
      const intent = pi?.error?.payment_intent;
      if (intent) return { status: "failed", providerRef: intent.id };
      throw new Error(`stripe: payment_intent: ${pi?.error?.message ?? `HTTP ${res.status}`}`);
    }
    return { status: chargeStatus(pi.status), providerRef: pi.id };
  };
}

function chargeStatus(s: string): string {
  if (s === "succeeded") return "succeeded";
  if (s === "requires_payment_method" || s === "canceled") return "failed";
  return "pending"; // requires_action / processing / requires_confirmation / requires_capture
}

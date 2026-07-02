import type { Gateway } from "./engine.ts";

// stripeGateway charges a saved payment method off-session via the Stripe REST API
// (fetch) — the edge-native twin of the Go adapter's Charge. token is "customer"
// (charge the default payment method) or "customer:paymentMethod". A decline /
// authentication-required is reported as status "failed", not thrown.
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

    // Off-session PaymentIntents need an explicit method — resolve the customer's
    // default when the token is customer-only.
    if (!pm) {
      const cres = await fetchImpl(`https://api.stripe.com/v1/customers/${cust}`, { headers: auth });
      const c: any = await cres.json();
      pm = c?.invoice_settings?.default_payment_method ?? "";
      if (!pm) return { status: "failed" };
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
      // Stripe attaches the PaymentIntent to a decline / authentication error.
      return { status: "failed", providerRef: pi?.error?.payment_intent?.id };
    }
    return { status: chargeStatus(pi.status), providerRef: pi.id };
  };
}

function chargeStatus(s: string): string {
  if (s === "succeeded") return "succeeded";
  if (s === "requires_payment_method" || s === "canceled") return "failed";
  return "pending"; // requires_action / processing / requires_confirmation / requires_capture
}

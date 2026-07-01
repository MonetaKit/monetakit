// Checkout — create a Stripe Checkout Session with a plain fetch (zero deps,
// edge-native). The caller passes a resolved Stripe price id; resolving a logical
// slug -> price id is done at the app boundary (from the compiled Planfile once
// apply persists ids, or a Stripe lookup_key). Keeping this a thin primitive
// avoids coupling the edge SDK to a specific catalog-loading strategy.

export interface CheckoutParams {
  price: string; // Stripe price id
  successUrl: string;
  cancelUrl: string;
  customer?: string; // existing Stripe customer id
  mode?: "subscription" | "payment"; // default subscription
  quantity?: number; // default 1
}

export interface CheckoutSession {
  id: string;
  url: string;
}

export interface CheckoutClient {
  fetch?: typeof fetch; // injectable for tests
  baseUrl?: string; // default https://api.stripe.com
}

export async function createCheckout(
  secretKey: string,
  params: CheckoutParams,
  client: CheckoutClient = {},
): Promise<CheckoutSession> {
  const f = client.fetch ?? fetch;
  const base = client.baseUrl ?? "https://api.stripe.com";

  const body = new URLSearchParams();
  body.set("mode", params.mode ?? "subscription");
  body.set("line_items[0][price]", params.price);
  body.set("line_items[0][quantity]", String(params.quantity ?? 1));
  body.set("success_url", params.successUrl);
  body.set("cancel_url", params.cancelUrl);
  if (params.customer) body.set("customer", params.customer);

  const resp = await f(`${base}/v1/checkout/sessions`, {
    method: "POST",
    headers: {
      Authorization: `Bearer ${secretKey}`,
      "Content-Type": "application/x-www-form-urlencoded",
    },
    body,
  });
  if (!resp.ok) {
    throw new Error(`stripe checkout: ${resp.status} ${await resp.text()}`);
  }
  const session = (await resp.json()) as { id: string; url: string };
  return { id: session.id, url: session.url };
}

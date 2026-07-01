// Hono + Cloudflare Workers integration for MonetaKit.
//
// The same @monetakit/sdk calls work on Node / Bun / Deno and under Next.js
// Route Handlers or TanStack Start server routes — they're all Web-standard
// Request/Response. Only the router shell differs.

import { Hono } from "hono";
import { check, createCheckout, parseWebhookRequest } from "@monetakit/sdk";
import catalog from "../planfile.lock.json";

type Env = {
  STRIPE_SECRET_KEY: string;
  STRIPE_WEBHOOK_SECRET: string;
  DB: D1Database; // your store — Workers are stateless
};

const app = new Hono<{ Bindings: Env }>();

// slug -> Stripe price id. In production resolve from the compiled catalog once
// `moneta apply` persists ids (or set a Stripe lookup_key = the logical key).
const PRICE_IDS: Record<string, string> = {
  "pro/monthly": "price_replace_me",
  "pro/annual": "price_replace_me",
};

// --- Buy button -> Checkout Session (server holds the secret) ---
app.post("/checkout", async (c) => {
  const { slug, customer } = await c.req.json<{ slug: string; customer?: string }>();
  const session = await createCheckout(c.env.STRIPE_SECRET_KEY, {
    price: PRICE_IDS[slug],
    customer,
    successUrl: "https://app.example.com/welcome",
    cancelUrl: "https://app.example.com/pricing",
  });
  return c.json({ url: session.url });
});

// --- Stripe webhook: verify (Web Crypto) + normalize, then write to YOUR store ---
app.post("/webhooks/stripe", async (c) => {
  let event;
  try {
    // parseWebhookRequest reads the RAW body and verifies the signature.
    event = await parseWebhookRequest(c.req.raw, c.env.STRIPE_WEBHOOK_SECRET);
  } catch (err) {
    return c.text(`invalid signature: ${(err as Error).message}`, 400);
  }

  switch (event.type) {
    case "subscribed":
    case "updated":
      // event.priceKey is our logical key (product:pro:price:monthly), resolved
      // from the price's pac.key metadata — no extra Stripe call.
      await c.env.DB.prepare(
        "INSERT OR REPLACE INTO subscriptions (customer, product_key, subscription_id) VALUES (?, ?, ?)",
      )
        .bind(event.customer, event.priceKey ?? null, event.subscriptionId ?? null)
        .run();
      break;
    case "canceled":
      await c.env.DB.prepare("DELETE FROM subscriptions WHERE customer = ?").bind(event.customer).run();
      break;
  }
  return c.json({ received: true });
});

// --- Authoritative entitlement gate (the real defense) ---
app.get("/api/export.csv", async (c) => {
  const customer = c.req.header("x-customer-id") ?? ""; // from your auth/session
  const row = await c.env.DB.prepare("SELECT product_key FROM subscriptions WHERE customer = ?")
    .bind(customer)
    .first<{ product_key: string | null }>();

  // product_key like "product:pro:price:monthly" -> product slug "pro"
  const product = row?.product_key?.replace(/^product:/, "").replace(/:price:.*/, "") ?? "free";

  const result = check(catalog as any, { product }, "csvExport");
  if (!result.allowed) return c.json({ error: "Upgrade to Pro to export." }, 402);

  return c.text("id,name\n1,example\n", 200, { "content-type": "text/csv" });
});

export default app;

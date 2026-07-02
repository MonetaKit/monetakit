---
title: Deployment
description: Run the runtime SDK at the edge — Workers, Next.js, Hono, TanStack.
---

# Deployment

`@monetakit/sdk` is **zero-dependency and edge-native** (Web Crypto + `fetch`), so
the same code runs on Cloudflare Workers, Node, Bun, and Deno — under Next.js,
Hono, or TanStack Start. You ship the compiled `planfile.lock.json` with your app.

## Entitlement gating

```ts
import { check } from "@monetakit/sdk";
import catalog from "./planfile.lock.json";

app.get("/api/export", (c) => {
  if (!check(catalog, { product: userPlan }, "sso").allowed) {
    return c.json({ error: "upgrade" }, 402);
  }
  // ...
});
```

## Checkout

```ts
import { createCheckout } from "@monetakit/sdk";

const { url } = await createCheckout(catalog, {
  product: "pro",
  price: "monthly",
  customer: "cus_123",
  successUrl: "https://app.example.com/welcome",
});
return Response.redirect(url);
```

## Webhooks

```ts
import { parseWebhookRequest } from "@monetakit/sdk";

app.post("/webhooks/stripe", async (c) => {
  const event = await parseWebhookRequest(c.req.raw, c.env.STRIPE_WEBHOOK_SECRET);
  // event is signature-verified + normalized; event.priceKey is your logical key.
  // -> upsert your own store (who subscribed to what, when).
});
```

## Drift monitoring

Point the drift monitor at the same webhook stream to catch out-of-band Stripe
edits and record them:

```bash
webhookd --lock planfile.lock.json --drift-ledger drift.jsonl
moneta drift   # view the timeline
```

A complete working example is in
[`examples/hono-cloudflare`](https://github.com/monetakit/monetakit/tree/main/examples/hono-cloudflare).

---
title: "@monetakit/sdk"
description: check, createCheckout, parseWebhook, and catalog helpers — zero-dep, edge-native.
---

# `@monetakit/sdk`

The runtime SDK. TypeScript, **zero-dependency and edge-native** (Web Crypto +
`fetch`) — runs on Cloudflare Workers, Node, Bun, and Deno. It reads the compiled
`planfile.lock.json` (the catalog).

```bash
npm i @monetakit/sdk
```

## `check(catalog, customer, feature)`

The entitlement gate. Returns `{ allowed, ... }` — consistent across regions and
PSPs. The reference implementation; other languages are validated against shared
conformance vectors.

```ts
import { check } from "@monetakit/sdk";
import catalog from "./planfile.lock.json";

check(catalog, { product: "pro" }, "sso");            // -> { allowed: true }
check(catalog, { product: "pro" }, "seats").limit;    // quota, if the feature is a seat/meter
```

## `createCheckout(catalog, opts)`

Resolve a logical product/price to the PSP and start a checkout session.

```ts
const { url } = await createCheckout(catalog, {
  product: "pro", price: "monthly", customer: "cus_123",
  successUrl: "https://app.example.com/welcome",
});
```

## `parseWebhook` / `parseWebhookRequest`

Verify a PSP webhook signature (Web Crypto HMAC) and normalize it to a
PSP-agnostic event. `parseWebhookRequest` takes a `Request` directly.

```ts
import { parseWebhookRequest } from "@monetakit/sdk";

const event = await parseWebhookRequest(req, env.STRIPE_WEBHOOK_SECRET);
// { type: "subscribed" | "updated" | "canceled" | ..., customer, priceKey, ... }
```

## Catalog helpers

```ts
import { resolvePriceId, listPrices } from "@monetakit/sdk";

resolvePriceId(catalog, "product:pro:price:monthly"); // -> "price_..." (Stripe id)
listPrices(catalog);                                  // for rendering a pricing table
```

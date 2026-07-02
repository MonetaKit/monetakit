# MonetaKit × Hono × Cloudflare Workers

A minimal, self-hosted integration: you own your Stripe account, your store, and
your webhook endpoint. MonetaKit gives you pricing-as-code + a zero-dependency,
edge-native SDK.

> The SDK is framework-agnostic (Web-standard `Request`/`Response`, Web Crypto,
> `fetch`). The exact same calls run under **Next.js Route Handlers** and
> **TanStack Start** server routes — see [Portability](#portability). Only the
> router shell differs.

## 1. Define pricing

Pricing lives in [`Planfile`](./Planfile) — products, prices, and entitlements as
code. Two commands:

```bash
moneta apply Planfile     # sync products/prices/meters to Stripe (CI/deploy step)
moneta compile Planfile   # emit planfile.lock.json (the catalog check() reads)
moneta codegen Planfile   # emit monetakit.gen.ts (feature names typed to the Planfile)
```

This example dogfoods `codegen`: [`src/index.ts`](./src/index.ts) types the `check`
feature via the generated `Feature` union, so a mistyped feature is a compile error.

## 2. Install

```bash
npm i hono @monetakit/sdk
npm i -D wrangler @cloudflare/workers-types monetakit
```

- `@monetakit/sdk` — runtime: `check`, `createCheckout`, `parseWebhook`. No deps.
- `monetakit` — the `moneta` CLI (apply/compile), a dev/CI dependency.

## 3. Webhook route

Workers are stateless and give you the **raw body** — exactly what signature
verification needs. `parseWebhookRequest` verifies (HMAC via Web Crypto) and
normalizes; **you** write the result to your store:

```ts
app.post("/webhooks/stripe", async (c) => {
  let event;
  try {
    event = await parseWebhookRequest(c.req.raw, c.env.STRIPE_WEBHOOK_SECRET);
  } catch (err) {
    return c.text(`invalid signature: ${(err as Error).message}`, 400);
  }
  // event.priceKey === "product:pro:price:monthly" (from the price's pac.key metadata)
  // ...upsert into your D1/KV/Postgres...
  return c.json({ received: true });
});
```

Point your Stripe webhook endpoint at `https://<worker>/webhooks/stripe` and set
the secret: `wrangler secret put STRIPE_WEBHOOK_SECRET`. Full route in
[`src/index.ts`](./src/index.ts).

## 4. Components & hooks

**Available today (`@monetakit/sdk`):**

| API | Where | Purpose |
| --- | --- | --- |
| `check(catalog, { product }, feature)` | server (authoritative) or edge | is a feature allowed? |
| `createCheckout(secret, params)` | server | slug → Stripe Checkout URL |
| `parseWebhook(rawBody, sig, secret)` / `parseWebhookRequest(req, secret)` | server/edge | verify + normalize |

Server enforces (`check` gates `/api/export.csv`); the client only renders UX.

**Client (`@monetakit/react`):**

```tsx
<Gate feature="csvExport" fallback={<Upgrade />}> <ExportButton/> </Gate>
const { allowed, remaining } = useEntitlement("seats");   // feature names are typed
<PricingTable>{(prices) => /* render */}</PricingTable>
```

`moneta codegen` types `feature="…"` to your Planfile (a typo is a compile error) —
the same `Feature` types this server example uses. The client only renders UX; the
server stays authoritative via `check`.

## Portability

`@monetakit/sdk` is the same everywhere; swap the router:

```ts
// Next.js App Router — app/api/webhooks/stripe/route.ts
export async function POST(req: Request) {
  const event = await parseWebhookRequest(req, process.env.STRIPE_WEBHOOK_SECRET!);
  // ...store...
  return Response.json({ received: true });
}

// TanStack Start — server route
export const POST = async ({ request }: { request: Request }) => {
  const event = await parseWebhookRequest(request, env.STRIPE_WEBHOOK_SECRET);
  return new Response(JSON.stringify({ received: true }));
};
```

Confirmed compatible: **Hono/Workers, Next.js, TanStack Start** — all Web-standard.
```
moneta apply ──▶ Stripe        (build/deploy)
@monetakit/sdk ─▶ your app      (runtime; you own the store + webhook endpoint)
```

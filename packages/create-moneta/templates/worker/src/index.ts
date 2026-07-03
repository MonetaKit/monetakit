// The self-managed recurring engine on Cloudflare Workers: a Cron Trigger runs one
// engine tick (claim due subscriptions -> rate -> off-session charge -> ledger)
// over D1, and an HTTP handler registers subscriptions + ingests Stripe webhooks.
// No server, no ops — run subscriptions on a pure gateway and skip Stripe Billing.
import { d1Store, tick, stripeGateway, migrate, type Subscription } from "@monetakit/engine";
import { parseWebhookRequest } from "@monetakit/sdk";

export interface Env {
  DB: D1Database;
  STRIPE_API_KEY: string;
  STRIPE_WEBHOOK_SECRET: string;
}

const now = () => Math.floor(Date.now() / 1000);

export default {
  // Cron Trigger -> one engine tick.
  async scheduled(_c: ScheduledController, env: Env): Promise<void> {
    const res = await tick(d1Store(env.DB), stripeGateway(env.STRIPE_API_KEY), now(), {
      // React to billing lifecycle events. A declined charge is retried on a
      // backoff schedule (dunning); "past_due" means the retries were exhausted —
      // the moment to email the customer or downgrade them. "recovered" means a
      // retry finally went through.
      notify: async (e) => {
        if (e.type === "past_due" || e.type === "recovered") {
          console.log(`billing: ${e.subscription} -> ${e.type}`);
          // e.g. await fetch("https://your-app.example/billing-events", {
          //   method: "POST", body: JSON.stringify(e),
          // });
        }
      },
    });
    console.log(`tick: attempted=${res.attempted}, errors=${res.errors.length}`);
    for (const e of res.errors) console.error("tick error:", e);
  },

  async fetch(req: Request, env: Env): Promise<Response> {
    const url = new URL(req.url);
    const store = d1Store(env.DB);

    // one-time schema setup (or run schema.sql via `wrangler d1 execute`)
    if (req.method === "POST" && url.pathname === "/migrate") {
      await migrate(env.DB);
      return new Response(null, { status: 204 });
    }

    // register or update a subscription to bill
    if (req.method === "POST" && url.pathname === "/subscriptions") {
      const sub = (await req.json()) as Subscription;
      if (!sub.id) return new Response("subscription id required", { status: 400 });
      await store.upsert(sub);
      return new Response(null, { status: 204 });
    }

    // a subscription's charge history
    const ledgerMatch = url.pathname.match(/^\/subscriptions\/([^/]+)\/ledger$/);
    if (req.method === "GET" && ledgerMatch) {
      return Response.json(await store.ledger(ledgerMatch[1]));
    }

    // Stripe webhooks — verified + normalized; sync your own state here.
    if (req.method === "POST" && url.pathname === "/webhooks/stripe") {
      const event = await parseWebhookRequest(req, env.STRIPE_WEBHOOK_SECRET);
      // e.g. on "canceled" mark the subscription canceled; on "subscribed" upsert it.
      return Response.json({ received: true, type: event.type });
    }

    // run one tick on demand (handy for testing without waiting for the cron)
    if (req.method === "POST" && url.pathname === "/tick") {
      return Response.json(await tick(store, stripeGateway(env.STRIPE_API_KEY), now()));
    }

    return new Response("planfiled on Workers — POST /subscriptions, POST /tick\n");
  },
};

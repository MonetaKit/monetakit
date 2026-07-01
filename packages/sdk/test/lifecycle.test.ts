// Simulates the customer lifecycle AFTER a transaction exists: subscribe ->
// upgrade -> payment fails -> cancel. Webhooks drive a tiny reference store
// (what an app keeps), and check() must track the plan at every step.

import { test } from "node:test";
import assert from "node:assert/strict";

import { parseWebhook, check } from "../src/index.ts";

const enc = new TextEncoder();
const secret = "whsec_test";

async function sign(rawBody: string): Promise<string> {
  const t = Math.floor(Date.now() / 1000);
  const key = await crypto.subtle.importKey("raw", enc.encode(secret), { name: "HMAC", hash: "SHA-256" }, false, ["sign"]);
  const sig = await crypto.subtle.sign("HMAC", key, enc.encode(`${t}.${rawBody}`));
  const hex = [...new Uint8Array(sig)].map((b) => b.toString(16).padStart(2, "0")).join("");
  return `t=${t},v1=${hex}`;
}

const catalog = {
  products: {
    free: { entitlements: { sso: false } },
    pro: { entitlements: { sso: true } },
    enterprise: { entitlements: { sso: true, seats: { included: 100 } } },
  },
};

// The app's own store — customer -> current subscription state.
const store = new Map<string, { product: string; status: string }>();
const productOf = (priceKey?: string) => (priceKey ? priceKey.replace(/^product:/, "").replace(/:price:.*/, "") : "free");
const planOf = (customer: string) => {
  const s = store.get(customer);
  return s && s.status !== "canceled" ? s.product : "free"; // no active sub => free tier
};

async function deliver(event: object) {
  const body = JSON.stringify(event);
  const ev = await parseWebhook(body, await sign(body), secret);
  const cust = ev.customer!;
  switch (ev.type) {
    case "subscribed":
    case "updated":
      store.set(cust, { product: productOf(ev.priceKey), status: "active" });
      break;
    case "payment_failed": {
      const s = store.get(cust);
      if (s) s.status = "past_due"; // policy: keep entitlements during the grace window
      break;
    }
    case "canceled":
      store.delete(cust);
      break;
  }
}

function subEvent(type: string, customer: string, sub: string, priceKey: string) {
  return {
    type,
    data: { object: { id: sub, customer, items: { data: [{ price: { id: "price_x", metadata: { "pac.key": priceKey } } }] } } },
  };
}

test("webhook-driven subscription lifecycle tracks entitlements", async () => {
  const cust = "cus_1";
  const gate = (feature: string) => check(catalog, { product: planOf(cust) }, feature).allowed;

  // before any transaction: free tier
  assert.equal(gate("sso"), false);

  // 1) subscribes to Pro
  await deliver(subEvent("customer.subscription.updated", cust, "sub_1", "product:pro:price:monthly"));
  assert.equal(planOf(cust), "pro");
  assert.equal(gate("sso"), true);

  // 2) upgrades to Enterprise (plan change on the same subscription)
  await deliver(subEvent("customer.subscription.updated", cust, "sub_1", "product:enterprise:price:monthly"));
  assert.equal(planOf(cust), "enterprise");
  assert.equal(gate("seats"), true);

  // 3) a renewal payment fails -> past_due (still entitled during grace)
  await deliver({ type: "invoice.payment_failed", data: { object: { customer: cust } } });
  assert.equal(store.get(cust)!.status, "past_due");
  assert.equal(gate("sso"), true);

  // 4) subscription canceled -> reverts to free
  await deliver(subEvent("customer.subscription.deleted", cust, "sub_1", "product:enterprise:price:monthly"));
  assert.equal(planOf(cust), "free");
  assert.equal(gate("sso"), false);
});

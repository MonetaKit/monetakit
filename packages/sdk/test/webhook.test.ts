import { test } from "node:test";
import assert from "node:assert/strict";

import { parseWebhook } from "../src/webhook.ts";

const enc = new TextEncoder();

async function sign(rawBody: string, secret: string): Promise<string> {
  const t = Math.floor(Date.now() / 1000);
  const key = await crypto.subtle.importKey("raw", enc.encode(secret), { name: "HMAC", hash: "SHA-256" }, false, ["sign"]);
  const sig = await crypto.subtle.sign("HMAC", key, enc.encode(`${t}.${rawBody}`));
  const hex = [...new Uint8Array(sig)].map((b) => b.toString(16).padStart(2, "0")).join("");
  return `t=${t},v1=${hex}`;
}

const secret = "whsec_test";

test("checkout.session.completed -> subscribed", async () => {
  const body = JSON.stringify({
    type: "checkout.session.completed",
    data: { object: { id: "cs_1", customer: "cus_1", subscription: "sub_1" } },
  });
  const ev = await parseWebhook(body, await sign(body, secret), secret);
  assert.equal(ev.type, "subscribed");
  assert.equal(ev.customer, "cus_1");
  assert.equal(ev.subscriptionId, "sub_1");
});

test("customer.subscription.updated -> updated + logical priceKey from pac.key", async () => {
  const body = JSON.stringify({
    type: "customer.subscription.updated",
    data: {
      object: {
        id: "sub_1",
        customer: "cus_1",
        items: { data: [{ price: { id: "price_1", metadata: { "pac.key": "product:pro:price:monthly" } } }] },
      },
    },
  });
  const ev = await parseWebhook(body, await sign(body, secret), secret);
  assert.equal(ev.type, "updated");
  assert.equal(ev.subscriptionId, "sub_1");
  assert.equal(ev.priceKey, "product:pro:price:monthly");
});

test("customer.subscription.created -> subscribed", async () => {
  const body = JSON.stringify({
    type: "customer.subscription.created",
    data: { object: { id: "sub_2", customer: "cus_2", items: { data: [{ price: { metadata: { "pac.key": "product:pro:price:monthly" } } }] } } },
  });
  const ev = await parseWebhook(body, await sign(body, secret), secret);
  assert.equal(ev.type, "subscribed");
  assert.equal(ev.customer, "cus_2");
  assert.equal(ev.priceKey, "product:pro:price:monthly");
});

test("tampered signature is rejected", async () => {
  const body = JSON.stringify({ type: "checkout.session.completed", data: { object: {} } });
  const good = await sign(body, secret);
  await assert.rejects(parseWebhook(body + "x", good, secret)); // body changed after signing
  await assert.rejects(parseWebhook(body, "t=1,v1=deadbeef", secret)); // stale + wrong
});

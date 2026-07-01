import { test } from "node:test";
import assert from "node:assert/strict";

import { createCheckout } from "../src/checkout.ts";

test("createCheckout posts a subscription session and returns the url", async () => {
  let captured: { url: string; body: URLSearchParams } | undefined;
  const fakeFetch = (async (url: string, init: any) => {
    captured = { url, body: init.body as URLSearchParams };
    return new Response(JSON.stringify({ id: "cs_123", url: "https://checkout.stripe.com/c/cs_123" }), {
      status: 200,
      headers: { "content-type": "application/json" },
    });
  }) as unknown as typeof fetch;

  const session = await createCheckout(
    "sk_test_x",
    { price: "price_1", customer: "cus_1", successUrl: "https://app/ok", cancelUrl: "https://app/no" },
    { fetch: fakeFetch, baseUrl: "https://api.stripe.com" },
  );

  assert.equal(session.url, "https://checkout.stripe.com/c/cs_123");
  assert.ok(captured);
  assert.match(captured!.url, /\/v1\/checkout\/sessions$/);
  assert.equal(captured!.body.get("mode"), "subscription");
  assert.equal(captured!.body.get("line_items[0][price]"), "price_1");
  assert.equal(captured!.body.get("customer"), "cus_1");
  assert.equal(captured!.body.get("success_url"), "https://app/ok");
});

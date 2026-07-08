// Replays the shared gateway vectors against the TS stripeGateway — the same file
// the Go adapter's TestGatewayConformance runs. They pin the decline-vs-system-error
// classification (what consumes a dunning attempt) and the PaymentIntent request
// shape, so the two engines cannot drift on how a period gets charged.

import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";

import { stripeGateway } from "../src/stripe.ts";

const vectorsPath = fileURLToPath(new URL("../../../conformance/gateway/vectors.json", import.meta.url));
const { vectors } = JSON.parse(readFileSync(vectorsPath, "utf8"));

for (const v of vectors) {
  test(`gateway: ${v.name}`, async () => {
    let form: URLSearchParams | null = null;
    let idemKey = "";
    const fakeFetch = (async (url: string, init?: any) => {
      const path = new URL(url).pathname;
      const resp = v.responses[path];
      assert.ok(resp, `unexpected request ${path}`);
      if (path === "/v1/payment_intents") {
        form = init.body;
        idemKey = init.headers["Idempotency-Key"];
      }
      return { ok: resp.status < 300, status: resp.status, json: async () => resp.body };
    }) as unknown as typeof fetch;

    const gw = stripeGateway("sk_test_x", fakeFetch);
    const call = gw({
      customer: v.token,
      amount: v.amount,
      currency: v.currency,
      idempotencyKey: v.idempotencyKey,
      description: v.chargeDescription,
    });

    if (v.expect.error) {
      await assert.rejects(call);
    } else {
      const r = await call;
      assert.equal(r.status, v.expect.result.status);
      assert.equal(r.providerRef, v.expect.result.providerRef);
    }
    if (v.expect.noChargeCall) assert.equal(form, null);
    for (const [k, want] of Object.entries(v.expect.chargeRequest ?? {})) {
      const got = k === "idempotencyKey" ? idemKey : form!.get(k);
      assert.equal(got, want, `charge request ${k}`);
    }
  });
}

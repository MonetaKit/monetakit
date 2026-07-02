import { test } from "node:test";
import assert from "node:assert/strict";

import { processPeriod, type Gateway } from "../src/engine.ts";

const overagePrice = {
  tiersMode: "graduated" as const,
  tiers: [{ upTo: 5, amountDecimal: "0" }, { upTo: "inf" as const, amountDecimal: "800" }],
};

test("processPeriod rates lines, sums, charges with a period-scoped key", async () => {
  let seen: any;
  const gw: Gateway = async (o) => {
    seen = o;
    return { status: "succeeded", providerRef: "pi_1" };
  };
  const res = await processPeriod(gw, {
    subscription: "sub_1",
    periodStart: 1700,
    customer: "cus_1:pm",
    currency: "usd",
    lines: [
      { key: "seats", price: { amount: 800 }, quantity: 10 }, // 8000
      { key: "api", metered: true, formula: "sum", usage: [{ quantity: 3, at: 1 }, { quantity: 4, at: 2 }], price: overagePrice }, // 1600
    ],
  });
  assert.equal(res.amount, 9600);
  assert.equal(res.charge?.status, "succeeded");
  assert.equal(res.charge?.providerRef, "pi_1");
  assert.equal(seen.amount, 9600);
  assert.equal(seen.currency, "usd");
  assert.equal(seen.idempotencyKey, "sub_1:1700:0");
});

test("processPeriod skips a zero total (usage within included)", async () => {
  let called = 0;
  const gw: Gateway = async () => {
    called++;
    return { status: "succeeded" };
  };
  const res = await processPeriod(gw, {
    subscription: "s",
    periodStart: 1,
    customer: "c",
    currency: "usd",
    lines: [{ key: "api", metered: true, formula: "sum", usage: [{ quantity: 4, at: 1 }], price: overagePrice }],
  });
  assert.equal(res.skipped, true);
  assert.equal(res.amount, 0);
  assert.equal(called, 0);
});

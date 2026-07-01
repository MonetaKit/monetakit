import { test } from "node:test";
import assert from "node:assert/strict";

import { resolvePriceId, listPrices } from "../src/catalog.ts";

const catalog = {
  products: {
    pro: {
      prices: {
        monthly: {
          key: "product:pro:price:monthly",
          currency: "usd",
          versions: [{ amount: 2000, providerIds: { stripe: { status: "created", id: "price_123" } } }],
        },
        annual: {
          key: "product:pro:price:annual",
          currency: "usd",
          versions: [{ amount: 20000, providerIds: { stripe: { status: "pending", id: null } } }],
        },
      },
    },
  },
};

test("resolvePriceId: created -> id, pending/unknown -> undefined", () => {
  assert.equal(resolvePriceId(catalog, "pro", "monthly"), "price_123");
  assert.equal(resolvePriceId(catalog, "pro", "annual"), undefined);
  assert.equal(resolvePriceId(catalog, "pro", "nope"), undefined);
});

test("listPrices enumerates with resolved ids", () => {
  const prices = listPrices(catalog);
  assert.equal(prices.length, 2);
  const monthly = prices.find((p) => p.label === "monthly")!;
  assert.equal(monthly.providerId, "price_123");
  assert.equal(monthly.amount, 2000);
  assert.equal(prices.find((p) => p.label === "annual")!.providerId, undefined);
});

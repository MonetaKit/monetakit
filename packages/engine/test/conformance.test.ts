// Runs the shared rating vectors against the TS rater — the same file the Go
// rater (live-verified against Stripe) is validated by. Same numbers = same money.
//
// Run: node --experimental-strip-types --test packages/engine/test/conformance.test.ts

import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";

import { ratePrice } from "../src/rating.ts";
import { rateUsage } from "../src/billable.ts";

const vectorsPath = fileURLToPath(
  new URL("../../../conformance/rating/vectors.json", import.meta.url),
);
const { vectors } = JSON.parse(readFileSync(vectorsPath, "utf8"));

for (const v of vectors) {
  test(`rating: ${v.name}`, () => {
    const rate = () =>
      v.usage ? rateUsage(v.price, v.usage, v.formula ?? "sum") : ratePrice(v.price, v.quantity);
    if (v.expect.error) {
      assert.throws(rate);
      return;
    }
    assert.equal(rate().amount, v.expect.amount);
  });
}

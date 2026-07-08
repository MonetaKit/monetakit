// Numeric-domain guard: Go rates amounts as int64, JS `number` is exact only below
// 2^53. Below the boundary the two raters agree exactly (proven by the shared
// conformance vectors); above it, TS must fail loud rather than silently drift.

import { test } from "node:test";
import assert from "node:assert/strict";

import { ratePrice } from "../src/rating.ts";

test("rating: a per-unit total within the safe-integer domain is exact", () => {
  // 9_000_000 * 1000 = 9_000_000_000 (< 2^53) — exact.
  assert.equal(ratePrice({ amount: 9_000_000 }, 1000).amount, 9_000_000_000);
});

test("rating: a per-unit total beyond MAX_SAFE_INTEGER throws, not drifts", () => {
  // 1e9 * 1e8 = 1e17 > 2^53 (~9.007e15).
  assert.throws(() => ratePrice({ amount: 1_000_000_000 }, 100_000_000), /MAX_SAFE_INTEGER/);
});

test("rating: a decimal total beyond MAX_SAFE_INTEGER throws, not drifts", () => {
  assert.throws(() => ratePrice({ amountDecimal: "100" }, 1_000_000_000_000_000), /MAX_SAFE_INTEGER/);
});

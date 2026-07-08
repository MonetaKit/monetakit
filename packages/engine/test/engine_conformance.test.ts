// Replays the shared engine vectors against the TS processPeriod — the same file
// Go's engine/conformance_test.go runs. They pin per-line amounts, the total,
// zero-total skip, and the exact idempotency key + description strings.

import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";

import { processPeriod } from "../src/engine.ts";

const vectorsPath = fileURLToPath(new URL("../../../conformance/engine/vectors.json", import.meta.url));
const { vectors } = JSON.parse(readFileSync(vectorsPath, "utf8"));

for (const v of vectors) {
  test(`engine: ${v.name}`, async () => {
    let charged: any = null;
    const gw = async (opts: any) => {
      charged = opts;
      return { status: "succeeded", providerRef: "pi_x" };
    };

    const res = await processPeriod(gw, v.period);

    assert.equal(res.amount, v.expect.amount);
    assert.equal(res.skipped ?? false, v.expect.skipped ?? false);
    assert.deepEqual(res.lines, v.expect.lines);

    if (v.expect.noChargeCall) {
      assert.equal(charged, null);
      return;
    }
    assert.ok(charged, "no charge was made");
    assert.equal(charged.idempotencyKey, v.expect.idempotencyKey);
    assert.equal(charged.description, v.expect.chargeDescription);
    assert.equal(charged.amount, v.expect.amount);
    assert.equal(charged.currency, v.period.currency);
  });
}

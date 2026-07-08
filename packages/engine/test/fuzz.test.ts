// Replays the machine-generated cross-fuzz corpus against the TS rater — the same
// file the Go reference generated and replays (rating/fuzz_test.go). This is the
// cross-check: 300 random price/quantity cases where the TS rater must reproduce
// the Go rater's amount to the cent, catching rounding/tier disagreements the
// hand-written vectors don't reach. Regenerate with `make fuzz-corpus`.

import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";

import { ratePrice } from "../src/rating.ts";

const path = fileURLToPath(new URL("../../../conformance/rating/fuzz-corpus.jsonl", import.meta.url));
const lines = readFileSync(path, "utf8").split("\n").filter(Boolean);

test(`rating fuzz corpus: TS matches the Go reference (${lines.length} cases)`, () => {
  assert.ok(lines.length > 0, "empty corpus");
  lines.forEach((line, i) => {
    const c = JSON.parse(line);
    assert.equal(ratePrice(c.price, c.quantity).amount, c.expect.amount, `case ${i}: ${line}`);
  });
});

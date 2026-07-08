// Runs the shared PromptPay QR conformance vectors against the TS generator.
// The SAME vectors validate the Go adapter, so the two stay bit-for-bit identical.
//
// Run: node --experimental-strip-types --test packages/sdk/test/promptpay.test.ts

import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";

import { promptPayQR } from "../src/promptpay.ts";

const vectorsPath = fileURLToPath(
  new URL("../../../conformance/adapters/promptpay/vectors.json", import.meta.url),
);
const { qr } = JSON.parse(readFileSync(vectorsPath, "utf8"));

for (const v of qr) {
  test(`promptpay qr: ${v.proxyType}/${v.proxy}/${v.amount}`, () => {
    assert.equal(promptPayQR(v.proxyType, v.proxy, v.amount), v.expected);
  });
}

test("promptpay: rejects 10-digit mobile not starting with 0", () => {
  assert.throws(() => promptPayQR("mobile", "1234567890", 100));
});

test("promptpay: rejects wrong-length national id", () => {
  assert.throws(() => promptPayQR("nationalId", "123", 100));
});

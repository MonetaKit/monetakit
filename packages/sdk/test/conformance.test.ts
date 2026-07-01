// Runs the language-neutral entitlement vectors against the TS reference check().
// The same vectors validate every other language's SDK, keeping them consistent.
//
// Run: node --experimental-strip-types --test packages/sdk/test/conformance.test.ts

import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";

import { checkFeature } from "../src/entitlements.ts";

const vectorsPath = fileURLToPath(
  new URL("../../../conformance/entitlements/vectors.json", import.meta.url),
);
const { vectors } = JSON.parse(readFileSync(vectorsPath, "utf8"));

for (const v of vectors) {
  test(`entitlements: ${v.name}`, () => {
    const got = checkFeature(v.entitlements, v.usage ?? {}, v.feature);
    assert.equal(got.allowed, v.expect.allowed, "allowed");
    if (v.expect.remaining !== undefined) assert.equal(got.remaining, v.expect.remaining, "remaining");
    if (v.expect.reason !== undefined) assert.equal(got.reason, v.expect.reason, "reason");
  });
}

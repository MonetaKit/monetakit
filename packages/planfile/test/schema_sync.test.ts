// Holds src/ir.ts to schema/ir.schema.json — the TS twin of Go's
// planfile/schema_sync_test.go. The types are hand-maintained (no codegen dep),
// so this test is what makes drift loud: every schema property name and enum
// value must appear in ir.ts, and every ir.ts property must exist in the schema.
// It caught (and now prevents) the stale plans/regions IR draft this file replaced.

import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";

const schemaPath = fileURLToPath(new URL("../../../schema/ir.schema.json", import.meta.url));
const irPath = fileURLToPath(new URL("../src/ir.ts", import.meta.url));
const lockPath = fileURLToPath(new URL("../../../examples/planfile.lock.json", import.meta.url));

const schema = JSON.parse(readFileSync(schemaPath, "utf8"));
const irSource = readFileSync(irPath, "utf8");

// Walk the schema collecting every property name and every string enum/const value.
const schemaProps = new Set<string>();
const schemaValues = new Set<string>();
function walk(node: unknown): void {
  if (Array.isArray(node)) return node.forEach(walk);
  if (node === null || typeof node !== "object") return;
  for (const [k, v] of Object.entries(node)) {
    if (k === "properties" && v && typeof v === "object") {
      for (const name of Object.keys(v)) schemaProps.add(name);
    }
    if (k === "enum" && Array.isArray(v)) {
      for (const val of v) if (typeof val === "string") schemaValues.add(val);
    }
    if (k === "const" && typeof v === "string") schemaValues.add(v);
    walk(v);
  }
}
walk(schema);

test("every schema property name appears in ir.ts", () => {
  const missing = [...schemaProps].filter((p) => !new RegExp(`\\b${p}\\??:`).test(irSource));
  assert.deepEqual(missing, [], `ir.ts is missing schema properties: ${missing.join(", ")}`);
});

test("every schema enum/const value appears in ir.ts", () => {
  const missing = [...schemaValues].filter((v) => !irSource.includes(`"${v}"`));
  assert.deepEqual(missing, [], `ir.ts is missing schema enum values: ${missing.join(", ")}`);
});

test("every ir.ts property exists in the schema (no invented fields)", () => {
  const declared = [...irSource.matchAll(/^\s{2}(\w+)\?{0,1}:/gm)].map((m) => m[1]);
  assert.ok(declared.length >= 20, `suspiciously few properties parsed from ir.ts (${declared.length})`);
  const invented = declared.filter((p) => !schemaProps.has(p));
  assert.deepEqual(invented, [], `ir.ts declares properties absent from the schema: ${invented.join(", ")}`);
});

test("examples/planfile.lock.json is an instance of the typed shape", () => {
  const lock = JSON.parse(readFileSync(lockPath, "utf8"));
  for (const key of schema.required) assert.ok(key in lock, `lock missing required "${key}"`);
  assert.equal(lock.version, 1);
  for (const provider of Object.values(lock.routing)) assert.equal(typeof provider, "string");
  for (const product of Object.values<any>(lock.products)) {
    assert.match(product.key, /^product:/);
    for (const price of Object.values<any>(product.prices)) {
      assert.ok(Array.isArray(price.versions) && price.versions.length >= 1);
    }
  }
});

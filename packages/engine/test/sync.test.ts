// Cross-language sync guards for values that are hand-copied across the Go spine
// and the TS engine (and the create-moneta worker template) with no single source.
// Same spirit as planfile's schema_sync test: make drift loud instead of latent.

import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";

import { D1_SCHEMA } from "../src/store.ts";
import { DEFAULT_RETRY_SCHEDULE } from "../src/scheduler.ts";

const read = (rel: string) => readFileSync(fileURLToPath(new URL(rel, import.meta.url)), "utf8");

// Collapse whitespace and spacing around ( ) , so the three DDL copies compare on
// structure, not formatting. Statement order is identical in all three sources.
function normalizeDDL(sql: string): string[] {
  return sql
    .split(";")
    .map((s) => s.replace(/\s+/g, " ").replace(/\s*([(),])\s*/g, "$1").trim())
    .filter(Boolean);
}

test("the three schema DDLs agree (Go sqlite, TS D1_SCHEMA, worker template)", () => {
  const goSrc = read("../../../store/sqlite.go");
  const goSchema = goSrc.match(/const sqliteSchema = `([\s\S]*?)`/);
  assert.ok(goSchema, "could not find sqliteSchema in store/sqlite.go");

  const go = normalizeDDL(goSchema![1]);
  const ts = normalizeDDL(D1_SCHEMA.join(";"));
  const worker = normalizeDDL(read("../../create-moneta/templates/worker/schema.sql"));

  assert.deepEqual(ts, go, "packages/engine D1_SCHEMA drifted from store/sqlite.go");
  assert.deepEqual(worker, go, "create-moneta worker/schema.sql drifted from store/sqlite.go");
});

test("the dunning retry schedule agrees (Go DefaultRetrySchedule, TS DEFAULT_RETRY_SCHEDULE)", () => {
  const goSrc = read("../../../scheduler/scheduler.go");
  const m = goSrc.match(/DefaultRetrySchedule = \[\]int64\{([^}]*)\}/);
  assert.ok(m, "could not find DefaultRetrySchedule in scheduler/scheduler.go");

  const go = m![1].split(",").map((s) => Number(s.trim()));
  assert.deepEqual([...DEFAULT_RETRY_SCHEDULE], go, "DEFAULT_RETRY_SCHEDULE drifted from the Go default");
});

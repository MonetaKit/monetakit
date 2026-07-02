import { test } from "node:test";
import assert from "node:assert/strict";
import { tick } from "../src/scheduler.ts";
import type { Gateway } from "../src/engine.ts";
import { freshStore, seatsLines } from "./_fake.ts";

test("tick over the D1 store: charges due, records, advances", async () => {
  const s = await freshStore();
  let charged = 0;
  let key = "";
  const gw: Gateway = async (o) => {
    charged++;
    key = o.idempotencyKey;
    return { status: "succeeded", providerRef: "pi_1" };
  };
  await s.upsert({ id: "a", customer: "cus_a:pm", currency: "usd", lines: seatsLines, intervalSeconds: 100, nextDueAt: 100 });

  const r = await tick(s, gw, 150);
  assert.equal(r.attempted, 1);
  assert.equal(r.errors.length, 0);
  assert.equal(charged, 1);
  assert.equal(key, "a:100");

  const led = await s.ledger("a");
  assert.equal(led.length, 1);
  assert.equal(led[0].amount, 8000);
  assert.equal(led[0].status, "succeeded");

  // advanced -> nothing due at 150
  assert.equal((await tick(s, gw, 150)).attempted, 0);
});

test("tick catches up missed periods, bounded by maxPerTick", async () => {
  const s = await freshStore();
  const gw: Gateway = async () => ({ status: "succeeded" });
  await s.upsert({ id: "a", customer: "c", currency: "usd", lines: seatsLines, intervalSeconds: 100, nextDueAt: 100 });

  const r = await tick(s, gw, 100000, { maxPerTick: 3 });
  assert.equal(r.attempted, 3);
  assert.equal((await s.ledger("a")).length, 3);
});

test("tick records a decline and still advances", async () => {
  const s = await freshStore();
  const gw: Gateway = async () => ({ status: "failed", providerRef: "pi_dead" });
  await s.upsert({ id: "a", customer: "c", currency: "usd", lines: seatsLines, intervalSeconds: 100, nextDueAt: 100 });

  const r = await tick(s, gw, 150);
  assert.equal(r.attempted, 1);
  const led = await s.ledger("a");
  assert.equal(led[0].status, "failed");
  assert.equal(led[0].providerRef, "pi_dead");
});

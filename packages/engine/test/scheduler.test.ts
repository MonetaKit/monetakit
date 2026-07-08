import { test } from "node:test";
import assert from "node:assert/strict";
import { tick, type Event } from "../src/scheduler.ts";
import type { Gateway } from "../src/engine.ts";
import { d1Store, migrate } from "../src/store.ts";
import { fakeD1, freshStore, seatsLines } from "./_fake.ts";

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
  assert.equal(key, "a:100:0");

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

test("tick: a decline enters dunning, retries with fresh keys, then past_due", async () => {
  const s = await freshStore();
  const keys: string[] = [];
  const gw: Gateway = async (o) => {
    keys.push(o.idempotencyKey);
    return { status: "failed", providerRef: "pi_dead" };
  };
  await s.upsert({ id: "a", customer: "c", currency: "usd", lines: seatsLines, intervalSeconds: 100, nextDueAt: 100 });
  const opt = { retrySchedule: [10, 20] }; // 2 retries -> 3 attempts

  await tick(s, gw, 150, opt); // attempt 0 -> park until 160, no ledger
  assert.equal((await s.ledger("a")).length, 0);
  assert.equal((await tick(s, gw, 155, opt)).attempted, 0); // parked

  await tick(s, gw, 165, opt); // attempt 1 -> park until 185
  await tick(s, gw, 190, opt); // attempt 2 -> exhausted -> past_due + failed ledger

  const led = await s.ledger("a");
  assert.equal(led.length, 1);
  assert.equal(led[0].status, "failed");
  assert.equal((await tick(s, gw, 99999, opt)).attempted, 0); // past_due, never claimed
  assert.deepEqual(keys, ["a:100:0", "a:100:1", "a:100:2"]); // fixed period, fresh attempt
});

test("tick: a decline that recovers on retry resolves succeeded and advances", async () => {
  const s = await freshStore();
  let n = 0;
  const gw: Gateway = async () => (++n <= 1 ? { status: "failed", providerRef: "pi_dead" } : { status: "succeeded", providerRef: "pi_ok" });
  await s.upsert({ id: "a", customer: "c", currency: "usd", lines: seatsLines, intervalSeconds: 100, nextDueAt: 100 });
  const opt = { retrySchedule: [10, 20] };

  await tick(s, gw, 150, opt); // fails -> park until 160
  assert.equal((await s.ledger("a")).length, 0);
  await tick(s, gw, 165, opt); // succeeds -> resolve + advance to 200

  const led = await s.ledger("a");
  assert.equal(led.length, 1);
  assert.equal(led[0].status, "succeeded");
  assert.equal(led[0].providerRef, "pi_ok");
  const c = await s.claimDue(200, 60, "w"); // next period fresh, attempts reset
  assert.equal(c?.attempts, 0);
});

test("tick notify: dunning emits failed... then past_due (with detail)", async () => {
  const s = await freshStore();
  const events: Event[] = [];
  const opt = { retrySchedule: [10, 20], notify: (e: Event) => { events.push(e); } };
  await s.upsert({ id: "a", customer: "c", currency: "usd", lines: seatsLines, intervalSeconds: 100, nextDueAt: 100 });
  const fail: Gateway = async () => ({ status: "failed", providerRef: "pi_dead" });

  await tick(s, fail, 150, opt); // failed
  await tick(s, fail, 165, opt); // failed
  await tick(s, fail, 190, opt); // past_due

  assert.deepEqual(events.map((e) => e.type), ["failed", "failed", "past_due"]);
  assert.equal(events[2].providerRef, "pi_dead");
  assert.equal(events[2].attempt, 2);
  assert.equal(events[2].amount, 8000);
});

test("tick notify: a recovered charge emits recovered; a first success emits charged", async () => {
  const s = await freshStore();
  const types: string[] = [];
  const opt = { retrySchedule: [10, 20], notify: (e: Event) => { types.push(e.type); } };
  await s.upsert({ id: "a", customer: "c", currency: "usd", lines: seatsLines, intervalSeconds: 100, nextDueAt: 100 });
  let n = 0;
  const gw: Gateway = async () => (++n <= 1 ? { status: "failed" } : { status: "succeeded", providerRef: "pi_ok" });

  await tick(s, gw, 150, opt); // failed
  await tick(s, gw, 165, opt); // recovered (advances to 200)
  await tick(s, gw, 250, opt); // charged (fresh period, attempts 0)

  assert.deepEqual(types, ["failed", "recovered", "charged"]);
});

test("tick notify: a throwing notify is logged, never fatal", async () => {
  const s = await freshStore();
  await s.upsert({ id: "a", customer: "c", currency: "usd", lines: seatsLines, intervalSeconds: 100, nextDueAt: 100 });
  const r = await tick(s, async () => ({ status: "succeeded" }), 150, { notify: () => { throw new Error("boom"); } });

  assert.equal(r.attempted, 1);
  assert.ok(r.errors.some((e) => e.includes("notify")));
  // the period still resolved + advanced despite the notify failure
  assert.equal((await tick(s, async () => ({ status: "succeeded" }), 150, {})).attempted, 0);
});

// The TS twin of Go's TestTick_poisonLeasedOthersProcessed: a corrupt billing
// template is a per-subscription fault — the others in the same tick still bill.
test("tick: a poison lines template is leased and skipped, others processed", async () => {
  const d1 = fakeD1();
  await migrate(d1);
  const s = d1Store(d1);
  await s.upsert({ id: "bad", customer: "c", currency: "usd", lines: [], intervalSeconds: 100, nextDueAt: 50 }); // claimed first (earliest)
  await s.upsert({ id: "good", customer: "c", currency: "usd", lines: seatsLines, intervalSeconds: 100, nextDueAt: 100 });
  // corrupt "bad" behind the store's back — valid JSON, wrong shape
  await d1.prepare(`UPDATE subscriptions SET lines = '{"not":"an array"}' WHERE id = 'bad'`).bind().all();

  let charged = 0;
  const gw: Gateway = async () => (charged++, { status: "succeeded", providerRef: "pi_1" });
  const r = await tick(s, gw, 120);

  assert.equal(r.attempted, 2, "both should be attempted");
  assert.ok(r.errors.some((e) => e.includes("bad")), `poison should surface an error: ${r.errors}`);
  assert.equal(charged, 1, "only the good subscription charges");
  assert.equal((await s.ledger("good")).length, 1);
  assert.equal((await s.ledger("bad")).length, 0, "poison not recorded (left leased)");
  // poison is leased (until 120+300) -> excluded from an immediate re-tick
  assert.equal((await tick(s, gw, 121)).attempted, 0);
});

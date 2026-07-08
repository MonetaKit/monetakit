import { test } from "node:test";
import assert from "node:assert/strict";
import { freshStore, seatsLines } from "./_fake.ts";

test("d1Store: claim due, complete advances + writes ledger, idempotent", async () => {
  const s = await freshStore();
  await s.upsert({ id: "a", customer: "cus_a:pm", currency: "usd", lines: seatsLines, intervalSeconds: 100, nextDueAt: 100 });
  await s.upsert({ id: "future", customer: "c", currency: "usd", lines: seatsLines, intervalSeconds: 100, nextDueAt: 1000 });

  const c = await s.claimDue(150, 60, "w1");
  assert.equal(c?.subscription, "a");
  assert.equal(c?.periodStart, 100);
  assert.equal(c?.customer, "cus_a:pm");
  assert.deepEqual(JSON.parse(c!.lines), seatsLines); // handed over raw, as stored
  assert.equal(await s.claimDue(150, 60, "w1"), null); // future not due at 150

  assert.equal(c?.attempts, 0);

  await s.complete("a", 100, { amount: 8000, status: "succeeded", providerRef: "pi_1" }, 200, 155, "active");
  let led = await s.ledger("a");
  assert.equal(led.length, 1);
  assert.equal(led[0].amount, 8000);
  assert.equal(led[0].status, "succeeded");
  assert.equal(led[0].providerRef, "pi_1");

  // re-completing the same period is a no-op on the ledger (amount unchanged)
  await s.complete("a", 100, { amount: 999, status: "succeeded" }, 200, 1, "active");
  led = await s.ledger("a");
  assert.equal(led.length, 1);
  assert.equal(led[0].amount, 8000);

  // advanced to 200 -> due again at 250
  assert.equal(await s.claimDue(150, 60, "w1"), null);
  assert.ok(await s.claimDue(250, 60, "w1"));
});

test("d1Store: reschedule parks + counts attempts, keeps period, no ledger (dunning)", async () => {
  const s = await freshStore();
  await s.upsert({ id: "a", customer: "c", currency: "usd", lines: seatsLines, intervalSeconds: 100, nextDueAt: 100 });

  const c = await s.claimDue(200, 60, "w1");
  assert.equal(c?.attempts, 0);
  // failed attempt: park until 400, attempts -> 1, no ledger row yet.
  await s.reschedule("a", 400, 1);
  assert.equal((await s.ledger("a")).length, 0);
  assert.equal(await s.claimDue(300, 60, "w1"), null); // parked until 400

  const c2 = await s.claimDue(500, 60, "w1");
  assert.equal(c2?.attempts, 1);
  assert.equal(c2?.periodStart, 100); // period stays fixed across retries

  // exhausted -> complete past_due; never claimable again.
  await s.complete("a", 100, { amount: 8000, status: "failed", providerRef: "pi_dead" }, 200, 550, "past_due");
  assert.equal(await s.claimDue(99999, 60, "w1"), null);
  const led = await s.ledger("a");
  assert.equal(led.length, 1);
  assert.equal(led[0].status, "failed");
});

test("d1Store: lease excludes, expiry reclaims, release", async () => {
  const s = await freshStore();
  await s.upsert({ id: "a", customer: "c", currency: "usd", lines: seatsLines, intervalSeconds: 100, nextDueAt: 100 });

  assert.ok(await s.claimDue(200, 60, "w1")); // leased until 260
  assert.equal(await s.claimDue(200, 60, "w2"), null); // still leased
  assert.ok(await s.claimDue(300, 60, "w2")); // 260 < 300 -> reclaim

  await s.release("a");
  assert.ok(await s.claimDue(300, 60, "w3")); // released -> immediately claimable
});

// Replays the shared scheduler scenarios against the TS tick + D1 store — the
// same file Go's scheduler/conformance_test.go runs against its SQLite store.
// They pin the billing lifecycle: dunning retries and their idempotency keys,
// the notify event sequence, ledger rows, and claimability (past_due freeze).

import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";

import { tick, type Event } from "../src/scheduler.ts";
import { freshStore } from "./_fake.ts";

const vectorsPath = fileURLToPath(new URL("../../../conformance/scheduler/vectors.json", import.meta.url));
const { scenarios } = JSON.parse(readFileSync(vectorsPath, "utf8"));

for (const sc of scenarios) {
  test(`scheduler: ${sc.name}`, async () => {
    const store = await freshStore();
    await store.upsert({ ...sc.subscription, status: "active" });

    const keys: string[] = [];
    const events: Event[] = [];
    let outcomes: string[] = [];
    const gw = async (opts: any) => {
      keys.push(opts.idempotencyKey);
      const out = outcomes.shift();
      // notEqual undefined (not assert.ok): "" is a valid scripted status.
      assert.notEqual(out, undefined, `unscripted gateway call (key ${opts.idempotencyKey})`);
      return { status: out, providerRef: "pi_x" };
    };

    for (const tk of sc.ticks) {
      outcomes = [...tk.gateway];
      const res = await tick(store, gw, tk.now, {
        maxPerTick: sc.options?.maxPerTick,
        retrySchedule: sc.options?.retrySchedule,
        notify: (e) => void events.push(e),
      });
      assert.deepEqual(res.errors, [], `tick at ${tk.now} had errors`);
      assert.equal(outcomes.length, 0, `tick at ${tk.now} left scripted outcomes unconsumed`);
    }

    assert.deepEqual(keys, sc.expect.idempotencyKeys);
    assert.deepEqual(
      events.map((e) => ({ type: e.type, periodStart: e.periodStart, attempt: e.attempt, amount: e.amount })),
      sc.expect.events,
    );
    assert.deepEqual(
      (await store.ledger(sc.subscription.id)).map((l) => ({ periodStart: l.periodStart, amount: l.amount, status: l.status })),
      sc.expect.ledger,
    );

    for (const probe of sc.expect.probes) {
      const pgw = async () => ({ status: "succeeded", providerRef: "pi_x" });
      const res = await tick(store, pgw, probe.now, {});
      assert.deepEqual(res.errors, []);
      assert.equal(res.attempted > 0, probe.claims, `probe at ${probe.now}`);
    }
  });
}

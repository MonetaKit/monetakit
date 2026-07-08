import { processPeriod, type Gateway, type Line } from "./engine.ts";
import type { Store } from "./store.ts";

/** Event is a billing/dunning lifecycle notification emitted by a tick. */
export type Event = {
  // charged: first-attempt success | recovered: success after failed attempts |
  // failed: a decline that will be retried | past_due: dunning exhausted, frozen |
  // skipped: zero total.
  type: "charged" | "recovered" | "failed" | "past_due" | "skipped";
  subscription: string;
  periodStart: number;
  attempt: number;
  amount: number;
  currency: string;
  providerRef?: string;
};

export type TickOptions = {
  leaseSeconds?: number; // crash-recovery lease on a claim (default 300)
  worker?: string; // lease owner (default "monetakit-worker")
  maxPerTick?: number; // bound catch-up (default 1000)
  retrySchedule?: number[]; // dunning backoff (seconds) per failed charge; default 1d,3d,5d
  // notify, if set, is called after each period resolves — email/downgrade on
  // "past_due", thank on "recovered", etc. Awaited; a thrown notification is logged
  // to errors and never blocks the tick.
  notify?: (e: Event) => void | Promise<void>;
};

export type TickResult = { attempted: number; errors: string[] };

/** DEFAULT_RETRY_SCHEDULE retries a declined charge after 1, 3, then 5 days (4
 * total attempts) before giving up — a gentle dunning cadence. */
export const DEFAULT_RETRY_SCHEDULE = [86400, 259200, 432000];

/** tick claims every due subscription, rates + charges its period, and records the
 * outcome — the TS twin of the Go scheduler.Tick. A decline enters dunning: it is
 * retried on the backoff schedule (a fresh idempotency key per attempt), then the
 * subscription is frozen past_due once the schedule is exhausted. A per-subscription
 * system error leaves the lease (retried after it expires) and never blocks the
 * others; a store error stops the tick. A Cloudflare Worker calls this from scheduled(). */
export async function tick(store: Store, gw: Gateway, now: number, opt: TickOptions = {}): Promise<TickResult> {
  const lease = opt.leaseSeconds ?? 300;
  const worker = opt.worker ?? "monetakit-worker"; // names the runtime (Go defaults to "planfiled"); informational — the claim keys on lease_until, not the owner
  const max = opt.maxPerTick ?? 1000;
  const retrySchedule = opt.retrySchedule ?? DEFAULT_RETRY_SCHEDULE;
  const errors: string[] = [];
  let attempted = 0;

  while (attempted < max) {
    let claimed;
    try {
      claimed = await store.claimDue(now, lease, worker);
    } catch (e) {
      errors.push(`claim: ${e}`);
      break; // store error stops the tick
    }
    if (!claimed) break;
    attempted++;

    try {
      // The store hands lines over as stored; a bad template is a per-subscription
      // fault (lease left, retried after expiry) — it must never stop the tick.
      const lines = JSON.parse(claimed.lines) as Line[];
      if (!Array.isArray(lines)) throw new Error(`bad lines: not an array`);
      const res = await processPeriod(gw, {
        subscription: claimed.subscription,
        periodStart: claimed.periodStart,
        attempt: claimed.attempts, // fresh idempotency key per dunning attempt
        customer: claimed.customer,
        currency: claimed.currency,
        lines,
      });
      // `||` (not `??`) so an empty gateway status normalizes to "unknown" too,
      // matching the Go scheduler's outcome().
      const status = res.skipped ? "skipped" : res.charge?.status || "unknown";
      const charge = { amount: res.amount, status, providerRef: res.charge?.providerRef };
      const base = {
        subscription: claimed.subscription,
        periodStart: claimed.periodStart,
        attempt: claimed.attempts,
        amount: res.amount,
        currency: claimed.currency,
        providerRef: res.charge?.providerRef,
      };

      // A decline enters dunning: retry with backoff, then freeze past_due.
      if (status === "failed") {
        if (claimed.attempts < retrySchedule.length) {
          await store.reschedule(claimed.subscription, now + retrySchedule[claimed.attempts], claimed.attempts + 1);
          await emit(opt, errors, { ...base, type: "failed" });
        } else {
          const next = claimed.periodStart + claimed.intervalSeconds;
          await store.complete(claimed.subscription, claimed.periodStart, charge, next, now, "past_due");
          await emit(opt, errors, { ...base, type: "past_due" });
        }
        continue;
      }

      // Succeeded or skipped: resolve and advance to the next period.
      const next = claimed.periodStart + claimed.intervalSeconds;
      await store.complete(claimed.subscription, claimed.periodStart, charge, next, now, "active");
      const type = res.skipped ? "skipped" : claimed.attempts > 0 ? "recovered" : "charged";
      await emit(opt, errors, { ...base, type });
    } catch (e) {
      // system error (not a decline): leave the lease -> retried after it expires.
      errors.push(`${claimed.subscription}: ${e}`);
    }
  }
  return { attempted, errors };
}

// emit runs the notify hook after a resolution — a notification failure is logged,
// never fatal (the period already resolved durably).
async function emit(opt: TickOptions, errors: string[], e: Event): Promise<void> {
  if (!opt.notify) return;
  try {
    await opt.notify(e);
  } catch (err) {
    errors.push(`notify ${e.subscription} ${e.type}: ${err}`);
  }
}

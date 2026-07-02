import { processPeriod, type Gateway } from "./engine.ts";
import type { Store } from "./store.ts";

export type TickOptions = {
  leaseSeconds?: number; // crash-recovery lease on a claim (default 300)
  worker?: string; // lease owner (default "monetakit-worker")
  maxPerTick?: number; // bound catch-up (default 1000)
  retrySchedule?: number[]; // dunning backoff (seconds) per failed charge; default 1d,3d,5d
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
  const worker = opt.worker ?? "monetakit-worker";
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
      const res = await processPeriod(gw, {
        subscription: claimed.subscription,
        periodStart: claimed.periodStart,
        attempt: claimed.attempts, // fresh idempotency key per dunning attempt
        customer: claimed.customer,
        currency: claimed.currency,
        lines: claimed.lines,
      });
      const status = res.skipped ? "skipped" : res.charge?.status ?? "unknown";
      const charge = { amount: res.amount, status, providerRef: res.charge?.providerRef };

      // A decline enters dunning: retry with backoff, then freeze past_due.
      if (status === "failed") {
        if (claimed.attempts < retrySchedule.length) {
          await store.reschedule(claimed.subscription, now + retrySchedule[claimed.attempts], claimed.attempts + 1);
        } else {
          const next = claimed.periodStart + claimed.intervalSeconds;
          await store.complete(claimed.subscription, claimed.periodStart, charge, next, now, "past_due");
        }
        continue;
      }

      // Succeeded or skipped: resolve and advance to the next period.
      const next = claimed.periodStart + claimed.intervalSeconds;
      await store.complete(claimed.subscription, claimed.periodStart, charge, next, now, "active");
    } catch (e) {
      // system error (not a decline): leave the lease -> retried after it expires.
      errors.push(`${claimed.subscription}: ${e}`);
    }
  }
  return { attempted, errors };
}

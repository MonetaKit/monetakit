import { processPeriod, type Gateway } from "./engine.ts";
import type { Store } from "./store.ts";

export type TickOptions = {
  leaseSeconds?: number; // claim lease + retry backoff (default 300)
  worker?: string; // lease owner (default "monetakit-worker")
  maxPerTick?: number; // bound catch-up (default 1000)
};

export type TickResult = { attempted: number; errors: string[] };

/** tick claims every due subscription, rates + charges its period, and records the
 * outcome — the TS twin of the Go scheduler.Tick. A per-subscription failure leaves
 * the lease (excluded until it expires -> backoff) and never blocks the others; a
 * store error stops the tick. A Cloudflare Worker calls this from scheduled(). */
export async function tick(store: Store, gw: Gateway, now: number, opt: TickOptions = {}): Promise<TickResult> {
  const lease = opt.leaseSeconds ?? 300;
  const worker = opt.worker ?? "monetakit-worker";
  const max = opt.maxPerTick ?? 1000;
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
        customer: claimed.customer,
        currency: claimed.currency,
        lines: claimed.lines,
      });
      const status = res.skipped ? "skipped" : res.charge?.status ?? "unknown";
      const next = claimed.periodStart + claimed.intervalSeconds;
      await store.complete(
        claimed.subscription,
        claimed.periodStart,
        { amount: res.amount, status, providerRef: res.charge?.providerRef },
        next,
        now,
      );
    } catch (e) {
      // leave the lease -> this one is excluded until it expires, then retried.
      errors.push(`${claimed.subscription}: ${e}`);
    }
  }
  return { attempted, errors };
}

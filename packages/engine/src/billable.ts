import { ratePrice, type Charge, type PriceVersion } from "./rating.ts";

export type UsagePoint = { quantity: number; at: number };

/** aggregate reduces a period's usage events to a quantity per the meter formula
 * (sum | count | last, matching Stripe's billing meters). Included quota is NOT
 * subtracted here — it's a free first tier on the overage price. */
export function aggregate(points: UsagePoint[], formula: string): number {
  switch (formula) {
    case "sum":
    case "":
      return points.reduce((s, p) => s + p.quantity, 0);
    case "count":
      return points.length;
    case "last": {
      if (points.length === 0) return 0;
      let last = points[0];
      for (const p of points) if (p.at >= last.at) last = p;
      return last.quantity;
    }
    default:
      throw new Error(`rating: unknown aggregation ${formula}`);
  }
}

/** billable = max(0, aggregated - included) — for a plain metered price without a
 * free tier, or to surface the overage count directly. */
export function billable(aggregated: number, included: number): number {
  return aggregated <= included ? 0 : aggregated - included;
}

/** rateUsage aggregates a period's usage and rates it: events -> quantity -> amount. */
export function rateUsage(v: PriceVersion, points: UsagePoint[], formula: string): Charge {
  return ratePrice(v, aggregate(points, formula));
}

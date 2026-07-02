import { ratePrice, type PriceVersion } from "./rating.ts";
import { rateUsage, type UsagePoint } from "./billable.ts";

export type ChargeResult = { status: string; providerRef?: string };

/** Gateway collects a rated period charge off-session — a Cloudflare Worker wires
 * this to Stripe (a PaymentIntent via fetch). */
export type Gateway = (opts: {
  customer: string;
  amount: number;
  currency: string;
  idempotencyKey: string;
  description?: string;
}) => Promise<ChargeResult>;

export type Line = {
  key: string;
  price: PriceVersion;
  metered?: boolean;
  quantity?: number;
  usage?: UsagePoint[];
  formula?: string;
};

export type Period = {
  subscription: string;
  periodStart: number;
  customer: string;
  currency: string;
  lines: Line[];
};

export type Result = {
  amount: number;
  lines: { key: string; amount: number }[];
  charge?: ChargeResult;
  skipped?: boolean;
};

/** processPeriod rates every line, sums, then collects the total off-session with
 * a period-scoped idempotency key ("<subscription>:<periodStart>") — the TS twin
 * of the Go engine.ProcessPeriod. A zero total skips the charge. */
export async function processPeriod(gw: Gateway, p: Period): Promise<Result> {
  const res: Result = { amount: 0, lines: [] };
  for (const ln of p.lines) {
    const c = ln.metered
      ? rateUsage(ln.price, ln.usage ?? [], ln.formula ?? "sum")
      : ratePrice(ln.price, ln.quantity ?? 0);
    res.amount += c.amount;
    res.lines.push({ key: ln.key, amount: c.amount });
  }
  if (res.amount === 0) {
    res.skipped = true;
    return res;
  }
  res.charge = await gw({
    customer: p.customer,
    amount: res.amount,
    currency: p.currency,
    idempotencyKey: `${p.subscription}:${p.periodStart}`,
    description: `${p.subscription} period ${p.periodStart}`,
  });
  return res;
}

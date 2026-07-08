// The self-managed rater — the TS twin of the Go `rating` package, kept in
// lockstep by the shared conformance vectors (conformance/rating/vectors.json).
// Amounts are in the currency's smallest unit.

export type Tier = { upTo: number | "inf"; amountDecimal?: string; flatAmount?: number };

export type PriceVersion = {
  amount?: number; // per-unit integer
  amountDecimal?: string; // fractional per-unit (Stripe unit_amount_decimal)
  tiersMode?: "graduated" | "volume";
  tiers?: Tier[];
};

export type Line = { description: string; quantity: number; amount: number };
export type Charge = { amount: number; lines: Line[] };

// Exact decimal math via BigInt fractions — mirrors the Go rater's math/big.Rat
// so fractional per-unit prices don't drift; rounded half-up to the smallest unit.
type Frac = { n: bigint; d: bigint };

// Canonical amount_decimal grammar (Stripe unit_amount_decimal: optional sign,
// digits, optional fraction). Rejecting anything else — "1.5.5", "1e3" — keeps the
// TS rater in lockstep with the Go rater's parseDecimal on which strings are money.
const decimalRe = /^-?\d+(\.\d+)?$/;

function parseDec(s: string): Frac {
  if (!decimalRe.test(s)) throw new Error(`rating: bad amount_decimal ${s}`);
  const neg = s.startsWith("-");
  const t = neg ? s.slice(1) : s;
  const [i, f = ""] = t.split(".");
  const n = BigInt((i || "0") + f) * (neg ? -1n : 1n);
  return { n, d: 10n ** BigInt(f.length) };
}
const fracAdd = (a: Frac, b: Frac): Frac => ({ n: a.n * b.d + b.n * a.d, d: a.d * b.d });
const fracMulInt = (a: Frac, k: bigint): Frac => ({ n: a.n * k, d: a.d });
// Amounts are integer smallest-units. Go rates them as int64; JS `number` is exact
// only below 2^53, so guard the boundary and throw rather than silently drift from
// the Go rater. Below 2^53 the two agree exactly; above it TS refuses.
function toAmount(n: bigint): number {
  if (n > BigInt(Number.MAX_SAFE_INTEGER)) throw new Error(`rating: amount ${n} exceeds MAX_SAFE_INTEGER`);
  return Number(n);
}
// round half-up (amounts are non-negative): floor((n/d) + 1/2).
const roundHalfUp = (a: Frac): number => toAmount((2n * a.n + a.d) / (2n * a.d));

function tierBound(t: Tier): { up: number; inf: boolean } {
  if (t.upTo === "inf" || t.upTo == null) return { up: 0, inf: true };
  // A non-"inf" string upTo (e.g. "100" from raw DB JSON) is rejected, matching the
  // Go rater — never silently coerced via Number().
  if (typeof t.upTo !== "number") throw new Error(`rating: non-inf string upTo ${t.upTo}`);
  return { up: t.upTo, inf: false };
}

function tierSubtotal(t: Tier, units: number): Frac {
  let sub: Frac = { n: 0n, d: 1n };
  if (t.amountDecimal) sub = fracMulInt(parseDec(t.amountDecimal), BigInt(units));
  if (t.flatAmount) sub = fracAdd(sub, { n: BigInt(t.flatAmount), d: 1n });
  return sub;
}

/** ratePrice computes the charge for `quantity` units of a price version. */
export function ratePrice(v: PriceVersion, quantity: number): Charge {
  if (quantity < 0) throw new Error(`rating: negative quantity ${quantity}`);
  if (!v.tiers || v.tiers.length === 0) return ratePerUnit(v, quantity);
  if (v.tiersMode === "graduated") return rateGraduated(v.tiers, quantity);
  if (v.tiersMode === "volume") return rateVolume(v.tiers, quantity);
  throw new Error(`rating: unknown tiers_mode ${v.tiersMode}`);
}

function ratePerUnit(v: PriceVersion, q: number): Charge {
  const total = v.amountDecimal
    ? roundHalfUp(fracMulInt(parseDec(v.amountDecimal), BigInt(q)))
    : toAmount(BigInt(v.amount ?? 0) * BigInt(q));
  return { amount: total, lines: [{ description: "per unit", quantity: q, amount: total }] };
}

// each tier's rate applies to the units that fall within its band.
function rateGraduated(tiers: Tier[], q: number): Charge {
  const lines: Line[] = [];
  let total: Frac = { n: 0n, d: 1n };
  let lower = 0;
  let remaining = q;
  for (let i = 0; i < tiers.length; i++) {
    const { up, inf } = tierBound(tiers[i]);
    let band = remaining;
    if (!inf) {
      const cap = up - lower;
      if (cap < band) band = cap;
    }
    if (band < 0) band = 0;
    if (band > 0) {
      const sub = tierSubtotal(tiers[i], band);
      total = fracAdd(total, sub);
      lines.push({ description: `tier ${i + 1}`, quantity: band, amount: roundHalfUp(sub) });
      remaining -= band;
    }
    lower = up;
    if (inf || remaining <= 0) break;
  }
  return { amount: roundHalfUp(total), lines };
}

// the whole quantity is charged at the single tier it falls into.
function rateVolume(tiers: Tier[], q: number): Charge {
  for (let i = 0; i < tiers.length; i++) {
    const { up, inf } = tierBound(tiers[i]);
    if (inf || q <= up) {
      const amt = roundHalfUp(tierSubtotal(tiers[i], q));
      return { amount: amt, lines: [{ description: `tier ${i + 1}`, quantity: q, amount: amt }] };
    }
  }
  throw new Error(`rating: quantity ${q} exceeds all volume tiers`);
}

// @monetakit/sdk — runtime entitlement checks.
//
// Pure and PSP-agnostic: given a plan's entitlements (from the compiled IR) and
// a customer's current usage, decide whether a feature is allowed. State (which
// plan the customer is on, current usage) is supplied by the caller, so this
// works the same whether that state comes from the app's DB or the engine.
//
// This is the reference implementation. Every other language's check() must
// reproduce it exactly — enforced by the shared conformance vectors
// (conformance/entitlements/vectors.json).

export type Tier = { upTo: number | "inf"; amount: number };
export type Overage = number | { tiers: Tier[]; basis?: "overage_units" | "total_usage" };

/** boolean feature -> granted; number -> included quota; object -> quota + overage. */
export type Entitlement = boolean | number | { included: number; overage?: Overage };

export type Entitlements = Record<string, Entitlement>;
export type Usage = Record<string, number>;

export interface CheckResult {
  allowed: boolean;
  /** remaining seat/meter quota (0 once at/over the included amount) */
  remaining?: number;
  reason?: string;
}

/**
 * checkFeature is the conformance-level primitive: is `feature` allowed given a
 * plan's entitlements and the customer's usage?
 */
export function checkFeature(entitlements: Entitlements, usage: Usage, feature: string): CheckResult {
  const ent = entitlements[feature];
  if (ent === undefined) return { allowed: false, reason: "not entitled" };
  if (typeof ent === "boolean") return { allowed: ent };

  const included = typeof ent === "number" ? ent : ent.included;
  const used = usage[feature] ?? 0;

  if (used < included) return { allowed: true, remaining: included - used };

  const hasOverage = typeof ent === "object" && ent.overage !== undefined;
  if (hasOverage) return { allowed: true, remaining: 0, reason: "into overage" };
  return { allowed: false, remaining: 0, reason: "limit reached" };
}

/** Minimal shape of the compiled Planfile this SDK reads (products -> entitlements). */
export interface IRLite {
  products: Record<string, { entitlements: Entitlements }>;
}

export interface Customer {
  product: string;
  usage?: Usage;
}

/** check resolves the customer's product from the compiled Planfile, then delegates to checkFeature. */
export function check(ir: IRLite, customer: Customer, feature: string): CheckResult {
  const product = ir.products[customer.product];
  if (!product) return { allowed: false, reason: "unknown product" };
  return checkFeature(product.entitlements, customer.usage ?? {}, feature);
}

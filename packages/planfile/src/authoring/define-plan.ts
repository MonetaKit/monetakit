/**
 * Authoring layer — the TypeScript surface users write.
 *
 * `definePlan()` gives type safety + autocomplete + computability, and can be imported by the runtime
 * (runtime co-location). The compiler evaluates it once and, after expanding syntactic sugar, produces the JSON IR
 * (see src/core/ir.ts, examples/planfile.lock.json).
 *
 * This is a skeleton; it is not yet wired up to the compiler/provider.
 */

// ─── Features ────────────────────────────────────────────────────────────────

export type FeatureDef =
  | { type: "boolean" }
  | { type: "seat" }
  | { type: "meter"; aggregation: "sum" | "max" | "last"; unit: string };

// ─── Money & cycles ──────────────────────────────────────────────────────────

export type Currency = "usd" | "eur" | "brl" | "twd" | (string & {});

export interface Duration {
  count: number;
  unit: "day" | "week" | "month" | "year";
}

export type Phase =
  | { kind: "trial"; duration: Duration; amount: 0 }
  | {
      kind: "recurring";
      every: Duration;
      amount: number; // smallest currency unit (cents)
      timing?: "advance" | "arrears"; // start/end of period, defaults to advance
      cycles?: number | "infinite"; // finite number of cycles or infinite
    };

export interface BillingCycle {
  usageType?: "licensed" | "metered"; // defaults to licensed
  anchor?: "signup" | "first_of_month"; // defaults to signup
  proration?: "create_prorations" | "none"; // defaults to create_prorations
  phases: Phase[];
}

// ─── Entitlements ────────────────────────────────────────────────────────────

export type Entitlement =
  | boolean // for boolean features
  | number // for seat/meter: included quota
  | {
      included: number;
      overage?: number | { tiers: Array<{ upTo: number | "inf"; amount: number }> };
    };

// ─── Plans ───────────────────────────────────────────────────────────────────

/** The price for one region. The same Plan's entitlements / billing are shared across regions. */
export interface RegionalPrice {
  amount: number; // smallest currency unit
  currency: Currency;
  taxInclusive?: boolean;
}

export interface PlanDef {
  displayName: string;
  status?: "active" | "archived" | "deprecated"; // omitted is treated as active; deletion must be explicitly archived (see docs/06)
  managedBy?: "self" | "provider"; // who runs the recurring cycle (see docs/02); omitted is decided by provider capability
  entitlements: Record<string, Entitlement>; // provider-agnostic
  pricing: Record<string /* region */, RegionalPrice>; // regional price matrix
  billing: BillingCycle | ShorthandBilling; // supports single-phase syntactic sugar
}

/** Single-phase syntactic sugar: `{ every, amount }` -> automatically expanded into one recurring phase. */
export interface ShorthandBilling {
  every: Duration;
  amount?: number; // when omitted, uses pricing[region].amount
  trialDays?: number;
}

// ─── Top-level config ────────────────────────────────────────────────────────

export interface PlanfileConfig {
  features: Record<string, FeatureDef>;
  plans: Record<string, PlanDef>;
  routing: Record<string /* region */, string /* provider name */>;
  providers: Record<
    string,
    { mode: "test" | "live"; account?: string; [k: string]: unknown }
  >;
}

/** Authoring-layer entry point. Returns the original object (for runtime import); the compiler evaluates it separately to produce the IR. */
export function definePlan<const T extends PlanfileConfig>(config: T): T {
  return config;
}

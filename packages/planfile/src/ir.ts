/**
 * Canonical IR — the deterministic structure the compiler produces after evaluating planfile.ts.
 *
 * This is what plan/apply actually operates on, and also the target that an LLM / dashboard
 * should generate against (constrainable by JSON Schema). See examples/planfile.lock.json for an instance.
 *
 * Differences from the authoring layer (src/authoring/define-plan.ts):
 *  - Syntactic sugar is expanded (single-phase billing -> full phases)
 *  - Every entity has a stable logical key and content hash
 *  - Logical prices are expanded into a version chain (priceVersions)
 *  - Records the mapping from logical -> N-provider object IDs (fan-out across multiple providers)
 */

export interface IR {
  version: 1;
  features: Record<string, IRFeature>;
  plans: Record<string, IRPlan>;
  routing: Record<string /* region */, string /* provider */>;
  providers: Record<string, IRProvider>;
}

export interface IRFeature {
  key: string; // e.g. "feature:apiCalls"
  hash: string; // sha256(content)
  type: "boolean" | "seat" | "meter";
  aggregation?: "sum" | "max" | "last";
  unit?: string;
}

export interface IRPlan {
  key: string; // e.g. "plan:pro"
  hash: string;
  displayName: string;
  status: "active" | "archived" | "deprecated";
  managedBy: "self" | "provider";
  entitlements: Record<string, unknown>;
  billing: IRBillingCycle;
  /** region -> logical price (each containing a version chain) */
  prices: Record<string, IRLogicalPrice>;
}

export interface IRBillingCycle {
  usageType: "licensed" | "metered";
  anchor: "signup" | "first_of_month";
  proration: "create_prorations" | "none";
  phases: Array<
    | { kind: "trial"; duration: IRDuration; amount: 0 }
    | {
        kind: "recurring";
        every: IRDuration;
        amount: number;
        timing: "advance" | "arrears";
        cycles: number | "infinite";
      }
  >;
}

export interface IRDuration {
  count: number;
  unit: "day" | "week" | "month" | "year";
}

/** Logical price: the price for one region, expanded into an immutable version chain. */
export interface IRLogicalPrice {
  key: string; // e.g. "plan:pro:price:US"
  currency: string;
  taxInclusive: boolean;
  versions: IRPriceVersion[];
}

export interface IRPriceVersion {
  v: number;
  amount: number;
  hash: string;
  status: "current" | "retained" | "archived";
  /** logical -> the concrete object ID on each provider (fan-out across multiple providers). null = not yet applied. */
  providerIds: Record<string /* provider */, string | null>;
}

export interface IRProvider {
  mode: "test" | "live";
  account?: string;
}

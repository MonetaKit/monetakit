/**
 * Canonical IR — the TypeScript mirror of schema/ir.schema.json (the compiled
 * Planfile, planfile.lock.json). The Go compiler emits it; JS consumers (SDK,
 * codegen, dashboards, LLMs) generate and read it. See examples/planfile.lock.json
 * for an instance.
 *
 * Hand-maintained: test/schema_sync.test.ts holds this file to the schema
 * (every schema property and enum value must appear here, and vice versa), the
 * same discipline as Go's planfile/schema_sync_test.go.
 */

export interface IR {
  version: 1;
  /** featureKey -> feature */
  features: Record<string, IRFeature>;
  /** productKey -> product */
  products: Record<string, IRProduct>;
  /** currency -> provider name (one catalog fanned out to multiple PSPs) */
  routing: Record<string, string>;
  providers: Record<string, IRProvider>;
}

export interface IRFeature {
  key: string; // "feature:<name>"
  hash: IRHash;
  type: "boolean" | "seat" | "meter";
  aggregation?: "sum" | "count" | "last"; // required for meter
  unit?: string; // required for meter
}

export interface IRProduct {
  key: string; // "product:<name>"
  hash: IRHash;
  displayName: string;
  status: "active" | "archived" | "deprecated";
  /** who runs recurring billing: our engine (self) or the PSP (provider) */
  managedBy: "self" | "provider";
  entitlements: Record<string, IREntitlement>;
  /** price label -> logical price (each with its own currency and billing mode) */
  prices: Record<string, IRLogicalPrice>;
}

/** boolean feature -> bool; seat/meter -> included quota or {included, overage}. */
export type IREntitlement =
  | boolean
  | number
  | { included: number; overage?: IROverage };

/** Per-extra-unit amount (smallest currency unit), or tiered. */
export type IROverage =
  | number
  | { tiers: IRTier[]; basis?: "overage_units" | "total_usage" };

export interface IRTier {
  upTo: number | "inf";
  amount: number;
}

/** Logical price: one currency + billing mode, expanded into an immutable version chain. */
export interface IRLogicalPrice {
  key: string; // "product:<p>:price:<label>"
  currency: string; // lowercase ISO 4217
  taxInclusive: boolean;
  /** present => subscription price; absent => one-time price */
  recurring?: IRRecurring;
  /** immutable version chain (= change history) */
  versions: IRPriceVersion[];
}

export interface IRRecurring {
  interval: "day" | "week" | "month" | "year";
  count?: number; // defaults to 1
  usageType?: "licensed" | "metered"; // omitted => licensed
  meter?: string; // meter/feature reference; required for metered prices
}

export interface IRPriceTier {
  upTo: number | "inf";
  amountDecimal?: string;
  flatAmount?: number;
}

export interface IRPriceVersion {
  v: number;
  amount: number; // smallest currency unit (per-unit integer)
  amountDecimal?: string; // fractional per-unit price (Stripe unit_amount_decimal)
  tiers?: IRPriceTier[];
  tiersMode?: "graduated" | "volume";
  hash: IRHash;
  /** current=new customers; retained=still referenced by active subscribers, never deleted; archived=reclaimable */
  status: "current" | "retained" | "archived";
  /** provider name -> the concrete object on that provider */
  providerIds: Record<string, IRProviderBinding>;
}

export interface IRProviderBinding {
  status: "created" | "pending" | "unmanaged";
  id: string | null; // created => string; pending/unmanaged => null
}

export interface IRProvider {
  mode: "test" | "live";
  account?: string;
}

export type IRHash = `sha256:${string}`;

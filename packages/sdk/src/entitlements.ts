/**
 * Runtime entitlement checks — provider-agnostic, inherently consistent across PSPs and countries.
 *
 * Because PayPal/Braintree/TW have no concept of entitlements, the source of truth for entitlements
 * always lives in our layer (see docs/04). `check()` does not care which PSP or which country the customer paid through.
 *
 * Co-located with the authoring layer: it imports the same config types, so price/quota changes sync automatically. Skeleton sketch.
 */

import type { PlanfileConfig, Entitlement } from "planfile";

export interface CustomerBilling {
  customerId: string;
  planKey: string; // current plan, e.g. "pro"
  region: string; // determines the billing provider, but does not affect entitlement
  /** current-period usage for meter-type features */
  usage?: Record<string, number>;
}

export interface CheckResult {
  allowed: boolean;
  reason?: string;
  remaining?: number; // remaining seat/meter quota
}

export class Entitlements<T extends PlanfileConfig> {
  constructor(private readonly config: T) {}

  /**
   * `billing.check(customer, "sso")` — for a boolean feature, returns whether it is granted;
   * for seat/meter, returns whether quota remains + how much is remaining.
   */
  check(customer: CustomerBilling, feature: keyof T["features"]): CheckResult {
    const plan = this.config.plans[customer.planKey];
    if (!plan) return { allowed: false, reason: "unknown plan" };

    const ent = plan.entitlements[feature as string] as Entitlement | undefined;
    if (ent === undefined) return { allowed: false, reason: "not entitled" };

    if (typeof ent === "boolean") return { allowed: ent };

    const included = typeof ent === "number" ? ent : ent.included;
    const used = customer.usage?.[feature as string] ?? 0;
    const remaining = included - used;
    const hasOverage = typeof ent === "object" && ent.overage !== undefined;

    return {
      allowed: remaining > 0 || hasOverage,
      remaining: Math.max(0, remaining),
      reason: remaining > 0 ? undefined : hasOverage ? "into overage" : "limit reached",
    };
  }
}

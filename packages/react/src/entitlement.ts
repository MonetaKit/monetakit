import { check, type CheckResult } from "@monetakit/sdk";
import { useMoneta } from "./context.ts";
import type { FeatureName } from "./types.ts";

/** useEntitlement checks a feature for the current customer against the catalog. */
export function useEntitlement(feature: FeatureName): CheckResult {
  const { catalog, customer } = useMoneta();
  return check(catalog, customer, feature as string);
}

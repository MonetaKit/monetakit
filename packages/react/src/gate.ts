import type { ReactNode } from "react";
import { useEntitlement } from "./entitlement.ts";
import type { FeatureName } from "./types.ts";

export interface GateProps {
  feature: FeatureName;
  children?: ReactNode;
  /** rendered when the feature is NOT allowed (e.g. an upgrade prompt) */
  fallback?: ReactNode;
}

/** Gate renders its children only when the current customer is entitled to
 * `feature`; otherwise it renders `fallback` (or nothing). */
export function Gate(props: GateProps): ReactNode {
  const { allowed } = useEntitlement(props.feature);
  return allowed ? (props.children ?? null) : (props.fallback ?? null);
}

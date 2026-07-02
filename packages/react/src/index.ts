// @monetakit/react — React bindings over @monetakit/sdk.
//
// Wrap your app in <MonetaProvider catalog customer>, then gate UI with
// <Gate feature="…">, read entitlements with useEntitlement("…"), and render
// pricing with <PricingTable>. Run `moneta codegen` to type feature names to
// your Planfile (augments FeatureRegistry) so a typo is a compile error.
export * from "./types.ts";
export * from "./context.ts";
export * from "./entitlement.ts";
export * from "./gate.ts";
export * from "./prices.ts";

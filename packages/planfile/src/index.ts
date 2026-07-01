// planfile (JS side) — IR types + JSON Schema for the open pricing-as-code format.
//
// NOTE: HCL parsing/compilation lives in the Go toolchain (the `moneta` CLI).
// This package only ever handles the emitted IR JSON — types for JS consumers
// (@monetakit/sdk, codegen) plus schema validation. There is exactly ONE HCL
// parser (Go); everything here is downstream of IR JSON.

export * from "./ir";
export * from "./authoring/define-plan"; // optional TS authoring — compiles to the same IR

// TODO(validate): validateIR(x) against ../../schema/ir.schema.json (ajv)

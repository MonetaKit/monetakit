// Package core is the MonetaKit engine: plan/diff/apply, state, migration ledger,
// prevent-destroy, retain-while-referenced, region fan-out. Provider-agnostic;
// drives adapters. The self-managed recurring engine (scheduler/ledger) lives
// under cmd/planfiled.
package core

const Version = "0.0.0"

// TODO:
//   Plan(ir, adapters, state)  -> per-PSP diff incl. immutable-price migrations
//   Apply(plan, adapters)      -> ApplyResult; update state; write pac.hash metadata
//   MigrationLedger, drift detection (live hash vs config hash).

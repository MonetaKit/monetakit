// Package entitlements is MonetaKit's runtime entitlement check for the Go spine:
// given a plan's entitlements (from the compiled Planfile IR) and a customer's
// current usage, decide whether a feature is allowed. Pure and PSP-agnostic; the
// caller supplies state (which product the customer is on, current usage), so it
// works the same whether that state comes from an app's DB or the engine.
//
// The TypeScript SDK's check() is the reference implementation; this Go port is
// held to the same behavior by the shared conformance vectors
// (conformance/entitlements/vectors.json).
package entitlements

import "github.com/monetakit/monetakit/planfile"

// CheckResult is the outcome of a check — mirrors the TS SDK's CheckResult.
type CheckResult struct {
	Allowed bool `json:"allowed"`
	// Remaining is the seat/meter quota left (0 once at/over the included amount);
	// nil for a boolean feature or one the plan doesn't grant, matching the TS
	// `remaining?: number`.
	Remaining *int64 `json:"remaining,omitempty"`
	Reason    string `json:"reason,omitempty"`
}

// CheckFeature is the conformance primitive: is `feature` allowed given a plan's
// entitlements and the customer's usage? entitlements values are the raw IR shapes
// (bool | number | {included, overage}); usage is per-feature counts.
func CheckFeature(entitlements map[string]any, usage map[string]int64, feature string) CheckResult {
	ent, ok := entitlements[feature]
	if !ok {
		return CheckResult{Allowed: false, Reason: "not entitled"}
	}
	if b, isBool := ent.(bool); isBool {
		return CheckResult{Allowed: b}
	}

	included, hasOverage := quota(ent)
	used := usage[feature] // 0 when the customer has no recorded usage

	if used < included {
		rem := included - used
		return CheckResult{Allowed: true, Remaining: &rem}
	}
	zero := int64(0)
	if hasOverage {
		return CheckResult{Allowed: true, Remaining: &zero, Reason: "into overage"}
	}
	return CheckResult{Allowed: false, Remaining: &zero, Reason: "limit reached"}
}

// quota extracts the included amount and whether an overage is configured from a
// non-boolean entitlement: a bare number is the included quota (no overage); an
// object is {included, overage?}.
func quota(ent any) (included int64, hasOverage bool) {
	if obj, isObj := ent.(map[string]any); isObj {
		_, hasOverage = obj["overage"]
		return toInt64(obj["included"]), hasOverage
	}
	return toInt64(ent), false
}

// toInt64 coerces a JSON number (unmarshaled as float64) or a Go integer to int64.
func toInt64(v any) int64 {
	switch n := v.(type) {
	case float64:
		return int64(n)
	case int:
		return int64(n)
	case int64:
		return n
	}
	return 0
}

// Customer is a customer's plan membership plus current usage.
type Customer struct {
	Product string
	Usage   map[string]int64
}

// Check resolves the customer's product from the compiled Planfile, then delegates
// to CheckFeature — the Go twin of the TS SDK's check().
func Check(ir planfile.IR, c Customer, feature string) CheckResult {
	p, ok := ir.Products[c.Product]
	if !ok {
		return CheckResult{Allowed: false, Reason: "unknown product"}
	}
	return CheckFeature(p.Entitlements, c.Usage, feature)
}

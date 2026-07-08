package entitlements

import (
	"testing"

	"github.com/monetakit/monetakit/planfile"
)

func TestCheckFeature_remainingIsNilForBooleanAndUnentitled(t *testing.T) {
	// The vectors assert remaining only when present; pin here that it is truly
	// absent (nil), not 0, for a boolean feature and an ungranted one — matching
	// the TS `remaining?: number`.
	if r := CheckFeature(map[string]any{"sso": true}, nil, "sso"); r.Remaining != nil {
		t.Errorf("boolean feature should have nil remaining, got %d", *r.Remaining)
	}
	if r := CheckFeature(map[string]any{}, nil, "sso"); r.Remaining != nil {
		t.Errorf("ungranted feature should have nil remaining, got %d", *r.Remaining)
	}
}

func TestCheckFeature_acceptsGoIntEntitlements(t *testing.T) {
	// The IR unmarshals numbers as float64, but a Go caller may pass int/int64
	// literals — both must be treated as the included quota.
	for _, ent := range []any{1000, int64(1000), float64(1000)} {
		r := CheckFeature(map[string]any{"apiCalls": ent}, map[string]int64{"apiCalls": 400}, "apiCalls")
		if !r.Allowed || r.Remaining == nil || *r.Remaining != 600 {
			t.Errorf("included=%T(%v): got %+v, want allowed remaining=600", ent, ent, r)
		}
	}
}

func TestCheck_resolvesProductFromIR(t *testing.T) {
	ir := planfile.IR{Products: map[string]planfile.Product{
		"pro": {Entitlements: map[string]any{
			"sso":      true,
			"seats":    float64(5),
			"apiCalls": map[string]any{"included": float64(100), "overage": float64(1)},
		}},
	}}

	if r := Check(ir, Customer{Product: "pro"}, "sso"); !r.Allowed {
		t.Error("sso should be granted")
	}
	if r := Check(ir, Customer{Product: "pro", Usage: map[string]int64{"seats": 5}}, "seats"); r.Allowed {
		t.Errorf("seats at the cap with no overage should be denied: %+v", r)
	}
	if r := Check(ir, Customer{Product: "pro", Usage: map[string]int64{"apiCalls": 200}}, "apiCalls"); !r.Allowed || r.Reason != "into overage" {
		t.Errorf("apiCalls over quota with overage should be allowed: %+v", r)
	}
}

func TestCheck_unknownProduct(t *testing.T) {
	r := Check(planfile.IR{Products: map[string]planfile.Product{}}, Customer{Product: "ghost"}, "sso")
	if r.Allowed || r.Reason != "unknown product" {
		t.Errorf("unknown product: got %+v", r)
	}
}

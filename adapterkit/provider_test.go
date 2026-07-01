package adapterkit

import (
	"testing"

	"github.com/monetakit/monetakit/planfile"
)

// fakeProvider lets us drive Negotiate with arbitrary capabilities.
type fakeProvider struct{ caps Capabilities }

func (f fakeProvider) Name() string               { return "fake" }
func (f fakeProvider) Capabilities() Capabilities { return f.caps }
func (fakeProvider) Charge(string, Money, ChargeOpts) (ChargeResult, error) {
	return ChargeResult{}, nil
}
func (fakeProvider) Vault(any) (string, error)             { return "", nil }
func (fakeProvider) Read() (CanonicalState, error)         { return CanonicalState{}, nil }
func (fakeProvider) Diff(planfile.IR, CanonicalState) Plan { return Plan{} }
func (fakeProvider) Apply(planfile.IR, CanonicalState, Plan) (ApplyResult, error) {
	return ApplyResult{}, nil
}

func product(managedBy string) planfile.Product {
	return planfile.Product{ManagedBy: managedBy}
}

func recurringProduct(iv planfile.Interval, count int) planfile.Product {
	return planfile.Product{
		ManagedBy: "self",
		Prices: map[string]planfile.LogicalPrice{
			"p": {Recurring: &planfile.Recurring{Interval: iv, Count: count}},
		},
	}
}

// TestNegotiate_intervals: a PSP that declares MaxIntervalCount rejects
// unsupported intervals and interval_counts over the cap, at plan-time.
func TestNegotiate_intervals(t *testing.T) {
	caps := Capabilities{
		RecurringEngine: "native",
		MaxIntervalCount: map[planfile.Interval]int{
			planfile.IntervalWeek: 52, planfile.IntervalMonth: 12, planfile.IntervalYear: 1,
		},
	}
	tests := []struct {
		name    string
		product planfile.Product
		wantLen int
	}{
		{"monthly ok", recurringProduct(planfile.IntervalMonth, 1), 0},
		{"biweekly ok (week x2)", recurringProduct(planfile.IntervalWeek, 2), 0},
		{"year x2 exceeds the 1-year cap", recurringProduct(planfile.IntervalYear, 2), 1},
		{"daily unsupported (not in the map)", recurringProduct(planfile.IntervalDay, 1), 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ir := planfile.IR{Products: map[string]planfile.Product{"x": tt.product}}
			got := Negotiate(ir, fakeProvider{caps: caps})
			if len(got) != tt.wantLen {
				t.Errorf("problems = %d %v, want %d", len(got), got, tt.wantLen)
			}
		})
	}
}

func TestNegotiate(t *testing.T) {
	tests := []struct {
		name    string
		product planfile.Product
		caps    Capabilities
		wantLen int
	}{
		{"self-managed ok", product("self"), Capabilities{RecurringEngine: "native"}, 0},
		{"provider with a native engine ok", product("provider"), Capabilities{RecurringEngine: "native"}, 0},
		{"provider on a pure gateway", product("provider"), Capabilities{RecurringEngine: "none"}, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ir := planfile.IR{Products: map[string]planfile.Product{"p": tt.product}}
			got := Negotiate(ir, fakeProvider{caps: tt.caps})
			if len(got) != tt.wantLen {
				t.Errorf("problems = %d %v, want %d", len(got), got, tt.wantLen)
			}
		})
	}
}

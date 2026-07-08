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

// currencyIR builds an IR with one product/price routed by currency.
func currencyIR(currency string, provider string, versions ...planfile.PriceVersion) planfile.IR {
	return planfile.IR{
		Routing: map[string]string{currency: provider},
		Products: map[string]planfile.Product{
			"pro": {ManagedBy: "self", Prices: map[string]planfile.LogicalPrice{
				"monthly": {Currency: currency, Versions: versions},
			}},
		},
	}
}

func current(amount int) planfile.PriceVersion {
	return planfile.PriceVersion{V: 1, Amount: amount, Status: "current"}
}

// TestNegotiate_currencies: a PSP that declares Currencies rejects unsupported
// currencies and out-of-bounds amounts at plan-time — but only for prices the
// routing actually sends to it, and only for plain current versions.
func TestNegotiate_currencies(t *testing.T) {
	caps := Capabilities{
		RecurringEngine: "native",
		Currencies: map[string]CurrencyLimit{
			"jpy": {Min: 50, Max: 500000},
			"usd": {Min: 50},
		},
	}
	tests := []struct {
		name    string
		ir      planfile.IR
		wantLen int
	}{
		{"within bounds ok", currencyIR("jpy", "fake", current(1000)), 0},
		{"exactly at min ok", currencyIR("jpy", "fake", current(50)), 0},
		{"exactly at max ok", currencyIR("jpy", "fake", current(500000)), 0},
		{"below min", currencyIR("jpy", "fake", current(49)), 1},
		{"above max", currencyIR("jpy", "fake", current(500001)), 1},
		{"no max declared side is unbounded", currencyIR("usd", "fake", current(10_000_000)), 0},
		{"unsupported currency", currencyIR("eur", "fake", current(1000)), 1},
		{"routed to another provider is skipped", currencyIR("eur", "other", current(1000)), 0},
		{"retained version is skipped", currencyIR("jpy", "fake",
			planfile.PriceVersion{V: 1, Amount: 10, Status: "retained"}, current(1000)), 0},
		{"tiered version is skipped", currencyIR("jpy", "fake",
			planfile.PriceVersion{V: 1, Status: "current", Tiers: []planfile.PriceTier{{UpTo: "inf"}}}), 0},
		{"fractional-decimal version is skipped", currencyIR("jpy", "fake",
			planfile.PriceVersion{V: 1, Status: "current", AmountDecimal: "0.05"}), 0},
		{"multiple problems accumulate", planfile.IR{
			Routing: map[string]string{"jpy": "fake", "eur": "fake"},
			Products: map[string]planfile.Product{
				"pro": {ManagedBy: "self", Prices: map[string]planfile.LogicalPrice{
					"m1": {Currency: "jpy", Versions: []planfile.PriceVersion{current(1)}},
					"m2": {Currency: "eur", Versions: []planfile.PriceVersion{current(1000)}},
				}},
			},
		}, 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Negotiate(tt.ir, fakeProvider{caps: caps})
			if len(got) != tt.wantLen {
				t.Errorf("problems = %d %v, want %d", len(got), got, tt.wantLen)
			}
		})
	}
}

// A provider that declares no Currencies skips every currency check.
func TestNegotiate_currenciesUndeclared(t *testing.T) {
	ir := currencyIR("xxx", "fake", current(1))
	if got := Negotiate(ir, fakeProvider{caps: Capabilities{RecurringEngine: "native"}}); len(got) != 0 {
		t.Errorf("problems = %v, want none (no constraints declared)", got)
	}
}

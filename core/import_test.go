package core

import (
	"testing"

	"github.com/monetakit/monetakit/adapterkit"
	"github.com/monetakit/monetakit/planfile"
)

func TestImportIR(t *testing.T) {
	state := adapterkit.CanonicalState{
		Products: map[string]planfile.Product{
			"prod_1": {
				DisplayName: "Pro Plan",
				Prices: map[string]planfile.LogicalPrice{
					"price_m": {Currency: "usd", Recurring: &planfile.Recurring{Interval: "month"}, Versions: []planfile.PriceVersion{{Amount: 2900}}},
					"price_y": {Currency: "usd", Recurring: &planfile.Recurring{Interval: "year"}, Versions: []planfile.PriceVersion{{Amount: 29000}}},
					"price_e": {Currency: "eur", Recurring: &planfile.Recurring{Interval: "month"}, Versions: []planfile.PriceVersion{{Amount: 2500}}},
				},
			},
			"prod_2": {DisplayName: "Enterprise", Prices: map[string]planfile.LogicalPrice{}}, // no price
		},
	}

	ir := ImportIR(state, "stripe")

	pro, ok := ir.Products["pro-plan"]
	if !ok {
		t.Fatalf("expected product key pro-plan; got %v", ir.Products)
	}
	if pro.ManagedBy != "provider" {
		t.Errorf("managedBy: got %s", pro.ManagedBy)
	}
	if len(pro.Prices) != 3 { // relabeled by currency+interval: usd-month, usd-year, eur-month
		t.Errorf("prices: want 3 (usd-month, usd-year, eur-month), got %d: %v", len(pro.Prices), pro.Prices)
	}
	if lp, ok := pro.Prices["usd-month"]; !ok || lp.Recurring == nil || lp.Recurring.Interval != "month" {
		t.Errorf("missing/!recurring usd-month price: %v", pro.Prices)
	}
	if _, ok := ir.Products["enterprise"]; !ok {
		t.Errorf("a price-less product should still be imported: %v", ir.Products)
	}
	if ir.Routing["usd"] != "stripe" {
		t.Errorf("routing: %v", ir.Routing)
	}
	if ir.Providers["stripe"].Mode != "test" {
		t.Errorf("provider not seeded: %v", ir.Providers)
	}
}

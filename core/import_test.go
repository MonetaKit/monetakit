package core

import (
	"testing"

	"github.com/monetakit/monetakit/adapterkit"
	"github.com/monetakit/monetakit/planfile"
)

func TestImportIR(t *testing.T) {
	state := adapterkit.CanonicalState{
		Plans: map[string]planfile.Plan{
			"prod_1": {
				DisplayName: "Pro Plan",
				Billing: planfile.BillingCycle{Phases: []planfile.Phase{
					{Kind: "recurring", Every: &planfile.Duration{Count: 1, Unit: "month"}, Amount: 2900},
				}},
				Prices: map[string]planfile.LogicalPrice{
					"price_m": {Currency: "usd", Versions: []planfile.PriceVersion{{Amount: 2900}}},
					"price_y": {Currency: "usd", Versions: []planfile.PriceVersion{{Amount: 29000}}}, // same currency collapses
					"price_e": {Currency: "eur", Versions: []planfile.PriceVersion{{Amount: 2500}}},
				},
			},
			"prod_2": {DisplayName: "Enterprise", Prices: map[string]planfile.LogicalPrice{}}, // no price
		},
	}

	ir := ImportIR(state, "stripe")

	pro, ok := ir.Plans["pro-plan"]
	if !ok {
		t.Fatalf("expected plan key pro-plan; got %v", ir.Plans)
	}
	if pro.ManagedBy != "provider" {
		t.Errorf("managedBy: got %s", pro.ManagedBy)
	}
	if len(pro.Prices) != 2 { // usd collapsed to one region, eur separate
		t.Errorf("regions: want 2 (USD,EUR), got %d: %v", len(pro.Prices), pro.Prices)
	}
	if _, ok := pro.Prices["USD"]; !ok {
		t.Errorf("missing USD region: %v", pro.Prices)
	}
	if ent := ir.Plans["enterprise"]; len(ent.Billing.Phases) == 0 {
		t.Errorf("a price-less plan should still get a default billing cycle")
	}
	if ir.Routing["USD"] != "stripe" {
		t.Errorf("routing: %v", ir.Routing)
	}
	if ir.Providers["stripe"].Mode != "test" {
		t.Errorf("provider not seeded: %v", ir.Providers)
	}
}

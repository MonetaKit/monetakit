package stripe

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/monetakit/monetakit/adapterkit"
	"github.com/monetakit/monetakit/core"
	"github.com/monetakit/monetakit/planfile"
)

// TestApply_metered: applying a metered catalog creates the Billing Meter first,
// then metered (per-unit fractional) and tiered prices that reference it.
func TestApply_metered(t *testing.T) {
	var meterForm url.Values
	var priceForms []url.Values
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v1/billing/meters":
			meterForm = r.PostForm
			_, _ = w.Write([]byte(`{"id":"mtr_fake"}`))
		case "/v1/prices":
			priceForms = append(priceForms, r.PostForm)
			_, _ = w.Write([]byte(`{"id":"price_fake"}`))
		default:
			_, _ = w.Write([]byte(`{"id":"prod_fake"}`))
		}
	}))
	defer srv.Close()

	ir := planfile.IR{
		Routing: map[string]string{"usd": "stripe"},
		Features: map[string]planfile.Feature{
			"api": {Key: "feature:api", Hash: "sha256:aa", Type: "meter", Aggregation: "sum", Unit: "call"},
		},
		Products: map[string]planfile.Product{
			"api": {
				Key: "product:api", Hash: "sha256:bb",
				Prices: map[string]planfile.LogicalPrice{
					"per_unit": {Key: "product:api:price:per_unit", Currency: "usd",
						Recurring: &planfile.Recurring{Interval: "month", UsageType: "metered", Meter: "api"},
						Versions:  []planfile.PriceVersion{{V: 1, AmountDecimal: "0.1", Hash: "sha256:cc"}}},
					"tiered": {Key: "product:api:price:tiered", Currency: "usd",
						Recurring: &planfile.Recurring{Interval: "month", UsageType: "metered", Meter: "api"},
						Versions: []planfile.PriceVersion{{V: 1, TiersMode: "graduated", Hash: "sha256:dd",
							Tiers: []planfile.PriceTier{{UpTo: 1000, AmountDecimal: "0"}, {UpTo: "inf", AmountDecimal: "0.2"}}}}},
				},
			},
		},
	}

	plan := core.Diff("stripe", ir, adapterkit.CanonicalState{})
	if _, err := New(WithBaseURL(srv.URL), WithAPIKey("x")).Apply(ir, adapterkit.CanonicalState{}, plan); err != nil {
		t.Fatalf("Apply: %v", err)
	}

	// Stripe meters carry no metadata; identity lives in a deterministic event_name.
	if meterForm.Get("default_aggregation[formula]") != "sum" || meterForm.Get("event_name") != "pac_api" {
		t.Errorf("meter not created correctly: %v", meterForm)
	}
	if meterForm.Has("metadata[pac.key]") {
		t.Errorf("meters do not accept metadata: %v", meterForm)
	}

	var perUnit, tiered url.Values
	var puOK, tiOK bool
	for _, f := range priceForms {
		if f.Get("unit_amount_decimal") == "0.1" {
			perUnit, puOK = f, true
		}
		if f.Get("billing_scheme") == "tiered" {
			tiered, tiOK = f, true
		}
	}
	if !puOK {
		t.Fatalf("no per-unit metered price posted: %v", priceForms)
	}
	if perUnit.Get("recurring[usage_type]") != "metered" || perUnit.Get("recurring[meter]") != "mtr_fake" {
		t.Errorf("per-unit metered price wrong: %v", perUnit)
	}
	if !tiOK {
		t.Fatalf("no tiered price posted: %v", priceForms)
	}
	if tiered.Get("tiers_mode") != "graduated" ||
		tiered.Get("tiers[0][up_to]") != "1000" || tiered.Get("tiers[0][unit_amount_decimal]") != "0" ||
		tiered.Get("tiers[1][up_to]") != "inf" || tiered.Get("tiers[1][unit_amount_decimal]") != "0.2" ||
		tiered.Get("recurring[meter]") != "mtr_fake" {
		t.Errorf("tiered price wrong: %v", tiered)
	}
}

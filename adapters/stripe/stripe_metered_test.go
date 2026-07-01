package stripe

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/monetakit/monetakit/core"
	"github.com/monetakit/monetakit/planfile"
)

// Real-shaped Stripe metered prices (captured from the fixtures via
// `stripe prices retrieve --expand tiers`): per-unit fractional, graduated
// tiers, and a licensed base + metered overage on one product.
const meteredProductsJSON = `{"object":"list","has_more":false,"data":[
  {"id":"prod_A","name":"Metered Per Unit","active":true},
  {"id":"prod_B","name":"Metered Tiers","active":true},
  {"id":"prod_C","name":"Pro Overage","active":true}
]}`

const meteredPricesJSON = `{"object":"list","has_more":false,"data":[
  {"id":"price_A","product":"prod_A","currency":"usd","unit_amount":null,"unit_amount_decimal":"0.1","billing_scheme":"per_unit","active":true,
   "recurring":{"interval":"month","interval_count":1,"usage_type":"metered","meter":"mtr_x"}},
  {"id":"price_B","product":"prod_B","currency":"usd","unit_amount":null,"unit_amount_decimal":null,"billing_scheme":"tiered","tiers_mode":"graduated","active":true,
   "tiers":[{"up_to":1000,"unit_amount_decimal":"0","flat_amount":null},{"up_to":null,"unit_amount_decimal":"0.2","flat_amount":null}],
   "recurring":{"interval":"month","interval_count":1,"usage_type":"metered","meter":"mtr_x"}},
  {"id":"price_C_base","product":"prod_C","currency":"usd","unit_amount":2000,"unit_amount_decimal":"2000","billing_scheme":"per_unit","active":true,
   "recurring":{"interval":"month","interval_count":1,"usage_type":"licensed"}},
  {"id":"price_C_over","product":"prod_C","currency":"usd","unit_amount":null,"unit_amount_decimal":"0.1","billing_scheme":"per_unit","active":true,
   "recurring":{"interval":"month","interval_count":1,"usage_type":"metered","meter":"mtr_x"}}
]}`

// TestImport_meteredRoundTrip: Read metered prices, import to a Planfile, and
// confirm the metered specifics survive a recompile (nothing flattened to amount=0).
func TestImport_meteredRoundTrip(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v1/products":
			_, _ = w.Write([]byte(meteredProductsJSON))
		case "/v1/prices":
			_, _ = w.Write([]byte(meteredPricesJSON))
		case "/v1/billing/meters":
			_, _ = w.Write([]byte(`{"object":"list","has_more":false,"data":[]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	live, err := New(WithBaseURL(srv.URL), WithAPIKey("x")).Read()
	if err != nil {
		t.Fatal(err)
	}
	hcl, err := planfile.Decompile(core.ImportIR(live, "stripe"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`usage_type = "metered"`, `meter = "mtr_x"`, `amount_decimal = "0.1"`, `tiers_mode = "graduated"`, `up_to = 1000`} {
		if !strings.Contains(hcl, want) {
			t.Errorf("imported HCL missing %q\n%s", want, hcl)
		}
	}

	// Recompile and assert the metered structure survives.
	p := filepath.Join(t.TempDir(), "Planfile")
	if err := os.WriteFile(p, []byte(hcl), 0o644); err != nil {
		t.Fatal(err)
	}
	ir, err := planfile.Compile([]string{p})
	if err != nil {
		t.Fatalf("imported metered Planfile does not compile: %v\n%s", err, hcl)
	}
	if err := planfile.ValidateIR(ir); err != nil {
		t.Fatalf("imported metered Planfile invalid: %v", err)
	}

	tiered := onlyPrice(t, ir.Products["metered-tiers"])
	if tiered.Recurring == nil || tiered.Recurring.UsageType != "metered" {
		t.Errorf("tiered price lost its metered recurring: %+v", tiered.Recurring)
	}
	tv := tiered.Versions[0]
	if len(tv.Tiers) != 2 || tv.TiersMode != "graduated" {
		t.Errorf("tiers lost: mode=%q tiers=%+v", tv.TiersMode, tv.Tiers)
	}

	perUnit := onlyPrice(t, ir.Products["metered-per-unit"])
	if perUnit.Versions[0].AmountDecimal != "0.1" {
		t.Errorf("fractional per-unit lost: %+v", perUnit.Versions[0])
	}

	// The licensed base and its metered overage must NOT collapse into one price.
	if got := len(ir.Products["pro-overage"].Prices); got != 2 {
		t.Errorf("licensed base + metered overage collapsed: want 2 prices, got %d", got)
	}
}

func onlyPrice(t *testing.T, p planfile.Product) planfile.LogicalPrice {
	t.Helper()
	if len(p.Prices) != 1 {
		t.Fatalf("want exactly 1 price, got %d: %+v", len(p.Prices), p.Prices)
	}
	for _, lp := range p.Prices {
		return lp
	}
	return planfile.LogicalPrice{}
}

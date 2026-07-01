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

// TestApply_archive: managed objects absent from the desired IR are deactivated
// (active=false), never deleted.
func TestApply_archive(t *testing.T) {
	posts := map[string]url.Values{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		posts[r.URL.Path] = r.PostForm
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"x"}`))
	}))
	defer srv.Close()

	ir := planfile.IR{
		Routing: map[string]string{"US": "stripe"},
		Plans: map[string]planfile.Plan{
			"pro": {
				Key: "plan:pro", Hash: "h_pro",
				Billing: planfile.BillingCycle{Phases: []planfile.Phase{
					{Kind: "recurring", Every: &planfile.Duration{Count: 1, Unit: "month"}, Amount: 2000, Timing: "advance", Cycles: "infinite"},
				}},
				Prices: map[string]planfile.LogicalPrice{
					"US": {Key: "plan:pro:price:US", Currency: "usd", Versions: []planfile.PriceVersion{{V: 1, Amount: 2000, Hash: "h_us"}}},
				},
			},
		},
	}
	live := adapterkit.CanonicalState{Managed: map[string]adapterkit.ManagedRef{
		"plan:pro":             {ID: "prod_pro", Hash: "h_pro"},    // noop
		"plan:pro:price:US":    {ID: "price_us", Hash: "h_us"},     // noop
		"plan:legacy":          {ID: "prod_legacy", Hash: "gone"},  // archive (product)
		"plan:legacy:price:US": {ID: "price_legacy", Hash: "gone"}, // archive (price)
	}}

	res, err := New(WithBaseURL(srv.URL), WithAPIKey("x")).Apply(ir, live, core.Diff("stripe", ir, live))
	if err != nil {
		t.Fatal(err)
	}

	if f, ok := posts["/v1/products/prod_legacy"]; !ok || f.Get("active") != "false" {
		t.Errorf("legacy product should be deactivated: %v", posts)
	}
	if f, ok := posts["/v1/prices/price_legacy"]; !ok || f.Get("active") != "false" {
		t.Errorf("legacy price should be deactivated: %v", posts)
	}
	if len(res.Applied) != 2 { // only the two archives (pro/pro:US are noop)
		t.Errorf("applied: want 2 archives, got %d", len(res.Applied))
	}
}

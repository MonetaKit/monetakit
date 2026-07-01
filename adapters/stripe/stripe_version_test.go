package stripe

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/monetakit/monetakit/adapterkit"
	"github.com/monetakit/monetakit/core"
	"github.com/monetakit/monetakit/planfile"
)

// TestApply_newVersion: a managed price whose amount changed becomes a new
// immutable version — a new price is created (pac.version=2) and the old one is
// archived, recording a grandfather migration.
func TestApply_newVersion(t *testing.T) {
	type capture struct {
		path string
		form url.Values
	}
	var posts []capture
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		posts = append(posts, capture{r.URL.Path, r.PostForm})
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/v1/prices":
			_, _ = w.Write([]byte(`{"id":"price_v2"}`))
		case strings.HasPrefix(r.URL.Path, "/v1/prices/"):
			_, _ = w.Write([]byte(`{"id":"price_old"}`))
		default:
			_, _ = w.Write([]byte(`{"id":"prod_x"}`))
		}
	}))
	defer srv.Close()

	ir := planfile.IR{
		Routing: map[string]string{"US": "stripe"},
		Plans: map[string]planfile.Plan{
			"pro": {
				Key: "plan:pro", Hash: "h_pro",
				Billing: planfile.BillingCycle{Phases: []planfile.Phase{
					{Kind: "recurring", Every: &planfile.Duration{Count: 1, Unit: "month"}, Amount: 2500, Timing: "advance", Cycles: "infinite"},
				}},
				Prices: map[string]planfile.LogicalPrice{
					"US": {Key: "plan:pro:price:US", Currency: "usd", Versions: []planfile.PriceVersion{{V: 1, Amount: 2500, Hash: "h_us_v2"}}},
				},
			},
		},
	}
	live := adapterkit.CanonicalState{Managed: map[string]adapterkit.ManagedRef{
		"plan:pro":          {ID: "prod_x", Hash: "h_pro", Version: 0},      // matches -> noop
		"plan:pro:price:US": {ID: "price_old", Hash: "h_us_v1", Version: 1}, // changed -> new_version
	}}

	res, err := New(WithBaseURL(srv.URL), WithAPIKey("x")).Apply(ir, live, core.Diff("stripe", ir, live))
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}

	var creates, archives []capture
	for _, p := range posts {
		if p.path == "/v1/prices" {
			creates = append(creates, p)
		} else if strings.HasPrefix(p.path, "/v1/prices/") {
			archives = append(archives, p)
		}
	}

	if len(creates) != 1 {
		t.Fatalf("new prices: want 1, got %d (%v)", len(creates), posts)
	}
	if got := creates[0].form.Get("metadata[pac.version]"); got != "2" {
		t.Errorf("pac.version: want 2, got %q", got)
	}
	if got := creates[0].form.Get("unit_amount"); got != "2500" {
		t.Errorf("unit_amount: want 2500, got %q", got)
	}
	if len(archives) != 1 || archives[0].path != "/v1/prices/price_old" || archives[0].form.Get("active") != "false" {
		t.Errorf("old price should be archived (active=false): %v", archives)
	}
	if len(res.Migrations) != 1 || res.Migrations[0].FromID != "price_old" ||
		res.Migrations[0].ToID != "price_v2" || res.Migrations[0].Policy != "grandfather" {
		t.Errorf("migration: %+v", res.Migrations)
	}
}

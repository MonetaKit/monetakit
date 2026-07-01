package stripe

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/monetakit/monetakit/adapterkit"
	"github.com/monetakit/monetakit/core"
	"github.com/monetakit/monetakit/planfile"
)

// TestNegotiate_stripeIntervalCap proves the Stripe adapter declares its
// interval caps, so year x2 (which Stripe rejects) is caught at plan-time.
func TestNegotiate_stripeIntervalCap(t *testing.T) {
	ir := planfile.IR{Products: map[string]planfile.Product{
		"x": {Prices: map[string]planfile.LogicalPrice{
			"p": {Recurring: &planfile.Recurring{Interval: planfile.IntervalYear, Count: 2}},
		}},
	}}
	if problems := adapterkit.Negotiate(ir, New()); len(problems) != 1 {
		t.Fatalf("year x2 should be rejected by Stripe's interval cap; got %v", problems)
	}
}

// TestApply_guardsInvalidInterval: even if an unvalidated IR reaches Apply,
// createPrice refuses to POST an out-of-domain interval to Stripe.
func TestApply_guardsInvalidInterval(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"prod_x"}`)) // product create succeeds; price guard fires next
	}))
	defer srv.Close()

	ir := planfile.IR{
		Routing: map[string]string{"usd": "stripe"},
		Products: map[string]planfile.Product{
			"x": {Key: "product:x", Hash: "h", Prices: map[string]planfile.LogicalPrice{
				"p": {Key: "product:x:price:p", Currency: "usd", Recurring: &planfile.Recurring{Interval: "fortnight"},
					Versions: []planfile.PriceVersion{{V: 1, Amount: 100, Hash: "hh"}}},
			}},
		},
	}
	plan := core.Diff("stripe", ir, adapterkit.CanonicalState{})
	_, err := New(WithBaseURL(srv.URL), WithAPIKey("x")).Apply(ir, adapterkit.CanonicalState{}, plan)
	if err == nil || !strings.Contains(err.Error(), "invalid recurring interval") {
		t.Fatalf("expected an invalid-interval error, got %v", err)
	}
}

package stripe

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/monetakit/monetakit/planfile"
)

// Canned Stripe list responses (hand-authored, for the deterministic unit test).
const productsJSON = `{"object":"list","data":[
  {"id":"prod_pro","name":"Professional","active":true},
  {"id":"prod_basic","name":"Basic","active":true}
]}`

const pricesJSON = `{"object":"list","data":[
  {"id":"price_pro_usd","product":"prod_pro","currency":"usd","unit_amount":2000,"active":true},
  {"id":"price_basic_usd","product":"prod_basic","currency":"usd","unit_amount":0,"active":true}
]}`

func hasAmount(p planfile.Product, amount int) bool {
	for _, lp := range p.Prices {
		if lp.Versions[0].Amount == amount {
			return true
		}
	}
	return false
}

func hasStripeID(p planfile.Product, id string) bool {
	for _, lp := range p.Prices {
		if b := lp.Versions[0].ProviderIDs["stripe"]; b.ID != nil && *b.ID == id {
			return true
		}
	}
	return false
}

func findByName(state map[string]planfile.Product, name string) *planfile.Product {
	for _, p := range state {
		if p.DisplayName == name {
			pp := p
			return &pp
		}
	}
	return nil
}

func assertRead(t *testing.T, a *Adapter) {
	t.Helper()
	state, err := a.Read()
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	if len(state.Products) != 2 {
		t.Fatalf("plans: want 2, got %d", len(state.Products))
	}
	pro, ok := state.Products["prod_pro"]
	if !ok {
		t.Fatalf("missing prod_pro; got keys %v", state.Products)
	}
	if pro.DisplayName != "Professional" {
		t.Errorf("name: got %q", pro.DisplayName)
	}
	if !hasAmount(pro, 2000) {
		t.Errorf("pro should have a 2000 price; got %v", pro.Prices)
	}
	if !hasStripeID(pro, "price_pro_usd") {
		t.Errorf("pro should carry stripe price id; got %v", pro.Prices)
	}
}

// House style for adapter unit tests: stdlib net/http/httptest — zero deps, real
// HTTP, explicit routing. Works because the adapter takes an injectable base URL.
func TestRead_httptest(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v1/products":
			_, _ = w.Write([]byte(productsJSON))
		case "/v1/prices":
			_, _ = w.Write([]byte(pricesJSON))
		case "/v1/billing/meters":
			_, _ = w.Write([]byte(`{"object":"list","has_more":false,"data":[]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	a := New(WithBaseURL(srv.URL), WithAPIKey("sk_test_x"))
	assertRead(t, a)
}

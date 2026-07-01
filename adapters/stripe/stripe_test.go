package stripe

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// Canned Stripe list responses.
const productsJSON = `{"object":"list","data":[
  {"id":"prod_pro","name":"Professional","active":true},
  {"id":"prod_basic","name":"Basic","active":true}
]}`

const pricesJSON = `{"object":"list","data":[
  {"id":"price_pro_usd","product":"prod_pro","currency":"usd","unit_amount":2000,"active":true},
  {"id":"price_basic_usd","product":"prod_basic","currency":"usd","unit_amount":0,"active":true}
]}`

// assertRead is the shared oracle for the Read() tests.
func assertRead(t *testing.T, a *Adapter) {
	t.Helper()
	state, err := a.Read()
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	if len(state.Plans) != 2 {
		t.Fatalf("plans: want 2, got %d", len(state.Plans))
	}
	pro, ok := state.Plans["prod_pro"]
	if !ok {
		t.Fatalf("missing prod_pro; got keys %v", state.Plans)
	}
	if pro.DisplayName != "Professional" {
		t.Errorf("name: got %q", pro.DisplayName)
	}
	v := pro.Prices["USD"].Versions[0]
	if v.Amount != 2000 {
		t.Errorf("amount: got %d", v.Amount)
	}
	if id := v.ProviderIDs["stripe"].ID; id == nil || *id != "price_pro_usd" {
		t.Errorf("stripe id: got %v", v.ProviderIDs["stripe"])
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
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	a := New(WithBaseURL(srv.URL), WithAPIKey("sk_test_x"))
	assertRead(t, a)
}

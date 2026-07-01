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

// TestApply_httptest drives Apply against a fake Stripe that captures the POST
// forms, and asserts we create products+prices with pac.* metadata.
func TestApply_httptest(t *testing.T) {
	var products, prices []url.Values
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v1/products":
			products = append(products, r.PostForm)
			_, _ = w.Write([]byte(`{"id":"prod_new","object":"product"}`))
		case "/v1/prices":
			prices = append(prices, r.PostForm)
			_, _ = w.Write([]byte(`{"id":"price_new","object":"price"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	ir, err := planfile.Compile([]string{"../../examples/Planfile"})
	if err != nil {
		t.Fatal(err)
	}

	// Empty live state -> every stripe-routed entity is a create.
	plan := core.Diff("stripe", ir, adapterkit.CanonicalState{})

	res, err := New(WithBaseURL(srv.URL), WithAPIKey("sk_test_x")).Apply(ir, adapterkit.CanonicalState{}, plan)
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}

	// free/pro/enterprise = 3 products; free:US + pro:US,DE + ent:US,DE = 5 prices
	// (BR routes to paypal, excluded).
	if len(products) != 3 {
		t.Errorf("products created: want 3, got %d", len(products))
	}
	if len(prices) != 5 {
		t.Errorf("prices created: want 5, got %d", len(prices))
	}
	for _, f := range products {
		if f.Get("metadata[pac.managed]") != "true" || f.Get("metadata[pac.key]") == "" {
			t.Errorf("product missing pac metadata: %v", f)
		}
	}
	for _, f := range prices {
		if f.Get("unit_amount") == "" || f.Get("recurring[interval]") == "" || f.Get("metadata[pac.key]") == "" {
			t.Errorf("price missing required fields: %v", f)
		}
	}
	if res.ProviderIDs["plan:pro"] != "prod_new" {
		t.Errorf("providerIds not recorded: %v", res.ProviderIDs)
	}
	if len(res.Applied) != 8 {
		t.Errorf("applied changes: want 8 (3 products + 5 prices), got %d", len(res.Applied))
	}
}

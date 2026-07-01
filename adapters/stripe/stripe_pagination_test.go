package stripe

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// TestRead_pagination: products span two pages (has_more). Read must follow the
// cursor and return every object — accounts with >100 objects aren't truncated.
func TestRead_pagination(t *testing.T) {
	var page2After string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		after := r.URL.Query().Get("starting_after")
		switch r.URL.Path {
		case "/v1/products":
			if after == "" {
				_, _ = w.Write([]byte(`{"has_more":true,"data":[{"id":"prod_1","name":"One","active":true},{"id":"prod_2","name":"Two","active":true}]}`))
			} else {
				page2After = after
				_, _ = w.Write([]byte(`{"has_more":false,"data":[{"id":"prod_3","name":"Three","active":true}]}`))
			}
		case "/v1/prices":
			_, _ = w.Write([]byte(`{"has_more":false,"data":[]}`))
		case "/v1/billing/meters":
			_, _ = w.Write([]byte(`{"has_more":false,"data":[]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	state, err := New(WithBaseURL(srv.URL), WithAPIKey("x")).Read()
	if err != nil {
		t.Fatal(err)
	}
	if len(state.Products) != 3 {
		t.Errorf("want 3 plans across 2 pages, got %d", len(state.Products))
	}
	if page2After != "prod_2" {
		t.Errorf("page 2 should start_after the last id of page 1 (prod_2), got %q", page2After)
	}
}

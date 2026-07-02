package stripe

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCountActiveSubscriptions(t *testing.T) {
	var gotPrice, gotStatus string
	pages := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/subscriptions" {
			http.NotFound(w, r)
			return
		}
		q := r.URL.Query()
		gotPrice, gotStatus = q.Get("price"), q.Get("status")
		w.Header().Set("Content-Type", "application/json")
		if q.Get("starting_after") == "" {
			_, _ = w.Write([]byte(`{"object":"list","has_more":true,"data":[{"id":"sub_1"},{"id":"sub_2"}]}`))
		} else {
			_, _ = w.Write([]byte(`{"object":"list","has_more":false,"data":[{"id":"sub_3"}]}`))
		}
		pages++
	}))
	defer srv.Close()

	a := New(WithBaseURL(srv.URL), WithAPIKey("sk_test_x"))
	n, err := a.CountActiveSubscriptions("price_abc")
	if err != nil {
		t.Fatal(err)
	}
	if n != 3 {
		t.Errorf("count = %d, want 3 (across pagination)", n)
	}
	if gotPrice != "price_abc" {
		t.Errorf("price filter = %q, want price_abc", gotPrice)
	}
	if gotStatus != "active" {
		t.Errorf("status filter = %q, want active", gotStatus)
	}
	if pages < 2 {
		t.Errorf("expected paginated fetch (>=2 pages), got %d", pages)
	}
}

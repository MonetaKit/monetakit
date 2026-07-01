package stripe

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/monetakit/monetakit/adapterkit"
)

// TestReportUsage: usage events post to /v1/billing/meter_events, referencing
// the meter by its deterministic event_name (pac_<feature>) with the customer,
// value and an idempotency identifier.
func TestReportUsage(t *testing.T) {
	var forms []url.Values
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		forms = append(forms, r.PostForm)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"identifier":"idem-1"}`))
	}))
	defer srv.Close()

	err := New(WithBaseURL(srv.URL), WithAPIKey("x")).ReportUsage([]adapterkit.UsageEvent{
		{Feature: "apiCalls", Customer: "cus_123", Quantity: 5, Identifier: "idem-1"},
		{Feature: "apiCalls", Customer: "cus_123", Quantity: 3},
	})
	if err != nil {
		t.Fatalf("ReportUsage: %v", err)
	}
	if len(forms) != 2 {
		t.Fatalf("want 2 meter events, got %d", len(forms))
	}

	f := forms[0]
	if f.Get("event_name") != "pac_apiCalls" {
		t.Errorf("event_name: got %q", f.Get("event_name"))
	}
	if f.Get("payload[value]") != "5" || f.Get("payload[stripe_customer_id]") != "cus_123" {
		t.Errorf("payload wrong: %v", f)
	}
	if f.Get("identifier") != "idem-1" {
		t.Errorf("identifier: got %q", f.Get("identifier"))
	}
	if forms[1].Has("identifier") {
		t.Errorf("second event should carry no identifier: %v", forms[1])
	}
}

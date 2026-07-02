package stripe

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/monetakit/monetakit/adapterkit"
)

func TestCharge(t *testing.T) {
	var form url.Values
	var idemKey string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/payment_intents" {
			http.NotFound(w, r)
			return
		}
		_ = r.ParseForm()
		form, idemKey = r.Form, r.Header.Get("Idempotency-Key")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"pi_123","object":"payment_intent","status":"succeeded"}`))
	}))
	defer srv.Close()
	a := New(WithBaseURL(srv.URL), WithAPIKey("sk_test_x"))

	res, err := a.Charge("cus_1:pm_1",
		adapterkit.Money{Amount: 1250, Currency: "usd"},
		adapterkit.ChargeOpts{IdempotencyKey: "sub_1:1700000000", Description: "period charge"})
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != "succeeded" || res.ProviderRef != "pi_123" {
		t.Errorf("result: %+v", res)
	}
	if form.Get("amount") != "1250" || form.Get("currency") != "usd" {
		t.Errorf("amount/currency: %v", form)
	}
	if form.Get("customer") != "cus_1" || form.Get("payment_method") != "pm_1" {
		t.Errorf("customer/payment_method: %v", form)
	}
	if form.Get("off_session") != "true" || form.Get("confirm") != "true" {
		t.Errorf("off_session/confirm: %v", form)
	}
	if form.Get("description") != "period charge" {
		t.Errorf("description: %q", form.Get("description"))
	}
	if idemKey != "sub_1:1700000000" {
		t.Errorf("idempotency key: %q", idemKey)
	}
}

func TestCharge_customerOnlyUsesDefaultPM(t *testing.T) {
	var form url.Values
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/v1/customers/cus_1":
			// a customer-only token -> look up the default payment method
			_, _ = w.Write([]byte(`{"id":"cus_1","invoice_settings":{"default_payment_method":"pm_default"}}`))
		case r.URL.Path == "/v1/payment_intents":
			_ = r.ParseForm()
			form = r.Form
			_, _ = w.Write([]byte(`{"id":"pi_1","status":"succeeded"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	a := New(WithBaseURL(srv.URL), WithAPIKey("sk_test_x"))

	if _, err := a.Charge("cus_1", adapterkit.Money{Amount: 500, Currency: "usd"}, adapterkit.ChargeOpts{}); err != nil {
		t.Fatal(err)
	}
	if form.Get("customer") != "cus_1" || form.Get("payment_method") != "pm_default" {
		t.Errorf("customer-only should charge the default PM: customer=%q payment_method=%q", form.Get("customer"), form.Get("payment_method"))
	}
}

func TestCharge_declineIsFailedNotError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusPaymentRequired)
		_, _ = w.Write([]byte(`{"error":{"type":"card_error","code":"card_declined","payment_intent":{"id":"pi_dead","status":"requires_payment_method"}}}`))
	}))
	defer srv.Close()
	a := New(WithBaseURL(srv.URL), WithAPIKey("sk_test_x"))

	res, err := a.Charge("cus_1:pm_1", adapterkit.Money{Amount: 500, Currency: "usd"}, adapterkit.ChargeOpts{})
	if err != nil {
		t.Fatalf("a decline should not be a transport error: %v", err)
	}
	if res.Status != "failed" || res.ProviderRef != "pi_dead" {
		t.Errorf("decline result: %+v", res)
	}
}

func TestParseChargeToken(t *testing.T) {
	if c, pm, ok := parseChargeToken("cus_1:pm_1"); !ok || c != "cus_1" || pm != "pm_1" {
		t.Errorf("composite: %q %q %v", c, pm, ok)
	}
	if c, pm, ok := parseChargeToken("cus_1"); !ok || c != "cus_1" || pm != "" {
		t.Errorf("customer-only: %q %q %v", c, pm, ok)
	}
	if _, _, ok := parseChargeToken(""); ok {
		t.Error("empty token should not be ok")
	}
}

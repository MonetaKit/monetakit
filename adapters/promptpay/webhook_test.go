package promptpay

import (
	"testing"

	"github.com/monetakit/monetakit/adapterkit"
)

func TestParseWebhookPaid(t *testing.T) {
	payload := []byte(`{"event":"charge.complete","id":"pp_abc123","status":"successful","amount":10000,"currency":"thb","customer":"cus_x"}`)
	ev, err := New().ParseWebhook(payload, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if ev.Type != "paid" || ev.PaymentRef != "pp_abc123" || ev.Amount != 10000 || ev.Customer != "cus_x" {
		t.Errorf("event = %+v", ev)
	}
	if ev.Raw != "charge.complete" {
		t.Errorf("raw = %q", ev.Raw)
	}
}

func TestParseWebhookNonSuccessIgnored(t *testing.T) {
	ev, err := New().ParseWebhook([]byte(`{"event":"charge.pending","status":"pending"}`), "", "")
	if err != nil {
		t.Fatal(err)
	}
	if ev.Type != "ignored" {
		t.Errorf("type = %q, want ignored", ev.Type)
	}
}

func TestParseWebhookMalformed(t *testing.T) {
	if _, err := New().ParseWebhook([]byte(`not json`), "", ""); err == nil {
		t.Error("expected error on malformed payload")
	}
}

func TestImplementsWebhookParser(t *testing.T) {
	var _ adapterkit.WebhookParser = New()
}

func TestParseWebhookRejectsSuppliedSecret(t *testing.T) {
	payload := []byte(`{"event":"charge.complete","id":"pp_abc123","status":"successful","amount":10000,"currency":"thb","customer":"cus_x"}`)
	if _, err := New().ParseWebhook(payload, "sig", "whsec_x"); err == nil {
		t.Error("expected fail-closed error when a signature/secret is supplied but verification is unimplemented")
	}
}

func TestParseWebhookNonTHBIgnored(t *testing.T) {
	payload := []byte(`{"event":"charge.complete","id":"pp_x","status":"successful","amount":10000,"currency":"usd","customer":"cus_x"}`)
	ev, err := New().ParseWebhook(payload, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if ev.Type != "ignored" {
		t.Errorf("non-THB paid event should be ignored, got %q", ev.Type)
	}
}

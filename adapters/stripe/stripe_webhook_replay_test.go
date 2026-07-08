package stripe

import (
	"os"
	"path/filepath"
	"testing"
)

// TestParseWebhook_realFixtures replays REAL Stripe event bodies (captured from
// `stripe listen` — see cmd/webhookd --dump) through ParseWebhook, re-signing
// each so it verifies within tolerance. This is the webhook analog of the read
// cassette: real payload shapes, hermetic. Signature verification against real
// Stripe signatures is covered separately by the live `make webhook-e2e`.
func TestParseWebhook_realFixtures(t *testing.T) {
	const secret = "whsec_test"
	a := New(WithAPIKey("x"))

	want := map[string]string{
		"checkout.session.completed":    "subscribed",
		"customer.subscription.created": "subscribed",
		"customer.subscription.updated": "updated",
		"customer.subscription.deleted": "canceled",
		"invoice.payment_failed":        "payment_failed",
	}
	for name, wantType := range want {
		t.Run(name, func(t *testing.T) {
			body, err := os.ReadFile(filepath.Join("../../conformance/webhooks/events", name+".json"))
			if err != nil {
				t.Fatalf("read fixture: %v", err)
			}
			ev, err := a.ParseWebhook(body, signStripe(t, body, secret), secret)
			if err != nil {
				t.Fatalf("ParseWebhook: %v", err)
			}
			if ev.Raw != name {
				t.Errorf("raw event type = %q, want %q", ev.Raw, name)
			}
			if ev.Type != wantType {
				t.Errorf("normalized type = %q, want %q", ev.Type, wantType)
			}
			// the subscription/invoice events should carry a customer id
			if name != "checkout.session.completed" && ev.Customer == "" {
				t.Errorf("%s should extract a customer id from the real payload", name)
			}
		})
	}
}

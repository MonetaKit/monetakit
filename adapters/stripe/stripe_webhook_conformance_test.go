package stripe

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// The shared webhook vectors pin event normalization across languages: the same
// Stripe event must yield the same neutral WebhookEvent in Go and in the TS SDK
// (packages/sdk/test/webhook_conformance.test.ts). Signature verification is
// per-language machinery — each consumer signs the payload itself.
func TestWebhookConformance(t *testing.T) {
	const dir = "../../conformance/webhooks"
	b, err := os.ReadFile(filepath.Join(dir, "vectors.json"))
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Vectors []struct {
			Name      string          `json:"name"`
			EventFile string          `json:"eventFile"`
			Event     json.RawMessage `json:"event"`
			Expect    struct {
				Type           string `json:"type"`
				Raw            string `json:"raw"`
				Customer       string `json:"customer"`
				SubscriptionID string `json:"subscriptionId"`
				PriceKey       string `json:"priceKey"`
			} `json:"expect"`
		} `json:"vectors"`
	}
	if err := json.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}

	const secret = "whsec_test"
	a := New(WithAPIKey("x"))
	for _, v := range doc.Vectors {
		t.Run(v.Name, func(t *testing.T) {
			payload := []byte(v.Event)
			if v.EventFile != "" {
				payload, err = os.ReadFile(filepath.Join(dir, v.EventFile))
				if err != nil {
					t.Fatal(err)
				}
			}
			ev, err := a.ParseWebhook(payload, signStripe(t, payload, secret), secret)
			if err != nil {
				t.Fatal(err)
			}
			if ev.Type != v.Expect.Type || ev.Raw != v.Expect.Raw ||
				ev.Customer != v.Expect.Customer || ev.SubscriptionID != v.Expect.SubscriptionID ||
				ev.PriceKey != v.Expect.PriceKey {
				t.Errorf("normalized: got %+v, want %+v", ev, v.Expect)
			}
		})
	}
}

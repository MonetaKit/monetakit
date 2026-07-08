package promptpay

import (
	"encoding/json"
	"fmt"

	"github.com/monetakit/monetakit/adapterkit"
)

// acquirerWebhook is the normalized inbound-payment callback shape. The live
// acquirer's exact fields + signature scheme are wired in a later slice.
type acquirerWebhook struct {
	Event    string `json:"event"`
	ID       string `json:"id"`
	Status   string `json:"status"`
	Amount   int    `json:"amount"`
	Currency string `json:"currency"`
	Customer string `json:"customer"`
}

// ParseWebhook normalizes an acquirer inbound-payment callback into a "paid"
// WebhookEvent. NOTE: signature verification is NOT yet performed — the live
// acquirer's HMAC scheme is deferred to the acquirer-wiring slice. Do not treat
// events as authenticated until that lands. `signature`/`secret` are accepted
// now so the interface is stable.
func (a *Adapter) ParseWebhook(payload []byte, signature, secret string) (adapterkit.WebhookEvent, error) {
	var w acquirerWebhook
	if err := json.Unmarshal(payload, &w); err != nil {
		return adapterkit.WebhookEvent{}, fmt.Errorf("promptpay: webhook decode: %w", err)
	}
	out := adapterkit.WebhookEvent{Type: "ignored", Raw: w.Event}
	if w.Status == "successful" {
		out.Type = "paid"
		out.PaymentRef = w.ID
		out.Amount = w.Amount
		out.Customer = w.Customer
	}
	return out, nil
}

var _ adapterkit.WebhookParser = (*Adapter)(nil)

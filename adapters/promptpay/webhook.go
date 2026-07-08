package promptpay

import (
	"encoding/json"
	"errors"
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
// events as authenticated. Because verification is deferred, ParseWebhook
// fails closed: if a caller supplies a non-empty `signature` or `secret`, it
// is rejected rather than silently ignored, so a caller expecting real
// verification doesn't get false assurance. Pass "", "" to parse unverified.
func (a *Adapter) ParseWebhook(payload []byte, signature, secret string) (adapterkit.WebhookEvent, error) {
	if signature != "" || secret != "" {
		return adapterkit.WebhookEvent{}, errors.New("promptpay: webhook signature verification not yet implemented (deferred to acquirer-wiring slice); pass empty signature/secret to parse unverified")
	}
	var w acquirerWebhook
	if err := json.Unmarshal(payload, &w); err != nil {
		return adapterkit.WebhookEvent{}, fmt.Errorf("promptpay: webhook decode: %w", err)
	}
	out := adapterkit.WebhookEvent{Type: "ignored", Raw: w.Event}
	if w.Status == "successful" && (w.Currency == "" || w.Currency == "thb") {
		out.Type = "paid"
		out.PaymentRef = w.ID
		out.Amount = w.Amount
		out.Customer = w.Customer
	}
	return out, nil
}

var _ adapterkit.WebhookParser = (*Adapter)(nil)

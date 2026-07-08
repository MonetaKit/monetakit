package adapterkit

import (
	"encoding/json"
	"testing"
)

func TestChargeResultCarriesAction(t *testing.T) {
	r := ChargeResult{
		Status:      "pending",
		ProviderRef: "pp_abc",
		Action:      &ChargeAction{Type: "promptpay_qr", Value: "0002..."},
	}
	b, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	if got := string(b); got != `{"status":"pending","providerRef":"pp_abc","action":{"type":"promptpay_qr","value":"0002..."}}` {
		t.Errorf("json = %q", got)
	}
	// A card-style result omits the action.
	b2, err := json.Marshal(ChargeResult{Status: "succeeded", ProviderRef: "pi_1"})
	if err != nil {
		t.Fatal(err)
	}
	if got := string(b2); got != `{"status":"succeeded","providerRef":"pi_1"}` {
		t.Errorf("omitempty broken: %q", got)
	}
}

func TestWebhookEventPaid(t *testing.T) {
	e := WebhookEvent{Type: "paid", Raw: "charge.complete", Customer: "cus_x", PaymentRef: "pp_abc", Amount: 10000, Currency: "thb"}
	b, err := json.Marshal(e)
	if err != nil {
		t.Fatal(err)
	}
	if got := string(b); got != `{"type":"paid","raw":"charge.complete","customer":"cus_x","paymentRef":"pp_abc","amount":10000,"currency":"thb"}` {
		t.Errorf("json = %q", got)
	}
	// Subscription-style events omit the paid fields.
	b2, err := json.Marshal(WebhookEvent{Type: "subscribed", Raw: "customer.subscription.created", Customer: "cus_x"})
	if err != nil {
		t.Fatal(err)
	}
	if got := string(b2); got != `{"type":"subscribed","raw":"customer.subscription.created","customer":"cus_x"}` {
		t.Errorf("omitempty broken: %q", got)
	}
}

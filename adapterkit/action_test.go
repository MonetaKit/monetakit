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
		t.Errorf("json = %s", got)
	}
	// A card-style result omits the action.
	b2, _ := json.Marshal(ChargeResult{Status: "succeeded", ProviderRef: "pi_1"})
	if got := string(b2); got != `{"status":"succeeded","providerRef":"pi_1"}` {
		t.Errorf("omitempty broken: %s", got)
	}
}

func TestWebhookEventPaid(t *testing.T) {
	e := WebhookEvent{Type: "paid", Raw: "charge.complete", Customer: "cus_x", PaymentRef: "pp_abc", Amount: 10000}
	if e.Type != "paid" || e.PaymentRef != "pp_abc" || e.Amount != 10000 {
		t.Errorf("event = %+v", e)
	}
}

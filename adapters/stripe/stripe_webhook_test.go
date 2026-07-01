package stripe

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"testing"
	"time"
)

// signStripe builds a Stripe-Signature header for a payload (current timestamp,
// within stripe-go's replay tolerance).
func signStripe(t *testing.T, payload []byte, secret string) string {
	t.Helper()
	ts := time.Now().Unix()
	mac := hmac.New(sha256.New, []byte(secret))
	fmt.Fprintf(mac, "%d.%s", ts, payload)
	return fmt.Sprintf("t=%d,v1=%s", ts, hex.EncodeToString(mac.Sum(nil)))
}

func TestParseWebhook(t *testing.T) {
	const secret = "whsec_test"
	a := New(WithAPIKey("x"))

	// checkout.session.completed -> subscribed
	checkout := []byte(`{"id":"evt_1","object":"event","type":"checkout.session.completed","data":{"object":{"id":"cs_1","object":"checkout.session","customer":"cus_1","subscription":"sub_1"}}}`)
	ev, err := a.ParseWebhook(checkout, signStripe(t, checkout, secret), secret)
	if err != nil {
		t.Fatalf("checkout: %v", err)
	}
	if ev.Type != "subscribed" || ev.Customer != "cus_1" || ev.SubscriptionID != "sub_1" {
		t.Errorf("checkout event: %+v", ev)
	}

	// customer.subscription.updated -> updated + logical price key from pac.key metadata
	sub := []byte(`{"id":"evt_2","object":"event","type":"customer.subscription.updated","data":{"object":{"id":"sub_1","object":"subscription","customer":"cus_1","items":{"object":"list","data":[{"id":"si_1","object":"subscription_item","price":{"id":"price_1","object":"price","metadata":{"pac.key":"product:pro:price:monthly"}}}]}}}}`)
	ev, err = a.ParseWebhook(sub, signStripe(t, sub, secret), secret)
	if err != nil {
		t.Fatalf("subscription: %v", err)
	}
	if ev.Type != "updated" || ev.SubscriptionID != "sub_1" || ev.PriceKey != "product:pro:price:monthly" {
		t.Errorf("subscription event: %+v", ev)
	}

	// customer.subscription.created -> subscribed (a new sub via API, no checkout)
	created := []byte(`{"type":"customer.subscription.created","data":{"object":{"id":"sub_2","customer":"cus_2","items":{"data":[{"price":{"metadata":{"pac.key":"product:pro:price:monthly"}}}]}}}}`)
	ev, err = a.ParseWebhook(created, signStripe(t, created, secret), secret)
	if err != nil {
		t.Fatalf("created: %v", err)
	}
	if ev.Type != "subscribed" || ev.Customer != "cus_2" || ev.PriceKey != "product:pro:price:monthly" {
		t.Errorf("created event: %+v", ev)
	}

	// tampered/invalid signature -> error (no event leaks through)
	if _, err := a.ParseWebhook(checkout, "t=1,v1=deadbeef", secret); err == nil {
		t.Error("expected signature verification to fail")
	}
}

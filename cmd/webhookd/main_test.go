package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/monetakit/monetakit/adapters/stripe"
)

func sign(t *testing.T, body, secret string) string {
	t.Helper()
	ts := time.Now().Unix()
	mac := hmac.New(sha256.New, []byte(secret))
	fmt.Fprintf(mac, "%d.%s", ts, body)
	return fmt.Sprintf("t=%d,v1=%s", ts, hex.EncodeToString(mac.Sum(nil)))
}

func TestHandler(t *testing.T) {
	const secret = "whsec_test"
	var out strings.Builder
	h := newHandler(stripe.New(), secret, "", "", nil, &out)

	body := `{"type":"customer.subscription.deleted","data":{"object":{"id":"sub_1","customer":"cus_1","items":{"data":[{"price":{"metadata":{"pac.key":"product:pro:price:monthly"}}}]}}}}`

	// valid signature -> 200 + normalized log
	req := httptest.NewRequest("POST", "/webhooks/stripe", strings.NewReader(body))
	req.Header.Set("Stripe-Signature", sign(t, body, secret))
	rec := httptest.NewRecorder()
	h(rec, req)
	if rec.Code != 200 {
		t.Fatalf("valid event rejected: %d", rec.Code)
	}
	if !strings.Contains(out.String(), "type=canceled") || !strings.Contains(out.String(), "price=product:pro:price:monthly") {
		t.Errorf("unexpected log: %s", out.String())
	}

	// bad signature -> 400
	out.Reset()
	req2 := httptest.NewRequest("POST", "/webhooks/stripe", strings.NewReader(body))
	req2.Header.Set("Stripe-Signature", "t=1,v1=deadbeef")
	rec2 := httptest.NewRecorder()
	h(rec2, req2)
	if rec2.Code != 400 || !strings.Contains(out.String(), "REJECTED") {
		t.Errorf("bad signature should be rejected (400 + REJECTED log), got %d %q", rec2.Code, out.String())
	}
}

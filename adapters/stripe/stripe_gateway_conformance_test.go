package stripe

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"testing"

	"github.com/monetakit/monetakit/adapterkit"
)

// The shared gateway vectors pin how a charge outcome is classified: only an
// error carrying a payment_intent is a decline (ChargeResult "failed" -> dunning);
// everything else must surface as an error (the scheduler's lease-retry path).
// The TS twin (packages/engine/test/stripe_conformance.test.ts) replays the same
// file, so the two engines cannot drift on what consumes a dunning attempt.
func TestGatewayConformance(t *testing.T) {
	b, err := os.ReadFile("../../conformance/gateway/vectors.json")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Vectors []struct {
			Name              string `json:"name"`
			Token             string `json:"token"`
			Amount            int    `json:"amount"`
			Currency          string `json:"currency"`
			IdempotencyKey    string `json:"idempotencyKey"`
			ChargeDescription string `json:"chargeDescription"`
			Responses         map[string]struct {
				Status int             `json:"status"`
				Body   json.RawMessage `json:"body"`
			} `json:"responses"`
			Expect struct {
				Result *struct {
					Status      string `json:"status"`
					ProviderRef string `json:"providerRef"`
				} `json:"result"`
				Error         bool              `json:"error"`
				NoChargeCall  bool              `json:"noChargeCall"`
				ChargeRequest map[string]string `json:"chargeRequest"`
			} `json:"expect"`
		} `json:"vectors"`
	}
	if err := json.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}

	for _, v := range doc.Vectors {
		t.Run(v.Name, func(t *testing.T) {
			var form url.Values
			var idemKey string
			charged := false
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				resp, ok := v.Responses[r.URL.Path]
				if !ok {
					t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
					http.NotFound(w, r)
					return
				}
				if r.URL.Path == "/v1/payment_intents" {
					_ = r.ParseForm()
					form, idemKey, charged = r.Form, r.Header.Get("Idempotency-Key"), true
				}
				w.Header().Set("Content-Type", "application/json")
				// Keep canned 429/5xx single-shot: stripe-go honors this header.
				w.Header().Set("Stripe-Should-Retry", "false")
				w.WriteHeader(resp.Status)
				_, _ = w.Write(resp.Body)
			}))
			defer srv.Close()
			a := New(WithBaseURL(srv.URL), WithAPIKey("sk_test_x"))

			res, err := a.Charge(v.Token,
				adapterkit.Money{Amount: v.Amount, Currency: v.Currency},
				adapterkit.ChargeOpts{IdempotencyKey: v.IdempotencyKey, Description: v.ChargeDescription})

			if v.Expect.Error {
				if err == nil {
					t.Fatalf("want a system error, got result %+v", res)
				}
			} else {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				if res.Status != v.Expect.Result.Status || res.ProviderRef != v.Expect.Result.ProviderRef {
					t.Errorf("result: got %+v, want %+v", res, *v.Expect.Result)
				}
			}
			if v.Expect.NoChargeCall && charged {
				t.Error("a charge request was made, want none")
			}
			for k, want := range v.Expect.ChargeRequest {
				got := form.Get(k)
				if k == "idempotencyKey" {
					got = idemKey
				}
				if got != want {
					t.Errorf("charge request %s: got %q, want %q", k, got, want)
				}
			}
		})
	}
}

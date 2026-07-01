// Command webhookd is a tiny test-mode webhook receiver: it verifies and
// normalizes Stripe webhooks with the MonetaKit adapter and logs them. Point the
// Stripe CLI at it to test webhooks against REAL Stripe events:
//
//	SECRET=$(stripe listen --print-secret)
//	STRIPE_WEBHOOK_SECRET=$SECRET go run ./cmd/webhookd &
//	stripe listen --forward-to localhost:8788/webhooks/stripe &
//	stripe trigger customer.subscription.deleted
package main

import (
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"

	"github.com/monetakit/monetakit/adapters/stripe"
)

// newHandler verifies + normalizes each request and writes a one-line summary to
// out. Kept separate from main so it can be tested hermetically.
func newHandler(a *stripe.Adapter, secret string, out io.Writer) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		ev, err := a.ParseWebhook(body, r.Header.Get("Stripe-Signature"), secret)
		if err != nil {
			fmt.Fprintf(out, "REJECTED %v\n", err)
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		fmt.Fprintf(out, "EVENT type=%s raw=%q customer=%s sub=%s price=%s\n",
			ev.Type, ev.Raw, ev.Customer, ev.SubscriptionID, ev.PriceKey)
		fmt.Fprintln(w, "ok")
	}
}

func main() {
	addr := flag.String("addr", ":8788", "listen address")
	flag.Parse()

	secret := os.Getenv("STRIPE_WEBHOOK_SECRET")
	if secret == "" {
		log.Fatal("STRIPE_WEBHOOK_SECRET is required (get it from `stripe listen --print-secret`)")
	}

	mux := http.NewServeMux()
	mux.Handle("/webhooks/stripe", newHandler(stripe.New(), secret, os.Stdout))
	log.Printf("webhookd on %s  (POST /webhooks/stripe)", *addr)
	log.Fatal(http.ListenAndServe(*addr, mux))
}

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
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/monetakit/monetakit/adapters/stripe"
	"github.com/monetakit/monetakit/core"
	"github.com/monetakit/monetakit/planfile"
)

// newHandler verifies + normalizes each request and writes a one-line summary to
// out. When dumpDir is set, the raw event body is saved as <type>.json. When lock
// is set, catalog events are checked for out-of-band drift; when driftLedger is
// also set, detected drift is appended to it. Kept separate from main for testing.
func newHandler(a *stripe.Adapter, secret, dumpDir, driftLedger string, lock *planfile.IR, out io.Writer) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		sig := r.Header.Get("Stripe-Signature")
		ev, err := a.ParseWebhook(body, sig, secret)
		if err != nil {
			fmt.Fprintf(out, "REJECTED %v\n", err)
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if dumpDir != "" && ev.Raw != "" {
			_ = os.WriteFile(filepath.Join(dumpDir, ev.Raw+".json"), body, 0o644)
		}

		switch {
		case ev.Type != "ignored":
			fmt.Fprintf(out, "EVENT type=%s raw=%q customer=%s sub=%s price=%s\n",
				ev.Type, ev.Raw, ev.Customer, ev.SubscriptionID, ev.PriceKey)
		case lock != nil:
			if d, derr := a.DetectDrift(body, sig, secret, *lock); derr == nil && (d.Kind == "display" || d.Kind == "structural") {
				// major-impact: for structural drift on a price, count the active
				// subscriptions riding on it (Object is the price id). < 0 = not assessed.
				affected := -1
				if d.Kind == "structural" && d.Object != "" && strings.Contains(d.Key, ":price:") {
					if n, err := a.CountActiveSubscriptions(d.Object); err == nil {
						affected = n
					}
				}
				idx := ""
				if driftLedger != "" {
					if e, aerr := core.AppendDrift(driftLedger, "stripe", d, affected); aerr == nil {
						idx = fmt.Sprintf("#%d ", e.Index)
					}
				}
				impact := ""
				if affected > 0 {
					impact = fmt.Sprintf("  ⚠ %d active subscription(s)", affected)
				}
				fmt.Fprintf(out, "DRIFT %s[%s] %s field=%s expected=%q actual=%q — %s%s\n",
					idx, d.Kind, d.Key, d.Field, d.Expected, d.Actual, d.Detail, impact)
			} else {
				fmt.Fprintf(out, "EVENT type=ignored raw=%q\n", ev.Raw)
			}
		default:
			fmt.Fprintf(out, "EVENT type=ignored raw=%q\n", ev.Raw)
		}
		fmt.Fprintln(w, "ok")
	}
}

// loadLock reads a compiled planfile.lock.json for drift detection.
func loadLock(path string) (*planfile.IR, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var ir planfile.IR
	if err := json.Unmarshal(b, &ir); err != nil {
		return nil, err
	}
	return &ir, nil
}

func main() {
	addr := flag.String("addr", ":8788", "listen address")
	dump := flag.String("dump", "", "directory to save received event bodies as <type>.json fixtures")
	lockPath := flag.String("lock", "", "planfile.lock.json to detect out-of-band catalog drift against")
	driftLedger := flag.String("drift-ledger", "", "append detected drift to this JSONL ledger")
	flag.Parse()

	secret := os.Getenv("STRIPE_WEBHOOK_SECRET")
	if secret == "" {
		log.Fatal("STRIPE_WEBHOOK_SECRET is required (get it from `stripe listen --print-secret`)")
	}

	var lock *planfile.IR
	if *lockPath != "" {
		l, err := loadLock(*lockPath)
		if err != nil {
			log.Fatalf("load lock: %v", err)
		}
		lock = l
	}

	mux := http.NewServeMux()
	mux.Handle("/webhooks/stripe", newHandler(stripe.New(), secret, *dump, *driftLedger, lock, os.Stdout))
	log.Printf("webhookd on %s  (POST /webhooks/stripe)", *addr)
	log.Fatal(http.ListenAndServe(*addr, mux))
}

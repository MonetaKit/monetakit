// Command planfiled is the MonetaKit self-managed recurring engine: it keeps a
// durable queue of subscriptions in SQLite, and on a timer claims each due
// period, rates it, charges the saved payment method off-session via the PSP
// gateway, and records the outcome in a ledger — so you can run subscriptions on
// a pure gateway instead of Stripe Billing.
//
//	STRIPE_API_KEY=sk_test_... planfiled --db planfiled.db --addr :8790
//
// HTTP:
//
//	POST /subscriptions                register/update a subscription (store.Subscription JSON)
//	GET  /subscriptions/{id}/ledger    the subscription's charge history
//	POST /tick                         run one tick now (also runs on --interval)
//	GET  /healthz
package main

import (
	"encoding/json"
	"flag"
	"io"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/monetakit/monetakit/adapters/stripe"
	"github.com/monetakit/monetakit/engine"
	"github.com/monetakit/monetakit/scheduler"
	"github.com/monetakit/monetakit/store"
)

// newServer builds the HTTP API over a store + gateway. now is injectable so
// ticks are deterministic in tests. Kept separate from main for testing.
func newServer(st store.Store, gw engine.Gateway, opt scheduler.Options, now func() int64) http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		io.WriteString(w, "ok\n")
	})

	mux.HandleFunc("POST /subscriptions", func(w http.ResponseWriter, r *http.Request) {
		var sub store.Subscription
		if err := json.NewDecoder(r.Body).Decode(&sub); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if sub.ID == "" {
			http.Error(w, "subscription id is required", http.StatusBadRequest)
			return
		}
		if err := st.Upsert(sub); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})

	mux.HandleFunc("GET /subscriptions/{id}/ledger", func(w http.ResponseWriter, r *http.Request) {
		led, err := st.Ledger(r.PathValue("id"))
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		if led == nil {
			led = []store.LedgerEntry{}
		}
		writeJSON(w, led)
	})

	mux.HandleFunc("POST /tick", func(w http.ResponseWriter, _ *http.Request) {
		n, err := scheduler.Tick(st, gw, now(), opt)
		resp := map[string]any{"attempted": n}
		if err != nil {
			resp["error"] = err.Error()
		}
		writeJSON(w, resp)
	})

	return mux
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func main() {
	db := flag.String("db", "planfiled.db", "SQLite database path (or :memory:)")
	addr := flag.String("addr", ":8790", "HTTP listen address")
	interval := flag.Int("interval", 60, "tick interval in seconds")
	lease := flag.Int64("lease", 300, "claim lease seconds (also the retry backoff)")
	maxPerTick := flag.Int("max-per-tick", 1000, "cap on periods processed per tick")
	flag.Parse()

	st, err := store.OpenSQLite(*db)
	if err != nil {
		log.Fatalf("planfiled: open store: %v", err)
	}
	defer st.Close()

	// STRIPE_API_KEY from the environment (test mode). The adapter satisfies the
	// engine's Gateway (off-session Charge).
	gw := stripe.New()
	opt := scheduler.Options{LeaseSeconds: *lease, Worker: hostname(), MaxPerTick: *maxPerTick}
	nowFn := func() int64 { return time.Now().Unix() }

	go func() {
		t := time.NewTicker(time.Duration(*interval) * time.Second)
		defer t.Stop()
		for range t.C {
			if n, err := scheduler.Tick(st, gw, nowFn(), opt); n > 0 || err != nil {
				log.Printf("tick: attempted=%d err=%v", n, err)
			}
		}
	}()

	log.Printf("planfiled on %s  (db=%s, interval=%ds)", *addr, *db, *interval)
	log.Fatal(http.ListenAndServe(*addr, newServer(st, gw, opt, nowFn)))
}

func hostname() string {
	if h, _ := os.Hostname(); h != "" {
		return h
	}
	return "planfiled"
}

package scheduler

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/monetakit/monetakit/adapterkit"
	"github.com/monetakit/monetakit/store"
)

// The shared scheduler scenarios pin the billing lifecycle across languages:
// dunning retries and their idempotency keys, the notify event sequence, ledger
// rows, and whether a subscription remains claimable (past_due freeze, catch-up).
// The TS twin (packages/engine/test/scheduler_conformance.test.ts) replays the
// same file against its D1 store.
func TestSchedulerConformance(t *testing.T) {
	b, err := os.ReadFile("../conformance/scheduler/vectors.json")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Scenarios []struct {
			Name         string `json:"name"`
			Subscription struct {
				ID              string          `json:"id"`
				Customer        string          `json:"customer"`
				Currency        string          `json:"currency"`
				IntervalSeconds int64           `json:"intervalSeconds"`
				NextDueAt       int64           `json:"nextDueAt"`
				Lines           json.RawMessage `json:"lines"`
			} `json:"subscription"`
			Options struct {
				MaxPerTick    int     `json:"maxPerTick"`
				RetrySchedule []int64 `json:"retrySchedule"`
			} `json:"options"`
			Ticks []struct {
				Now     int64    `json:"now"`
				Gateway []string `json:"gateway"`
			} `json:"ticks"`
			Expect struct {
				IdempotencyKeys []string `json:"idempotencyKeys"`
				Events          []struct {
					Type        string `json:"type"`
					PeriodStart int64  `json:"periodStart"`
					Attempt     int64  `json:"attempt"`
					Amount      int64  `json:"amount"`
				} `json:"events"`
				Ledger []struct {
					PeriodStart int64  `json:"periodStart"`
					Amount      int64  `json:"amount"`
					Status      string `json:"status"`
				} `json:"ledger"`
				Probes []struct {
					Now    int64 `json:"now"`
					Claims bool  `json:"claims"`
				} `json:"probes"`
			} `json:"expect"`
		} `json:"scenarios"`
	}
	if err := json.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}

	for _, sc := range doc.Scenarios {
		t.Run(sc.Name, func(t *testing.T) {
			st := newStore(t)
			defer st.Close()
			must(t, st.Upsert(store.Subscription{
				ID:              sc.Subscription.ID,
				Customer:        sc.Subscription.Customer,
				Currency:        sc.Subscription.Currency,
				Lines:           sc.Subscription.Lines,
				IntervalSeconds: sc.Subscription.IntervalSeconds,
				NextDueAt:       sc.Subscription.NextDueAt,
				Status:          "active",
			}))

			gw := &scriptGW{t: t}
			var events []Event
			opt := Options{
				MaxPerTick:    sc.Options.MaxPerTick,
				RetrySchedule: sc.Options.RetrySchedule,
				Notify:        func(e Event) { events = append(events, e) },
			}
			for _, tick := range sc.Ticks {
				gw.outcomes = tick.Gateway
				if _, err := Tick(st, gw, tick.Now, opt); err != nil {
					t.Fatalf("tick at %d: %v", tick.Now, err)
				}
				if len(gw.outcomes) != 0 {
					t.Fatalf("tick at %d left %d scripted outcomes unconsumed", tick.Now, len(gw.outcomes))
				}
			}

			if len(gw.keys) != len(sc.Expect.IdempotencyKeys) {
				t.Fatalf("gateway calls: got %v, want %v", gw.keys, sc.Expect.IdempotencyKeys)
			}
			for i, want := range sc.Expect.IdempotencyKeys {
				if gw.keys[i] != want {
					t.Errorf("key %d: got %q, want %q", i, gw.keys[i], want)
				}
			}

			if len(events) != len(sc.Expect.Events) {
				t.Fatalf("events: got %d, want %d (%+v)", len(events), len(sc.Expect.Events), events)
			}
			for i, want := range sc.Expect.Events {
				got := events[i]
				if got.Type != want.Type || got.PeriodStart != want.PeriodStart || got.Attempt != want.Attempt || got.Amount != want.Amount {
					t.Errorf("event %d: got %+v, want %+v", i, got, want)
				}
			}

			ledger, err := st.Ledger(sc.Subscription.ID)
			must(t, err)
			if len(ledger) != len(sc.Expect.Ledger) {
				t.Fatalf("ledger: got %d rows, want %d (%+v)", len(ledger), len(sc.Expect.Ledger), ledger)
			}
			for i, want := range sc.Expect.Ledger {
				got := ledger[i]
				if got.PeriodStart != want.PeriodStart || got.Amount != want.Amount || got.Status != want.Status {
					t.Errorf("ledger %d: got %+v, want %+v", i, got, want)
				}
			}

			for _, probe := range sc.Expect.Probes {
				pgw := &scriptGW{t: t, always: "succeeded"}
				attempted, err := Tick(st, pgw, probe.Now, Options{})
				must(t, err)
				if (attempted > 0) != probe.Claims {
					t.Errorf("probe at %d: claims=%v, want %v", probe.Now, attempted > 0, probe.Claims)
				}
			}
		})
	}
}

// scriptGW returns scripted outcomes in order (or a fixed `always` outcome) and
// records the idempotency keys it was called with.
type scriptGW struct {
	t        *testing.T
	outcomes []string
	always   string
	keys     []string
}

func (g *scriptGW) Charge(token string, m adapterkit.Money, o adapterkit.ChargeOpts) (adapterkit.ChargeResult, error) {
	g.keys = append(g.keys, o.IdempotencyKey)
	if g.always != "" {
		return adapterkit.ChargeResult{Status: g.always, ProviderRef: "pi_x"}, nil
	}
	if len(g.outcomes) == 0 {
		g.t.Fatalf("unscripted gateway call (key %s)", o.IdempotencyKey)
	}
	out := g.outcomes[0]
	g.outcomes = g.outcomes[1:]
	return adapterkit.ChargeResult{Status: out, ProviderRef: "pi_x"}, nil
}

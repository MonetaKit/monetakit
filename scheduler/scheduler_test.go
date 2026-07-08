package scheduler

import (
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/monetakit/monetakit/adapterkit"
	"github.com/monetakit/monetakit/engine"
	"github.com/monetakit/monetakit/planfile"
	"github.com/monetakit/monetakit/rating"
	"github.com/monetakit/monetakit/store"
)

type fakeGW struct {
	mu     sync.Mutex
	calls  []adapterkit.Money
	keys   []string
	result adapterkit.ChargeResult
	err    error
}

func (f *fakeGW) Charge(token string, m adapterkit.Money, o adapterkit.ChargeOpts) (adapterkit.ChargeResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, m)
	f.keys = append(f.keys, o.IdempotencyKey)
	if f.err != nil {
		return adapterkit.ChargeResult{}, f.err
	}
	return f.result, nil
}

func newStore(t *testing.T) store.Store {
	t.Helper()
	s, err := store.OpenSQLite(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func lines(t *testing.T, ls ...engine.Line) json.RawMessage {
	t.Helper()
	b, err := json.Marshal(ls)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func seats() engine.Line { // 10 * 800 = 8000
	return engine.Line{Key: "seats", Price: planfile.PriceVersion{Amount: 800}, Quantity: 10}
}

func metered(usage ...int64) engine.Line { // 5 free then 800/unit
	pts := make([]rating.UsagePoint, len(usage))
	for i, q := range usage {
		pts[i] = rating.UsagePoint{Quantity: q, At: int64(i)}
	}
	return engine.Line{
		Key: "api", Metered: true, Formula: "sum", Usage: pts,
		Price: planfile.PriceVersion{TiersMode: "graduated", Tiers: []planfile.PriceTier{
			{UpTo: 5, AmountDecimal: "0"}, {UpTo: "inf", AmountDecimal: "800"},
		}},
	}
}

func sub(id string, due int64, ls json.RawMessage) store.Subscription {
	return store.Subscription{ID: id, Customer: "cus_" + id + ":pm", Currency: "usd", Lines: ls, IntervalSeconds: 100, NextDueAt: due, Status: "active"}
}

func TestTick_chargesAdvancesRecords(t *testing.T) {
	st := newStore(t)
	defer st.Close()
	gw := &fakeGW{result: adapterkit.ChargeResult{Status: "succeeded", ProviderRef: "pi_1"}}
	must(t, st.Upsert(sub("a", 100, lines(t, seats()))))
	must(t, st.Upsert(sub("future", 1000, lines(t, seats()))))

	n, err := Tick(st, gw, 150, Options{})
	if err != nil || n != 1 {
		t.Fatalf("tick: n=%d err=%v (only 'a' is due)", n, err)
	}
	if len(gw.calls) != 1 || gw.calls[0].Amount != 8000 || gw.keys[0] != "a:100:0" {
		t.Errorf("gateway: calls=%v keys=%v", gw.calls, gw.keys)
	}
	led, _ := st.Ledger("a")
	if len(led) != 1 || led[0].Status != "succeeded" || led[0].Amount != 8000 || led[0].ProviderRef != "pi_1" {
		t.Errorf("ledger: %+v", led)
	}
	// 'a' advanced to 200; nothing due at 150, due again at 250.
	if n2, _ := Tick(st, gw, 150, Options{}); n2 != 0 {
		t.Errorf("nothing should be due at 150, processed %d", n2)
	}
	if n3, _ := Tick(st, gw, 250, Options{}); n3 != 1 {
		t.Errorf("'a' due again at 250, processed %d", n3)
	}
}

// A subscription overdue by several intervals is caught up within one tick — each
// missed period charged once, with a distinct period_start + idempotency key.
func TestTick_catchesUpMissedPeriods(t *testing.T) {
	st := newStore(t)
	defer st.Close()
	gw := &fakeGW{result: adapterkit.ChargeResult{Status: "succeeded", ProviderRef: "pi"}}
	must(t, st.Upsert(sub("a", 100, lines(t, seats())))) // due 100, interval 100

	// now = 350 -> periods 100, 200, 300 are all due
	n, err := Tick(st, gw, 350, Options{})
	if err != nil || n != 3 {
		t.Fatalf("should catch up 3 periods: n=%d err=%v", n, err)
	}
	if len(gw.keys) != 3 || gw.keys[0] != "a:100:0" || gw.keys[1] != "a:200:0" || gw.keys[2] != "a:300:0" {
		t.Errorf("distinct period keys: %v", gw.keys)
	}
	led, _ := st.Ledger("a")
	if len(led) != 3 || led[0].PeriodStart != 100 || led[2].PeriodStart != 300 {
		t.Errorf("ledger should have 3 periods: %+v", led)
	}
}

func TestTick_zeroSkipsCharge(t *testing.T) {
	st := newStore(t)
	defer st.Close()
	gw := &fakeGW{result: adapterkit.ChargeResult{Status: "succeeded"}}
	must(t, st.Upsert(sub("a", 100, lines(t, metered(4))))) // within included 5 -> 0

	n, err := Tick(st, gw, 150, Options{})
	if err != nil || n != 1 {
		t.Fatalf("tick: n=%d err=%v", n, err)
	}
	if len(gw.calls) != 0 {
		t.Errorf("zero total should not charge, got %d calls", len(gw.calls))
	}
	led, _ := st.Ledger("a")
	if len(led) != 1 || led[0].Status != "skipped" || led[0].Amount != 0 {
		t.Errorf("ledger should record a skipped 0: %+v", led)
	}
}

// flakyGW fails its first `fail` charges, then succeeds — to drive dunning recovery.
type flakyGW struct {
	fail int
	n    int
	keys []string
}

func (f *flakyGW) Charge(_ string, _ adapterkit.Money, o adapterkit.ChargeOpts) (adapterkit.ChargeResult, error) {
	f.keys = append(f.keys, o.IdempotencyKey)
	f.n++
	if f.n <= f.fail {
		return adapterkit.ChargeResult{Status: "failed", ProviderRef: "pi_dead"}, nil
	}
	return adapterkit.ChargeResult{Status: "succeeded", ProviderRef: "pi_ok"}, nil
}

// A decline enters dunning: it is retried on the backoff schedule (fresh idempotency
// key each attempt, no ledger row yet), and after the schedule is exhausted the
// subscription is recorded failed and frozen past_due.
func TestTick_declineEntersDunningThenPastDue(t *testing.T) {
	st := newStore(t)
	defer st.Close()
	gw := &fakeGW{result: adapterkit.ChargeResult{Status: "failed", ProviderRef: "pi_dead"}}
	must(t, st.Upsert(sub("a", 100, lines(t, seats()))))
	opt := Options{RetrySchedule: []int64{10, 20}} // 2 retries -> 3 attempts total

	// attempt 0 (now=150): declines -> park until 160, attempts=1, no ledger.
	if n, _ := Tick(st, gw, 150, opt); n != 1 {
		t.Fatalf("attempt 0 processed: %d", n)
	}
	if led, _ := st.Ledger("a"); len(led) != 0 {
		t.Errorf("dunning writes no ledger row until resolved: %+v", led)
	}
	if n, _ := Tick(st, gw, 155, opt); n != 0 {
		t.Error("parked until 160 — not due at 155")
	}

	// attempt 1 (now=165 > 160): declines -> park until 185, attempts=2.
	if n, _ := Tick(st, gw, 165, opt); n != 1 {
		t.Fatalf("attempt 1 processed: %d", n)
	}
	// attempt 2 (now=190 > 185): schedule exhausted -> record failed + past_due.
	if n, _ := Tick(st, gw, 190, opt); n != 1 {
		t.Fatalf("attempt 2 processed: %d", n)
	}
	led, _ := st.Ledger("a")
	if len(led) != 1 || led[0].Status != "failed" || led[0].ProviderRef != "pi_dead" {
		t.Errorf("exhausted dunning records one failed row: %+v", led)
	}
	if n, _ := Tick(st, gw, 99999, opt); n != 0 {
		t.Error("past_due must never be claimed again")
	}
	if len(gw.keys) != 3 || gw.keys[0] != "a:100:0" || gw.keys[1] != "a:100:1" || gw.keys[2] != "a:100:2" {
		t.Errorf("three attempts, distinct keys: %v", gw.keys)
	}
}

// A decline that recovers on retry resolves the period succeeded and advances
// normally, with attempts reset.
func TestTick_dunningRecoversThenAdvances(t *testing.T) {
	st := newStore(t)
	defer st.Close()
	gw := &flakyGW{fail: 1} // first attempt fails, the retry succeeds
	must(t, st.Upsert(sub("a", 100, lines(t, seats()))))
	opt := Options{RetrySchedule: []int64{10, 20}}

	Tick(st, gw, 150, opt) // attempt 0 fails -> park until 160
	if led, _ := st.Ledger("a"); len(led) != 0 {
		t.Errorf("no ledger row mid-dunning: %+v", led)
	}
	Tick(st, gw, 165, opt) // attempt 1 (now > 160) succeeds -> resolve + advance to 200
	led, _ := st.Ledger("a")
	if len(led) != 1 || led[0].Status != "succeeded" || led[0].ProviderRef != "pi_ok" {
		t.Errorf("recovery records succeeded: %+v", led)
	}
	if gw.keys[0] != "a:100:0" || gw.keys[1] != "a:100:1" {
		t.Errorf("retry used a fresh key: %v", gw.keys)
	}
	// advanced to 200 with attempts reset to 0.
	c, ok, _ := st.ClaimDue(200, 60, "w")
	if !ok || c.Attempts != 0 {
		t.Errorf("next period is fresh: ok=%v attempts=%d", ok, c.Attempts)
	}
}

func TestTick_notifyDunningToPastDue(t *testing.T) {
	st := newStore(t)
	defer st.Close()
	var got []Event
	opt := Options{RetrySchedule: []int64{10, 20}, Notify: func(e Event) { got = append(got, e) }}
	gw := &fakeGW{result: adapterkit.ChargeResult{Status: "failed", ProviderRef: "pi_dead"}}
	must(t, st.Upsert(sub("a", 100, lines(t, seats()))))

	Tick(st, gw, 150, opt) // failed
	Tick(st, gw, 165, opt) // failed
	Tick(st, gw, 190, opt) // past_due

	var types []string
	for _, e := range got {
		types = append(types, e.Type)
	}
	if len(got) != 3 || types[0] != "failed" || types[1] != "failed" || types[2] != "past_due" {
		t.Fatalf("dunning events: %v", types)
	}
	if e := got[2]; e.Attempt != 2 || e.ProviderRef != "pi_dead" || e.Amount != 8000 || e.Currency != "usd" {
		t.Errorf("past_due event detail: %+v", e)
	}
}

func TestTick_notifyRecovered(t *testing.T) {
	st := newStore(t)
	defer st.Close()
	var types []string
	opt := Options{RetrySchedule: []int64{10, 20}, Notify: func(e Event) { types = append(types, e.Type) }}
	gw := &flakyGW{fail: 1} // fails once, then succeeds
	must(t, st.Upsert(sub("a", 100, lines(t, seats()))))

	Tick(st, gw, 150, opt) // failed
	Tick(st, gw, 165, opt) // recovered

	if len(types) != 2 || types[0] != "failed" || types[1] != "recovered" {
		t.Errorf("recovery events: %v", types)
	}
}

func TestTick_notifyChargedAndSkipped(t *testing.T) {
	st := newStore(t)
	defer st.Close()
	got := map[string]string{}
	opt := Options{Notify: func(e Event) { got[e.Subscription] = e.Type }}
	must(t, st.Upsert(sub("ok", 100, lines(t, seats()))))      // charges 8000
	must(t, st.Upsert(sub("zero", 100, lines(t, metered(4))))) // within included -> 0

	Tick(st, &fakeGW{result: adapterkit.ChargeResult{Status: "succeeded", ProviderRef: "pi_1"}}, 150, opt)
	if got["ok"] != "charged" || got["zero"] != "skipped" {
		t.Errorf("events: %+v", got)
	}
}

func TestTick_notifyPanicContained(t *testing.T) {
	st := newStore(t)
	defer st.Close()
	opt := Options{Notify: func(Event) { panic("boom") }}
	must(t, st.Upsert(sub("a", 100, lines(t, seats()))))

	n, err := Tick(st, &fakeGW{result: adapterkit.ChargeResult{Status: "succeeded", ProviderRef: "pi_1"}}, 150, opt)
	if n != 1 {
		t.Errorf("the period should still be attempted, got %d", n)
	}
	if err == nil || !strings.Contains(err.Error(), "notify") {
		t.Errorf("a panicking notify should be reported, got %v", err)
	}
	// the period resolved durably despite the panic — nothing due on re-tick.
	if n2, _ := Tick(st, &fakeGW{result: adapterkit.ChargeResult{Status: "succeeded"}}, 150, Options{}); n2 != 0 {
		t.Errorf("period should have advanced despite the notify panic, got %d", n2)
	}
	if led, _ := st.Ledger("a"); len(led) != 1 || led[0].Status != "succeeded" {
		t.Errorf("period should be recorded despite the notify panic: %+v", led)
	}
}

func TestTick_poisonLeasedOthersProcessed(t *testing.T) {
	st := newStore(t)
	defer st.Close()
	gw := &fakeGW{result: adapterkit.ChargeResult{Status: "succeeded", ProviderRef: "pi_1"}}
	must(t, st.Upsert(sub("bad", 50, json.RawMessage(`{"not":"an array"}`)))) // claimed first (earliest)
	must(t, st.Upsert(sub("good", 100, lines(t, seats()))))

	n, err := Tick(st, gw, 120, Options{})
	if err == nil {
		t.Error("the poison subscription should surface an error")
	}
	if n != 2 {
		t.Errorf("both should be attempted, got %d", n)
	}
	if g, _ := st.Ledger("good"); len(g) != 1 || g[0].Status != "succeeded" {
		t.Errorf("good should be charged despite the poison: %+v", g)
	}
	if b, _ := st.Ledger("bad"); len(b) != 0 {
		t.Errorf("poison should not be recorded (left leased): %+v", b)
	}
	// poison is leased (until 120+300) -> excluded from an immediate re-tick
	if n2, _ := Tick(st, gw, 121, Options{}); n2 != 0 {
		t.Errorf("poison is leased and good advanced; nothing due, got %d", n2)
	}
}

func TestTick_maxPerTickBoundsCatchUp(t *testing.T) {
	st := newStore(t)
	defer st.Close()
	gw := &fakeGW{result: adapterkit.ChargeResult{Status: "succeeded"}}
	must(t, st.Upsert(sub("a", 100, lines(t, seats())))) // very overdue: due 100, interval 100

	// now = 100000 would be ~1000 periods; cap it at 3 per tick.
	n, err := Tick(st, gw, 100000, Options{MaxPerTick: 3})
	if err != nil || n != 3 {
		t.Fatalf("should cap at 3 per tick: n=%d err=%v", n, err)
	}
	// the rest catch up on later ticks
	n2, _ := Tick(st, gw, 100000, Options{MaxPerTick: 3})
	if n2 != 3 {
		t.Errorf("next tick should process 3 more, got %d", n2)
	}
}

// a store whose ClaimDue errors, to cover the store-error path.
type errStore struct{ store.Store }

func (errStore) ClaimDue(int64, int64, string) (store.Claimed, bool, error) {
	return store.Claimed{}, false, errors.New("db down")
}

func TestTick_storeErrorStops(t *testing.T) {
	n, err := Tick(errStore{}, &fakeGW{}, 100, Options{})
	if err == nil || n != 0 {
		t.Errorf("a store error should stop the tick with n=0, got n=%d err=%v", n, err)
	}
}

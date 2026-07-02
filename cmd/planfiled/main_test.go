package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/monetakit/monetakit/adapterkit"
	"github.com/monetakit/monetakit/engine"
	"github.com/monetakit/monetakit/planfile"
	"github.com/monetakit/monetakit/scheduler"
	"github.com/monetakit/monetakit/store"
)

type fakeGW struct {
	calls  int
	result adapterkit.ChargeResult
}

func (f *fakeGW) Charge(string, adapterkit.Money, adapterkit.ChargeOpts) (adapterkit.ChargeResult, error) {
	f.calls++
	return f.result, nil
}

func TestServer_registerTickLedger(t *testing.T) {
	st, err := store.OpenSQLite(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	gw := &fakeGW{result: adapterkit.ChargeResult{Status: "succeeded", ProviderRef: "pi_1"}}
	now := int64(150)
	srv := httptest.NewServer(newServer(st, gw, scheduler.Options{}, func() int64 { return now }))
	defer srv.Close()

	// healthz
	if res, _ := http.Get(srv.URL + "/healthz"); res.StatusCode != 200 {
		t.Errorf("healthz = %d", res.StatusCode)
	}

	// register a due subscription
	lines, _ := json.Marshal([]engine.Line{{Key: "seats", Price: planfile.PriceVersion{Amount: 800}, Quantity: 10}})
	body, _ := json.Marshal(store.Subscription{
		ID: "a", Customer: "cus_a:pm", Currency: "usd", Lines: lines,
		IntervalSeconds: 100, NextDueAt: 100, Status: "active",
	})
	res, _ := http.Post(srv.URL+"/subscriptions", "application/json", bytes.NewReader(body))
	if res.StatusCode != http.StatusNoContent {
		t.Fatalf("register = %d", res.StatusCode)
	}

	// ledger empty before any tick
	if got := getLedger(t, srv.URL, "a"); len(got) != 0 {
		t.Errorf("ledger should start empty: %+v", got)
	}

	// tick — charges the due period
	var tick struct {
		Attempted int    `json:"attempted"`
		Error     string `json:"error"`
	}
	res, _ = http.Post(srv.URL+"/tick", "application/json", nil)
	json.NewDecoder(res.Body).Decode(&tick)
	if tick.Attempted != 1 || tick.Error != "" {
		t.Errorf("tick: %+v", tick)
	}
	if gw.calls != 1 {
		t.Errorf("gateway calls = %d, want 1", gw.calls)
	}

	// ledger now has the recorded charge
	led := getLedger(t, srv.URL, "a")
	if len(led) != 1 || led[0].Status != "succeeded" || led[0].Amount != 8000 || led[0].ProviderRef != "pi_1" {
		t.Errorf("ledger: %+v", led)
	}
}

func TestServer_badSubscription(t *testing.T) {
	st, _ := store.OpenSQLite(":memory:")
	defer st.Close()
	srv := httptest.NewServer(newServer(st, &fakeGW{}, scheduler.Options{}, func() int64 { return 0 }))
	defer srv.Close()

	// no id -> 400
	res, _ := http.Post(srv.URL+"/subscriptions", "application/json", bytes.NewReader([]byte(`{"customer":"c"}`)))
	if res.StatusCode != http.StatusBadRequest {
		t.Errorf("missing id should be 400, got %d", res.StatusCode)
	}
	// malformed JSON -> 400
	res, _ = http.Post(srv.URL+"/subscriptions", "application/json", bytes.NewReader([]byte(`not json`)))
	if res.StatusCode != http.StatusBadRequest {
		t.Errorf("bad JSON should be 400, got %d", res.StatusCode)
	}
}

func TestServer_tickReportsError(t *testing.T) {
	st, _ := store.OpenSQLite(":memory:")
	defer st.Close()
	srv := httptest.NewServer(newServer(st, &fakeGW{}, scheduler.Options{}, func() int64 { return 200 }))
	defer srv.Close()

	// a poison subscription (lines aren't an array) -> tick surfaces an error
	body, _ := json.Marshal(store.Subscription{
		ID: "bad", Customer: "c", Currency: "usd",
		Lines: json.RawMessage(`{"not":"array"}`), IntervalSeconds: 100, NextDueAt: 100, Status: "active",
	})
	http.Post(srv.URL+"/subscriptions", "application/json", bytes.NewReader(body))

	res, _ := http.Post(srv.URL+"/tick", "application/json", nil)
	var tick struct {
		Attempted int    `json:"attempted"`
		Error     string `json:"error"`
	}
	json.NewDecoder(res.Body).Decode(&tick)
	if tick.Attempted != 1 || tick.Error == "" {
		t.Errorf("tick should attempt the poison sub and report an error: %+v", tick)
	}
}

func getLedger(t *testing.T, base, id string) []store.LedgerEntry {
	t.Helper()
	res, err := http.Get(base + "/subscriptions/" + id + "/ledger")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var led []store.LedgerEntry
	if err := json.NewDecoder(res.Body).Decode(&led); err != nil {
		t.Fatal(err)
	}
	return led
}

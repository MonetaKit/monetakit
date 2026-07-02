package store

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"

	"gopkg.in/dnaeon/go-vcr.v3/cassette"
	"gopkg.in/dnaeon/go-vcr.v3/recorder"
)

// TestD1_vcr replays recorded *real* D1 REST round-trips, so the D1 store's
// request shaping + response parsing are exercised hermetically — no Cloudflare
// creds, no network. All D1 calls POST to the same /query URL, so it also matches
// on the request body (the SQL + params).
//
// Re-record against a real D1 database:
//
//	rm store/testdata/cassettes/d1_flow.yaml
//	RECORD=1 CLOUDFLARE_API_TOKEN=... CLOUDFLARE_ACCOUNT_ID=... MONETAKIT_TEST_D1=<uuid> \
//	  go test ./store -run TestD1_vcr
func TestD1_vcr(t *testing.T) {
	acct, db, token := "test-account", "test-db", "d1-token-replayed"
	mode := recorder.ModeReplayOnly
	if os.Getenv("RECORD") == "1" {
		mode = recorder.ModeRecordOnce
		acct, db, token = os.Getenv("CLOUDFLARE_ACCOUNT_ID"), os.Getenv("MONETAKIT_TEST_D1"), os.Getenv("CLOUDFLARE_API_TOKEN")
	}
	realAcct, realDB := os.Getenv("CLOUDFLARE_ACCOUNT_ID"), os.Getenv("MONETAKIT_TEST_D1")

	r, err := recorder.NewWithOptions(&recorder.Options{
		CassetteName:       "testdata/cassettes/d1_flow",
		Mode:               mode,
		SkipRequestLatency: true, // replay instantly — don't re-simulate the real REST latency
	})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = r.Stop() }()

	// Keep the bearer token AND the real account/database ids out of the cassette.
	r.AddHook(func(i *cassette.Interaction) error {
		delete(i.Request.Headers, "Authorization")
		if realAcct != "" {
			i.Request.URL = strings.ReplaceAll(i.Request.URL, realAcct, "test-account")
		}
		if realDB != "" {
			i.Request.URL = strings.ReplaceAll(i.Request.URL, realDB, "test-db")
		}
		return nil
	}, recorder.AfterCaptureHook)

	// All D1 requests hit /query — distinguish them by method + URL + body.
	r.SetMatcher(func(req *http.Request, i cassette.Request) bool {
		if req.Method != i.Method || req.URL.String() != i.URL {
			return false
		}
		if req.Body == nil {
			return i.Body == ""
		}
		data, _ := io.ReadAll(req.Body)
		req.Body = io.NopCloser(bytes.NewReader(data))
		return string(data) == i.Body
	})

	s, err := OpenD1(acct, db, token, WithD1HTTPClient(r.GetDefaultClient()))
	if err != nil {
		t.Fatalf("open d1: %v", err)
	}
	// Clean start (recorded too, so replay matches).
	dd := s.(*d1Store)
	for _, tbl := range []string{"subscriptions", "ledger"} {
		if _, err := dd.query("DELETE FROM " + tbl); err != nil {
			t.Fatal(err)
		}
	}

	// A linear, deterministic sequence: register -> claim -> claim(none) -> complete -> ledger.
	must(t, s.Upsert(Subscription{
		ID: "vcr", Customer: "cus_vcr:pm", Currency: "usd",
		Lines: json.RawMessage(`[{"key":"seats"}]`), IntervalSeconds: 100, NextDueAt: 100, Status: "active",
	}))

	c, ok, err := s.ClaimDue(200, 60, "w1")
	if err != nil || !ok || c.Subscription != "vcr" || c.PeriodStart != 100 || c.Customer != "cus_vcr:pm" {
		t.Fatalf("claim: ok=%v err=%v c=%+v", ok, err, c)
	}
	if _, ok, _ := s.ClaimDue(200, 60, "w2"); ok {
		t.Error("leased row should not be re-claimed")
	}
	must(t, s.Complete("vcr", 100, Charge{Amount: 8000, Status: "succeeded", ProviderRef: "pi_vcr"}, 200, 205, "active"))

	led, err := s.Ledger("vcr")
	if err != nil {
		t.Fatal(err)
	}
	if len(led) != 1 || led[0].Amount != 8000 || led[0].Status != "succeeded" || led[0].ProviderRef != "pi_vcr" || led[0].PeriodStart != 100 {
		t.Errorf("ledger: %+v", led)
	}
}

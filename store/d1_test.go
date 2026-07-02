package store

import (
	"encoding/json"
	"fmt"
	"os"
	"sync"
	"sync/atomic"
	"testing"
)

// D1 tests run only when the Cloudflare credentials + a test database id are set:
//
//	CLOUDFLARE_ACCOUNT_ID, CLOUDFLARE_API_TOKEN, MONETAKIT_TEST_D1=<database uuid>
//
// The token is read from the environment (never a flag/argv) and never logged.
func d1Config(t *testing.T) (acct, dbid, token string) {
	t.Helper()
	acct, token, dbid = os.Getenv("CLOUDFLARE_ACCOUNT_ID"), os.Getenv("CLOUDFLARE_API_TOKEN"), os.Getenv("MONETAKIT_TEST_D1")
	if acct == "" || token == "" || dbid == "" {
		t.Skip("set CLOUDFLARE_ACCOUNT_ID, CLOUDFLARE_API_TOKEN, MONETAKIT_TEST_D1 to run the D1 store tests")
	}
	return
}

func freshD1(t *testing.T, acct, dbid, token string) Store {
	t.Helper()
	s, err := OpenD1(acct, dbid, token)
	if err != nil {
		t.Fatalf("open d1: %v", err)
	}
	d := s.(*d1Store)
	for _, tbl := range []string{"subscriptions", "ledger"} {
		if _, err := d.query("DELETE FROM " + tbl); err != nil {
			t.Fatal(err)
		}
	}
	return s
}

// The same conformance suite as SQLite and Postgres — over the D1 REST API.
func TestD1_conformance(t *testing.T) {
	acct, dbid, token := d1Config(t)
	RunConformance(t, func() Store { return freshD1(t, acct, dbid, token) })
}

// A small concurrency check (each op is an HTTP round-trip to Cloudflare): the
// atomic UPDATE...RETURNING claim is race-free on D1 too (writes serialize per DB).
func TestD1_concurrentClaims(t *testing.T) {
	acct, dbid, token := d1Config(t)
	s := freshD1(t, acct, dbid, token)
	defer s.Close()

	const total = 12
	for i := 0; i < total; i++ {
		must(t, s.Upsert(Subscription{
			ID: fmt.Sprintf("s%02d", i), Customer: "c", Currency: "usd",
			Lines: json.RawMessage("[]"), IntervalSeconds: 100, NextDueAt: 100, Status: "active",
		}))
	}

	var mu sync.Mutex
	counts := map[string]int{}
	var claimed int64
	var wg sync.WaitGroup
	for w := 0; w < 4; w++ {
		wg.Add(1)
		go func(w int) {
			defer wg.Done()
			owner := fmt.Sprintf("w%d", w)
			for {
				c, ok, err := s.ClaimDue(200, 60, owner)
				if err != nil {
					t.Errorf("claim: %v", err)
					return
				}
				if !ok {
					return
				}
				mu.Lock()
				counts[c.Subscription]++
				mu.Unlock()
				atomic.AddInt64(&claimed, 1)
			}
		}(w)
	}
	wg.Wait()

	if claimed != total {
		t.Errorf("claimed %d, want %d", claimed, total)
	}
	for id, n := range counts {
		if n != 1 {
			t.Errorf("subscription %s claimed %d times (want exactly 1)", id, n)
		}
	}
}

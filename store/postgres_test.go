package store

import (
	"encoding/json"
	"fmt"
	"os"
	"sync"
	"sync/atomic"
	"testing"
)

// Postgres tests run only when MONETAKIT_TEST_POSTGRES is set to a DSN, e.g.
//
//	MONETAKIT_TEST_POSTGRES=postgres://user@localhost:5432/monetakit_test?sslmode=disable
func pgDSN(t *testing.T) string {
	t.Helper()
	dsn := os.Getenv("MONETAKIT_TEST_POSTGRES")
	if dsn == "" {
		t.Skip("set MONETAKIT_TEST_POSTGRES to run the Postgres store tests")
	}
	return dsn
}

func freshPG(t *testing.T, dsn string) Store {
	t.Helper()
	s, err := OpenPostgres(dsn)
	if err != nil {
		t.Fatalf("open postgres: %v", err)
	}
	if _, err := s.(*postgresStore).db.Exec("TRUNCATE subscriptions, ledger"); err != nil {
		t.Fatal(err)
	}
	return s
}

// The same conformance suite as SQLite — proving the two backends behave
// identically behind the Store interface.
func TestPostgres_conformance(t *testing.T) {
	dsn := pgDSN(t)
	RunConformance(t, func() Store { return freshPG(t, dsn) })
}

// TestPostgres_concurrentClaims proves FOR UPDATE SKIP LOCKED: under real
// concurrent writers (Postgres, unlike SQLite), 8 workers over 50 due rows each
// claim a distinct row exactly once — no double-claim.
func TestPostgres_concurrentClaims(t *testing.T) {
	dsn := pgDSN(t)
	s := freshPG(t, dsn)
	defer s.Close()

	const total = 50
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
	for w := 0; w < 8; w++ {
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

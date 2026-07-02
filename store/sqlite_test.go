package store

import (
	"encoding/json"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
)

func TestSQLite_conformance(t *testing.T) {
	RunConformance(t, func() Store {
		s, err := OpenSQLite(":memory:")
		if err != nil {
			t.Fatal(err)
		}
		return s
	})
}

// TestSQLite_concurrentClaims proves the atomic claim under real contention: 8
// workers race over 50 due subscriptions across separate connections on a shared
// file DB — each row must be claimed exactly once, none twice.
func TestSQLite_concurrentClaims(t *testing.T) {
	s, err := OpenSQLite(t.TempDir() + "/q.db")
	if err != nil {
		t.Fatal(err)
	}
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

package store

import (
	"encoding/json"
	"testing"
)

// RunConformance exercises a Store implementation against the engine's contract.
// newStore must return a fresh, empty store per call. Each backend's test package
// calls this, so SQLite, D1, and Postgres are held to the same behavior.
func RunConformance(t *testing.T, newStore func() Store) {
	sub := func(id string, due int64) Subscription {
		return Subscription{
			ID: id, Customer: "cus_" + id, Currency: "usd",
			Lines: json.RawMessage(`[{"key":"seats"}]`), IntervalSeconds: 100, NextDueAt: due, Status: "active",
		}
	}

	t.Run("claims due, skips not-due", func(t *testing.T) {
		s := newStore()
		defer s.Close()
		must(t, s.Upsert(sub("a", 100)))
		must(t, s.Upsert(sub("b", 500)))
		c, ok, err := s.ClaimDue(200, 60, "w1")
		if err != nil || !ok || c.Subscription != "a" {
			t.Fatalf("should claim a: ok=%v err=%v c=%+v", ok, err, c)
		}
		if c.PeriodStart != 100 || c.Customer != "cus_a" {
			t.Errorf("claimed fields: %+v", c)
		}
		if _, ok, _ := s.ClaimDue(200, 60, "w1"); ok {
			t.Error("b is not due at 200 — should not claim")
		}
	})

	t.Run("lease excludes, expiry reclaims", func(t *testing.T) {
		s := newStore()
		defer s.Close()
		must(t, s.Upsert(sub("a", 100)))
		if _, ok, _ := s.ClaimDue(200, 60, "w1"); !ok { // leased until 260
			t.Fatal("first claim")
		}
		if _, ok, _ := s.ClaimDue(200, 60, "w2"); ok {
			t.Error("leased row should not be re-claimed")
		}
		if _, ok, _ := s.ClaimDue(300, 60, "w2"); !ok { // 260 < 300 → expired
			t.Error("expired lease should be reclaimable")
		}
	})

	t.Run("complete advances, writes ledger, clears lease", func(t *testing.T) {
		s := newStore()
		defer s.Close()
		must(t, s.Upsert(sub("a", 100)))
		c, _, _ := s.ClaimDue(200, 60, "w1")
		must(t, s.Complete("a", c.PeriodStart, Charge{Amount: 9600, Status: "succeeded", ProviderRef: "pi_1"}, 200, 205, "active"))
		if _, ok, _ := s.ClaimDue(150, 60, "w1"); ok {
			t.Error("advanced to 200 — should not be due at 150")
		}
		if _, ok, _ := s.ClaimDue(250, 60, "w1"); !ok {
			t.Error("should be due again at 250")
		}
		led, _ := s.Ledger("a")
		if len(led) != 1 || led[0].Amount != 9600 || led[0].Status != "succeeded" || led[0].ProviderRef != "pi_1" {
			t.Errorf("ledger: %+v", led)
		}
	})

	t.Run("an absent provider_ref round-trips as empty (stored NULL)", func(t *testing.T) {
		s := newStore()
		defer s.Close()
		must(t, s.Upsert(sub("a", 100)))
		// a skipped period: zero amount, no charge reference.
		must(t, s.Complete("a", 100, Charge{Amount: 0, Status: "skipped"}, 200, 150, "active"))
		led, _ := s.Ledger("a")
		if len(led) != 1 || led[0].ProviderRef != "" {
			t.Errorf("absent provider_ref should read back empty: %+v", led)
		}
	})

	t.Run("ledger is idempotent per period", func(t *testing.T) {
		s := newStore()
		defer s.Close()
		must(t, s.Upsert(sub("a", 100)))
		must(t, s.Complete("a", 100, Charge{Amount: 500, Status: "succeeded"}, 200, 1, "active"))
		must(t, s.Complete("a", 100, Charge{Amount: 999, Status: "succeeded"}, 300, 2, "active")) // same period
		led, _ := s.Ledger("a")
		if len(led) != 1 || led[0].Amount != 500 {
			t.Errorf("re-completing a period must not duplicate/overwrite: %+v", led)
		}
	})

	t.Run("reschedule parks + counts attempts, keeps period, writes no ledger (dunning)", func(t *testing.T) {
		s := newStore()
		defer s.Close()
		must(t, s.Upsert(sub("a", 100)))
		c, _, _ := s.ClaimDue(200, 60, "w1")
		if c.Attempts != 0 {
			t.Fatalf("first claim should have 0 attempts, got %d", c.Attempts)
		}
		// a failed attempt: park until 400, attempts -> 1, no ledger row yet.
		must(t, s.Reschedule("a", 400, 1))
		if led, _ := s.Ledger("a"); len(led) != 0 {
			t.Errorf("reschedule must not write a ledger row: %+v", led)
		}
		if _, ok, _ := s.ClaimDue(300, 60, "w1"); ok {
			t.Error("parked until 400 — should not be claimable at 300")
		}
		c2, ok, _ := s.ClaimDue(500, 60, "w1")
		if !ok || c2.Attempts != 1 || c2.PeriodStart != 100 {
			t.Errorf("reclaim past 400: want attempts=1 period=100, got ok=%v attempts=%d period=%d", ok, c2.Attempts, c2.PeriodStart)
		}
	})

	t.Run("complete resets attempts and sets status", func(t *testing.T) {
		s := newStore()
		defer s.Close()
		must(t, s.Upsert(sub("a", 100)))
		must(t, s.Reschedule("a", 100, 2)) // mid-dunning: 2 attempts
		// exhausted -> past_due; no longer claimable.
		must(t, s.Complete("a", 100, Charge{Amount: 500, Status: "failed"}, 200, 150, "past_due"))
		if _, ok, _ := s.ClaimDue(9999, 60, "w1"); ok {
			t.Error("past_due subscription must not be claimed")
		}
	})

	t.Run("release puts it back", func(t *testing.T) {
		s := newStore()
		defer s.Close()
		must(t, s.Upsert(sub("a", 100)))
		if _, ok, _ := s.ClaimDue(200, 600, "w1"); !ok { // long lease
			t.Fatal("claim")
		}
		must(t, s.Release("a"))
		if _, ok, _ := s.ClaimDue(200, 60, "w2"); !ok {
			t.Error("released row should be immediately claimable")
		}
	})

	t.Run("drains all due exactly once", func(t *testing.T) {
		s := newStore()
		defer s.Close()
		for _, id := range []string{"a", "b", "c"} {
			must(t, s.Upsert(sub(id, 100)))
		}
		seen := map[string]bool{}
		for {
			c, ok, err := s.ClaimDue(200, 60, "w1")
			if err != nil {
				t.Fatal(err)
			}
			if !ok {
				break
			}
			if seen[c.Subscription] {
				t.Errorf("claimed %s twice", c.Subscription)
			}
			seen[c.Subscription] = true
		}
		if len(seen) != 3 {
			t.Errorf("should drain 3 due subs, got %d", len(seen))
		}
	})
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

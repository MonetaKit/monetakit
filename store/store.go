// Package store is the self-managed engine's durable state: a due-work queue with
// lease-based claiming and an idempotent charge ledger. The claim model —
// a single atomic UPDATE...RETURNING plus a lease for crash recovery — is
// portable across SQLite, Cloudflare D1, and Postgres (no SELECT FOR UPDATE SKIP
// LOCKED, which Postgres needs only because it has concurrent writers). Because
// charging is gateway-idempotent, the store needs at-least-once delivery + a
// ledger keyed on (subscription, period), not DB-level exactly-once locking.
package store

import "encoding/json"

// Subscription is a recurring schedule the engine bills. Lines is an opaque
// billing template (the scheduler owns its shape); the store only persists it.
type Subscription struct {
	ID              string          `json:"id"`
	Customer        string          `json:"customer"` // charge token
	Currency        string          `json:"currency"`
	Lines           json.RawMessage `json:"lines"`
	IntervalSeconds int64           `json:"intervalSeconds"`
	NextDueAt       int64           `json:"nextDueAt"` // unix seconds
	Status          string          `json:"status"`    // active | canceled
}

// Claimed is a leased, due subscription ready to bill for one period.
type Claimed struct {
	Subscription    string          `json:"subscription"`
	PeriodStart     int64           `json:"periodStart"` // the due_at that was claimed
	Customer        string          `json:"customer"`
	Currency        string          `json:"currency"`
	Lines           json.RawMessage `json:"lines"`
	IntervalSeconds int64           `json:"intervalSeconds"`
	Attempts        int64           `json:"attempts"` // failed charges so far this period (dunning)
}

// Charge is the outcome to record for a period.
type Charge struct {
	Amount      int64  `json:"amount"`
	Status      string `json:"status"` // succeeded | failed | skipped
	ProviderRef string `json:"providerRef,omitempty"`
}

// LedgerEntry is one recorded period charge (its final, resolved outcome).
type LedgerEntry struct {
	Subscription string `json:"subscription"`
	PeriodStart  int64  `json:"periodStart"`
	Amount       int64  `json:"amount"`
	Status       string `json:"status"`
	ProviderRef  string `json:"providerRef,omitempty"`
	ChargedAt    int64  `json:"chargedAt"`
}

// Store is the engine's durable state.
type Store interface {
	// Upsert registers or updates a subscription's schedule.
	Upsert(sub Subscription) error
	// ClaimDue atomically claims the next due, unleased subscription, leasing it
	// until now+leaseSeconds. Returns (_, false) when nothing is due. The claim
	// carries Attempts — how many times this period has already failed.
	ClaimDue(now, leaseSeconds int64, owner string) (Claimed, bool, error)
	// Complete records the period's resolved charge (idempotent on
	// subscription+periodStart), advances to nextDueAt, resets attempts, sets the
	// subscription status (active | past_due), and clears the lease.
	Complete(subscription string, periodStart int64, charge Charge, nextDueAt, chargedAt int64, status string) error
	// Reschedule records a failed attempt that will be retried: it parks the
	// subscription (via its lease) until retryAt and sets the attempts counter,
	// leaving next_due_at — the period being billed — fixed so the idempotency key
	// and ledger period don't drift. No ledger row is written until Complete.
	Reschedule(subscription string, retryAt, attempts int64) error
	// Release drops the lease without advancing — a transient failure to retry.
	Release(subscription string) error
	// Ledger returns a subscription's recorded charges, oldest first.
	Ledger(subscription string) ([]LedgerEntry, error)
	// Close releases resources.
	Close() error
}

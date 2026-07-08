package store

import (
	"database/sql"
	"strconv"
	"strings"
)

// sqlStore is the shared database/sql implementation of everything except the
// claim: Upsert / Complete / Release / Ledger are one set of `?`-placeholder
// queries that both SQLite and Postgres use (only rebind + schema types differ).
//
// ClaimDue is NOT here — it's the one operation whose correct concurrency
// primitive differs by engine. SQLite serializes writers, so a single atomic
// UPDATE...RETURNING is race-free (sqliteStore). Postgres has concurrent writers,
// where two subqueries could pick the same row and both claim it, so it needs
// SELECT ... FOR UPDATE SKIP LOCKED (postgresStore). Both satisfy the same Store
// and pass the same RunConformance.
type sqlStore struct {
	db     *sql.DB
	rebind func(string) string // ? -> ? (SQLite) or ? -> $1,$2,… (Postgres)
}

func (s *sqlStore) Close() error { return s.db.Close() }

// nullIfEmpty maps an absent optional string to SQL NULL. An absent provider_ref
// (a skipped period, or a failure before a PaymentIntent existed) is stored as
// NULL rather than an empty string, matching the TS engine, so `provider_ref IS
// NULL` is a reliable "no charge reference" filter across both writers.
func nullIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func (s *sqlStore) Upsert(sub Subscription) error {
	if sub.Status == "" {
		sub.Status = "active"
	}
	_, err := s.db.Exec(s.rebind(`
		INSERT INTO subscriptions (id, customer, currency, lines, interval_seconds, next_due_at, status)
		VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET
		  customer=excluded.customer, currency=excluded.currency, lines=excluded.lines,
		  interval_seconds=excluded.interval_seconds, next_due_at=excluded.next_due_at, status=excluded.status`),
		sub.ID, sub.Customer, sub.Currency, string(sub.Lines), sub.IntervalSeconds, sub.NextDueAt, sub.Status)
	return err
}

func (s *sqlStore) Complete(sub string, periodStart int64, ch Charge, nextDueAt, chargedAt int64, status string) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(s.rebind(`
		INSERT INTO ledger (subscription, period_start, amount, status, provider_ref, charged_at)
		VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT (subscription, period_start) DO NOTHING`),
		sub, periodStart, ch.Amount, ch.Status, nullIfEmpty(ch.ProviderRef), chargedAt); err != nil {
		return err
	}
	if _, err := tx.Exec(s.rebind(`
		UPDATE subscriptions SET next_due_at = ?, attempts = 0, status = ?, lease_owner = NULL, lease_until = NULL WHERE id = ?`),
		nextDueAt, status, sub); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *sqlStore) Reschedule(sub string, retryAt, attempts int64) error {
	// Park the row until retryAt via its lease — next_due_at (the period being
	// billed) stays fixed, so the idempotency key + ledger period don't drift
	// across dunning attempts. The lease already means "not actionable until".
	_, err := s.db.Exec(s.rebind(`
		UPDATE subscriptions SET lease_until = ?, attempts = ? WHERE id = ?`),
		retryAt, attempts, sub)
	return err
}

func (s *sqlStore) Release(sub string) error {
	_, err := s.db.Exec(s.rebind(`UPDATE subscriptions SET lease_owner = NULL, lease_until = NULL WHERE id = ?`), sub)
	return err
}

func (s *sqlStore) Ledger(sub string) ([]LedgerEntry, error) {
	rows, err := s.db.Query(s.rebind(`
		SELECT subscription, period_start, amount, status, provider_ref, charged_at
		  FROM ledger WHERE subscription = ? ORDER BY period_start`), sub)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []LedgerEntry
	for rows.Next() {
		var e LedgerEntry
		var ref sql.NullString
		if err := rows.Scan(&e.Subscription, &e.PeriodStart, &e.Amount, &e.Status, &ref, &e.ChargedAt); err != nil {
			return nil, err
		}
		e.ProviderRef = ref.String
		out = append(out, e)
	}
	return out, rows.Err()
}

// identity rebind: SQLite uses positional `?`.
func rebindQ(q string) string { return q }

// dollar rebind: Postgres uses $1, $2, … in order.
func rebindDollar(q string) string {
	var b strings.Builder
	n := 0
	for i := 0; i < len(q); i++ {
		if q[i] == '?' {
			n++
			b.WriteByte('$')
			b.WriteString(strconv.Itoa(n))
		} else {
			b.WriteByte(q[i])
		}
	}
	return b.String()
}

package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"strings"

	_ "modernc.org/sqlite"
)

type sqliteStore struct{ db *sql.DB }

const sqliteSchema = `
CREATE TABLE IF NOT EXISTS subscriptions (
  id               TEXT PRIMARY KEY,
  customer         TEXT NOT NULL,
  currency         TEXT NOT NULL,
  lines            TEXT NOT NULL,
  interval_seconds INTEGER NOT NULL,
  next_due_at      INTEGER NOT NULL,
  lease_owner      TEXT,
  lease_until      INTEGER,
  status           TEXT NOT NULL DEFAULT 'active'
);
CREATE INDEX IF NOT EXISTS idx_sub_due ON subscriptions(status, next_due_at);
CREATE TABLE IF NOT EXISTS ledger (
  subscription TEXT    NOT NULL,
  period_start INTEGER NOT NULL,
  amount       INTEGER NOT NULL,
  status       TEXT    NOT NULL,
  provider_ref TEXT,
  charged_at   INTEGER NOT NULL,
  PRIMARY KEY (subscription, period_start)
);
`

// OpenSQLite opens (creating if needed) a SQLite-backed Store. dsn is a file path
// or ":memory:". WAL keeps readers off the writer's back; a busy timeout makes
// concurrent workers wait for the write lock instead of erroring "database is
// locked". Pure-Go driver (modernc) — no cgo, so the binary stays static.
func OpenSQLite(dsn string) (Store, error) {
	memory := dsn == "" || dsn == ":memory:" || strings.Contains(dsn, ":memory:")

	// Pragmas go in the DSN so every pooled connection gets them (busy_timeout is
	// per-connection; setting it once post-open would miss the other connections).
	sep := "?"
	if strings.Contains(dsn, "?") {
		sep = "&"
	}
	full := dsn + sep + "_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)"
	if !memory {
		full += "&_pragma=journal_mode(WAL)"
	}

	db, err := sql.Open("sqlite", full)
	if err != nil {
		return nil, err
	}
	// A :memory: database is per-connection — pin the pool to one so all queries
	// hit the same in-memory DB.
	if memory {
		db.SetMaxOpenConns(1)
	}
	if _, err := db.Exec(sqliteSchema); err != nil {
		db.Close()
		return nil, err
	}
	return &sqliteStore{db: db}, nil
}

func (s *sqliteStore) Close() error { return s.db.Close() }

func (s *sqliteStore) Upsert(sub Subscription) error {
	if sub.Status == "" {
		sub.Status = "active"
	}
	_, err := s.db.Exec(`
		INSERT INTO subscriptions (id, customer, currency, lines, interval_seconds, next_due_at, status)
		VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
		  customer=excluded.customer, currency=excluded.currency, lines=excluded.lines,
		  interval_seconds=excluded.interval_seconds, next_due_at=excluded.next_due_at, status=excluded.status`,
		sub.ID, sub.Customer, sub.Currency, string(sub.Lines), sub.IntervalSeconds, sub.NextDueAt, sub.Status)
	return err
}

// ClaimDue is one atomic UPDATE...RETURNING. SQLite serializes writers, so no two
// workers can claim the same row — the second's write waits for the first to
// commit, then the row is no longer due-and-unleased. No SKIP LOCKED needed.
func (s *sqliteStore) ClaimDue(now, leaseSeconds int64, owner string) (Claimed, bool, error) {
	row := s.db.QueryRow(`
		UPDATE subscriptions
		   SET lease_owner = ?, lease_until = ?
		 WHERE id = (
		   SELECT id FROM subscriptions
		    WHERE status = 'active' AND next_due_at <= ?
		      AND (lease_until IS NULL OR lease_until < ?)
		    ORDER BY next_due_at
		    LIMIT 1)
		RETURNING id, customer, currency, lines, interval_seconds, next_due_at`,
		owner, now+leaseSeconds, now, now)

	var c Claimed
	var lines string
	if err := row.Scan(&c.Subscription, &c.Customer, &c.Currency, &lines, &c.IntervalSeconds, &c.PeriodStart); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Claimed{}, false, nil
		}
		return Claimed{}, false, err
	}
	c.Lines = json.RawMessage(lines)
	return c, true, nil
}

func (s *sqliteStore) Complete(sub string, periodStart int64, ch Charge, nextDueAt, chargedAt int64) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// idempotent: re-completing the same period is a no-op on the ledger.
	if _, err := tx.Exec(`
		INSERT INTO ledger (subscription, period_start, amount, status, provider_ref, charged_at)
		VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT(subscription, period_start) DO NOTHING`,
		sub, periodStart, ch.Amount, ch.Status, ch.ProviderRef, chargedAt); err != nil {
		return err
	}
	if _, err := tx.Exec(`
		UPDATE subscriptions SET next_due_at = ?, lease_owner = NULL, lease_until = NULL WHERE id = ?`,
		nextDueAt, sub); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *sqliteStore) Release(sub string) error {
	_, err := s.db.Exec(`UPDATE subscriptions SET lease_owner = NULL, lease_until = NULL WHERE id = ?`, sub)
	return err
}

func (s *sqliteStore) Ledger(sub string) ([]LedgerEntry, error) {
	rows, err := s.db.Query(`
		SELECT subscription, period_start, amount, status, provider_ref, charged_at
		  FROM ledger WHERE subscription = ? ORDER BY period_start`, sub)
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

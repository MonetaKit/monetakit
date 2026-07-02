package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"strings"

	_ "modernc.org/sqlite"
)

// sqliteStore adds the SQLite claim to the shared sqlStore.
type sqliteStore struct{ sqlStore }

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
		RETURNING id, customer, currency, lines, interval_seconds, next_due_at, attempts`,
		owner, now+leaseSeconds, now, now)

	var c Claimed
	var lines string
	if err := row.Scan(&c.Subscription, &c.Customer, &c.Currency, &lines, &c.IntervalSeconds, &c.PeriodStart, &c.Attempts); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Claimed{}, false, nil
		}
		return Claimed{}, false, err
	}
	c.Lines = json.RawMessage(lines)
	return c, true, nil
}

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
  attempts         INTEGER NOT NULL DEFAULT 0,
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
	return &sqliteStore{sqlStore{db: db, rebind: rebindQ}}, nil
}

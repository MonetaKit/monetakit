package store

import (
	"database/sql"
	"encoding/json"
	"errors"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// postgresStore adds the Postgres claim to the shared sqlStore.
type postgresStore struct{ sqlStore }

// ClaimDue uses SELECT ... FOR UPDATE SKIP LOCKED — Postgres has concurrent
// writers, so it locks and skips a claimed row rather than letting two workers'
// subqueries pick the same one (which a bare UPDATE...RETURNING would allow).
func (s *postgresStore) ClaimDue(now, leaseSeconds int64, owner string) (Claimed, bool, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return Claimed{}, false, err
	}
	defer tx.Rollback()

	var c Claimed
	var lines string
	err = tx.QueryRow(`
		SELECT id, customer, currency, lines, interval_seconds, next_due_at, attempts
		  FROM subscriptions
		 WHERE status = 'active' AND next_due_at <= $1
		   AND (lease_until IS NULL OR lease_until < $1)
		 ORDER BY next_due_at
		 FOR UPDATE SKIP LOCKED
		 LIMIT 1`, now).
		Scan(&c.Subscription, &c.Customer, &c.Currency, &lines, &c.IntervalSeconds, &c.PeriodStart, &c.Attempts)
	if errors.Is(err, sql.ErrNoRows) {
		return Claimed{}, false, nil
	}
	if err != nil {
		return Claimed{}, false, err
	}
	if _, err := tx.Exec(`UPDATE subscriptions SET lease_owner = $1, lease_until = $2 WHERE id = $3`,
		owner, now+leaseSeconds, c.Subscription); err != nil {
		return Claimed{}, false, err
	}
	if err := tx.Commit(); err != nil {
		return Claimed{}, false, err
	}
	c.Lines = json.RawMessage(lines)
	return c, true, nil
}

// BIGINT (not INTEGER) for the unix-time and amount columns — Postgres INTEGER is
// 32-bit and would overflow. Otherwise the schema and every query are identical to
// SQLite; only the placeholder style differs (rebindDollar).
const postgresSchema = `
CREATE TABLE IF NOT EXISTS subscriptions (
  id               TEXT PRIMARY KEY,
  customer         TEXT NOT NULL,
  currency         TEXT NOT NULL,
  lines            TEXT NOT NULL,
  interval_seconds BIGINT NOT NULL,
  next_due_at      BIGINT NOT NULL,
  lease_owner      TEXT,
  lease_until      BIGINT,
  attempts         BIGINT NOT NULL DEFAULT 0,
  status           TEXT NOT NULL DEFAULT 'active'
);
CREATE INDEX IF NOT EXISTS idx_sub_due ON subscriptions(status, next_due_at);
CREATE TABLE IF NOT EXISTS ledger (
  subscription TEXT   NOT NULL,
  period_start BIGINT NOT NULL,
  amount       BIGINT NOT NULL,
  status       TEXT   NOT NULL,
  provider_ref TEXT,
  charged_at   BIGINT NOT NULL,
  PRIMARY KEY (subscription, period_start)
);
`

// OpenPostgres opens a Postgres-backed Store (pgx via database/sql). dsn is a
// libpq/URL connection string, e.g. "postgres://user@localhost:5432/db?sslmode=disable".
func OpenPostgres(dsn string) (Store, error) {
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return nil, err
	}
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, err
	}
	if _, err := db.Exec(postgresSchema); err != nil {
		db.Close()
		return nil, err
	}
	return &postgresStore{sqlStore{db: db, rebind: rebindDollar}}, nil
}

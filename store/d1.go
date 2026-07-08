package store

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
)

// d1Store is a Cloudflare D1 backend over the D1 REST API. D1 is SQLite-dialect
// and serializes writes per database, so the claim is the same atomic
// UPDATE...RETURNING as SQLite (race-free). D1 has no interactive transactions,
// so every operation is a single statement — Complete is two idempotent
// statements (ledger upsert + advance), safe without a transaction because the
// charge is gateway-idempotent and the ledger key is unique.
type d1Store struct {
	http  *http.Client
	base  string
	token string
}

// D1Option configures a D1 store (e.g. an injected HTTP client for tests).
type D1Option func(*d1Store)

// WithD1HTTPClient injects the HTTP client — used to drive D1 through go-vcr in
// tests so the REST round-trips replay hermetically.
func WithD1HTTPClient(c *http.Client) D1Option { return func(s *d1Store) { s.http = c } }

// OpenD1 opens a D1-backed Store over the REST API and ensures the schema. The
// token authenticates the account; it is never logged.
func OpenD1(accountID, databaseID, token string, opts ...D1Option) (Store, error) {
	s := &d1Store{
		http:  http.DefaultClient,
		base:  "https://api.cloudflare.com/client/v4/accounts/" + accountID + "/d1/database/" + databaseID,
		token: token,
	}
	for _, o := range opts {
		o(s)
	}
	// D1 runs one statement per request; create each table/index separately.
	for _, stmt := range []string{
		`CREATE TABLE IF NOT EXISTS subscriptions (
		   id TEXT PRIMARY KEY, customer TEXT NOT NULL, currency TEXT NOT NULL, lines TEXT NOT NULL,
		   interval_seconds INTEGER NOT NULL, next_due_at INTEGER NOT NULL,
		   lease_owner TEXT, lease_until INTEGER, attempts INTEGER NOT NULL DEFAULT 0,
		   status TEXT NOT NULL DEFAULT 'active')`,
		`CREATE INDEX IF NOT EXISTS idx_sub_due ON subscriptions(status, next_due_at)`,
		`CREATE TABLE IF NOT EXISTS ledger (
		   subscription TEXT NOT NULL, period_start INTEGER NOT NULL, amount INTEGER NOT NULL,
		   status TEXT NOT NULL, provider_ref TEXT, charged_at INTEGER NOT NULL,
		   PRIMARY KEY (subscription, period_start))`,
	} {
		if _, err := s.query(stmt); err != nil {
			return nil, err
		}
	}
	return s, nil
}

func (s *d1Store) Close() error { return nil }

// query runs one SQL statement against D1 and returns its rows (nil for writes).
func (s *d1Store) query(sql string, params ...any) ([]map[string]any, error) {
	if params == nil {
		params = []any{}
	}
	body, _ := json.Marshal(map[string]any{"sql": sql, "params": params})
	req, err := http.NewRequest(http.MethodPost, s.base+"/query", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+s.token)
	req.Header.Set("Content-Type", "application/json")
	res, err := s.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)

	var r struct {
		Result []struct {
			Results []map[string]any `json:"results"`
		} `json:"result"`
		Success bool `json:"success"`
		Errors  []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	if err := json.Unmarshal(b, &r); err != nil {
		return nil, fmt.Errorf("d1: decode response: %w", err)
	}
	if !r.Success {
		if len(r.Errors) > 0 {
			return nil, fmt.Errorf("d1: %s", r.Errors[0].Message)
		}
		return nil, fmt.Errorf("d1: query failed (status %d)", res.StatusCode)
	}
	if len(r.Result) == 0 {
		return nil, nil
	}
	return r.Result[0].Results, nil
}

func (s *d1Store) Upsert(sub Subscription) error {
	if sub.Status == "" {
		sub.Status = "active"
	}
	_, err := s.query(`
		INSERT INTO subscriptions (id, customer, currency, lines, interval_seconds, next_due_at, status)
		VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET
		  customer=excluded.customer, currency=excluded.currency, lines=excluded.lines,
		  interval_seconds=excluded.interval_seconds, next_due_at=excluded.next_due_at, status=excluded.status`,
		sub.ID, sub.Customer, sub.Currency, string(sub.Lines), sub.IntervalSeconds, sub.NextDueAt, sub.Status)
	return err
}

func (s *d1Store) ClaimDue(now, leaseSeconds int64, owner string) (Claimed, bool, error) {
	rows, err := s.query(`
		UPDATE subscriptions
		   SET lease_owner = ?, lease_until = ?
		 WHERE id = (
		   SELECT id FROM subscriptions
		    WHERE status = 'active' AND next_due_at <= ?
		      AND (lease_until IS NULL OR lease_until < ?)
		    ORDER BY next_due_at LIMIT 1)
		RETURNING id, customer, currency, lines, interval_seconds, next_due_at, attempts`,
		owner, now+leaseSeconds, now, now)
	if err != nil {
		return Claimed{}, false, err
	}
	if len(rows) == 0 {
		return Claimed{}, false, nil
	}
	row := rows[0]
	return Claimed{
		Subscription:    d1Str(row["id"]),
		Customer:        d1Str(row["customer"]),
		Currency:        d1Str(row["currency"]),
		Lines:           json.RawMessage(d1Str(row["lines"])),
		IntervalSeconds: d1Int(row["interval_seconds"]),
		PeriodStart:     d1Int(row["next_due_at"]),
		Attempts:        d1Int(row["attempts"]),
	}, true, nil
}

func (s *d1Store) Complete(sub string, periodStart int64, ch Charge, nextDueAt, chargedAt int64, status string) error {
	// Two idempotent statements, no transaction (D1 has none interactively). Safe:
	// the ledger key is unique and re-charging the same period is a gateway no-op.
	if _, err := s.query(`
		INSERT INTO ledger (subscription, period_start, amount, status, provider_ref, charged_at)
		VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT (subscription, period_start) DO NOTHING`,
		sub, periodStart, ch.Amount, ch.Status, nullIfEmpty(ch.ProviderRef), chargedAt); err != nil {
		return err
	}
	_, err := s.query(`
		UPDATE subscriptions SET next_due_at = ?, attempts = 0, status = ?, lease_owner = NULL, lease_until = NULL WHERE id = ?`,
		nextDueAt, status, sub)
	return err
}

func (s *d1Store) Reschedule(sub string, retryAt, attempts int64) error {
	// Park via the lease (see sqlStore.Reschedule): next_due_at stays fixed so the
	// idempotency key + ledger period don't drift across dunning attempts.
	_, err := s.query(`
		UPDATE subscriptions SET lease_until = ?, attempts = ? WHERE id = ?`,
		retryAt, attempts, sub)
	return err
}

func (s *d1Store) Release(sub string) error {
	_, err := s.query(`UPDATE subscriptions SET lease_owner = NULL, lease_until = NULL WHERE id = ?`, sub)
	return err
}

func (s *d1Store) Ledger(sub string) ([]LedgerEntry, error) {
	rows, err := s.query(`
		SELECT subscription, period_start, amount, status, provider_ref, charged_at
		  FROM ledger WHERE subscription = ? ORDER BY period_start`, sub)
	if err != nil {
		return nil, err
	}
	out := make([]LedgerEntry, 0, len(rows))
	for _, row := range rows {
		out = append(out, LedgerEntry{
			Subscription: d1Str(row["subscription"]),
			PeriodStart:  d1Int(row["period_start"]),
			Amount:       d1Int(row["amount"]),
			Status:       d1Str(row["status"]),
			ProviderRef:  d1Str(row["provider_ref"]),
			ChargedAt:    d1Int(row["charged_at"]),
		})
	}
	return out, nil
}

// D1 returns JSON numbers as float64 and NULL as nil.
func d1Int(v any) int64 {
	if f, ok := v.(float64); ok {
		return int64(f)
	}
	return 0
}

func d1Str(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}

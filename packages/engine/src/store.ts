import type { Line } from "./engine.ts";

// The engine's durable state, TS twin of the Go `store` package. Same schema and
// the same atomic UPDATE...RETURNING claim as the SQLite/D1 backends (D1 is
// SQLite-dialect and serializes writes, so the claim is race-free).

export type Subscription = {
  id: string;
  customer: string; // charge token: "customer" or "customer:paymentMethod"
  currency: string;
  lines: Line[]; // billing template (serialized to JSON in the DB)
  intervalSeconds: number;
  nextDueAt: number; // unix seconds
  status?: string; // active | canceled
};

export type Claimed = {
  subscription: string;
  periodStart: number;
  customer: string;
  currency: string;
  /** the billing template as stored (raw JSON) — the scheduler owns its shape and
   * parses it there, so a corrupt template is a per-subscription fault (lease
   * left, others still billed), never a store fault that stops the tick. */
  lines: string;
  intervalSeconds: number;
  attempts: number; // failed charges so far this period (dunning)
};

export type ChargeRecord = { amount: number; status: string; providerRef?: string };

export type LedgerEntry = {
  subscription: string;
  periodStart: number;
  amount: number;
  status: string;
  providerRef?: string;
  chargedAt: number;
};

export interface Store {
  upsert(sub: Subscription): Promise<void>;
  claimDue(now: number, leaseSeconds: number, owner: string): Promise<Claimed | null>;
  /** Records the period's resolved charge, advances to nextDueAt, resets attempts,
   * sets the subscription status (active | past_due), and clears the lease. */
  complete(subscription: string, periodStart: number, charge: ChargeRecord, nextDueAt: number, chargedAt: number, status: string): Promise<void>;
  /** Dunning: parks the subscription (via its lease) until retryAt and sets the
   * attempts counter, leaving next_due_at fixed so the idempotency key and ledger
   * period don't drift. Writes no ledger row — the period isn't resolved yet. */
  reschedule(subscription: string, retryAt: number, attempts: number): Promise<void>;
  release(subscription: string): Promise<void>;
  ledger(subscription: string): Promise<LedgerEntry[]>;
}

// D1Like is the minimal slice of the Cloudflare D1 binding we use — structural, so
// @monetakit/engine needs no @cloudflare/workers-types dependency. `env.DB` fits.
export interface D1Like {
  prepare(sql: string): { bind(...values: unknown[]): { all(): Promise<{ results: any[] }> } };
}

export const D1_SCHEMA: string[] = [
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
];

/** migrate creates the schema (idempotent). Run once, or on the Worker's first request. */
export async function migrate(db: D1Like): Promise<void> {
  for (const stmt of D1_SCHEMA) await db.prepare(stmt).bind().all();
}

/** d1Store is a Store over the D1 binding. Every op is a single statement; complete
 * is two idempotent statements (D1 has no interactive transactions), safe because
 * charging is gateway-idempotent and the ledger key is unique. */
export function d1Store(db: D1Like): Store {
  const q = (sql: string, ...params: unknown[]) => db.prepare(sql).bind(...params).all();

  return {
    async upsert(sub) {
      await q(
        `INSERT INTO subscriptions (id, customer, currency, lines, interval_seconds, next_due_at, status)
         VALUES (?, ?, ?, ?, ?, ?, ?)
         ON CONFLICT (id) DO UPDATE SET
           customer=excluded.customer, currency=excluded.currency, lines=excluded.lines,
           interval_seconds=excluded.interval_seconds, next_due_at=excluded.next_due_at, status=excluded.status`,
        sub.id, sub.customer, sub.currency, JSON.stringify(sub.lines), sub.intervalSeconds, sub.nextDueAt, sub.status ?? "active",
      );
    },

    async claimDue(now, leaseSeconds, owner) {
      const { results } = await q(
        `UPDATE subscriptions SET lease_owner = ?, lease_until = ?
          WHERE id = (SELECT id FROM subscriptions
                       WHERE status = 'active' AND next_due_at <= ?
                         AND (lease_until IS NULL OR lease_until < ?)
                       ORDER BY next_due_at LIMIT 1)
         RETURNING id, customer, currency, lines, interval_seconds, next_due_at, attempts`,
        owner, now + leaseSeconds, now, now,
      );
      if (!results.length) return null;
      const r = results[0];
      return {
        subscription: r.id,
        customer: r.customer,
        currency: r.currency,
        lines: r.lines,
        intervalSeconds: Number(r.interval_seconds),
        periodStart: Number(r.next_due_at),
        attempts: Number(r.attempts),
      };
    },

    async complete(sub, periodStart, ch, nextDueAt, chargedAt, status) {
      await q(
        `INSERT INTO ledger (subscription, period_start, amount, status, provider_ref, charged_at)
         VALUES (?, ?, ?, ?, ?, ?)
         ON CONFLICT (subscription, period_start) DO NOTHING`,
        sub, periodStart, ch.amount, ch.status, ch.providerRef ?? null, chargedAt,
      );
      await q(`UPDATE subscriptions SET next_due_at = ?, attempts = 0, status = ?, lease_owner = NULL, lease_until = NULL WHERE id = ?`, nextDueAt, status, sub);
    },

    async reschedule(sub, retryAt, attempts) {
      // Park via the lease — next_due_at (the billing period) stays fixed so the
      // idempotency key + ledger period don't drift across dunning attempts.
      await q(`UPDATE subscriptions SET lease_until = ?, attempts = ? WHERE id = ?`, retryAt, attempts, sub);
    },

    async release(sub) {
      await q(`UPDATE subscriptions SET lease_owner = NULL, lease_until = NULL WHERE id = ?`, sub);
    },

    async ledger(sub) {
      const { results } = await q(
        `SELECT subscription, period_start, amount, status, provider_ref, charged_at
           FROM ledger WHERE subscription = ? ORDER BY period_start`,
        sub,
      );
      return results.map((r) => ({
        subscription: r.subscription,
        periodStart: Number(r.period_start),
        amount: Number(r.amount),
        status: r.status,
        providerRef: r.provider_ref ?? undefined,
        chargedAt: Number(r.charged_at),
      }));
    },
  };
}

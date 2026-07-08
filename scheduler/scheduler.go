// Package scheduler is the self-managed engine's driver: it claims due
// subscriptions from the store, runs each period through the engine (rate +
// charge), and records the outcome — tying rating, billable-qty, the charge
// executor, the period processor, and the durable store into one running loop.
package scheduler

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/monetakit/monetakit/engine"
	"github.com/monetakit/monetakit/store"
)

// Options configure a tick.
type Options struct {
	LeaseSeconds int64  // how long a claim is held (backoff for a transient system error)
	Worker       string // identifies this worker in leases
	MaxPerTick   int    // cap on periods processed per tick — bounds catch-up so a
	// stale due date can't charge unboundedly in one tick; the rest catch up next tick.

	// RetrySchedule is the dunning backoff: seconds to wait after each failed
	// charge before retrying. len is the number of retries — after the last one a
	// still-failing subscription is marked past_due. Default: 1d, 3d, 5d.
	RetrySchedule []int64

	// Notify, if set, is called after each period resolves — the hook to email or
	// downgrade on "past_due", thank a customer on "recovered", etc. It runs
	// synchronously in the tick after the durable state change, so keep it quick
	// (fan out to a queue/goroutine for slow work). A panicking hook is recovered
	// and reported in Tick's error, never crashing the tick — the period has
	// already resolved durably.
	Notify func(Event)
}

// Event is a billing/dunning lifecycle notification emitted by a tick.
type Event struct {
	// Type is one of:
	//   charged   — first-attempt success
	//   recovered — success after one or more failed attempts (dunning recovery)
	//   failed    — a declined attempt that will be retried
	//   past_due  — dunning exhausted; the subscription is now frozen
	//   skipped   — zero total, no charge attempted
	Type         string `json:"type"`
	Subscription string `json:"subscription"`
	PeriodStart  int64  `json:"periodStart"`
	Attempt      int64  `json:"attempt"`
	Amount       int64  `json:"amount"`
	Currency     string `json:"currency"`
	ProviderRef  string `json:"providerRef,omitempty"`
}

// DefaultRetrySchedule retries a declined charge after 1, 3, then 5 days (4 total
// attempts) before giving up — a gentle dunning cadence for saved-card failures.
var DefaultRetrySchedule = []int64{86400, 259200, 432000}

func (o Options) withDefaults() Options {
	if o.LeaseSeconds <= 0 {
		o.LeaseSeconds = 300
	}
	if o.Worker == "" {
		o.Worker = "planfiled" // the default deliberately names the runtime (the TS
		// engine defaults to "monetakit-worker") so a lease's owner shows which one
		// claimed it; the claim itself keys on lease_until, never the owner string.
	}
	if o.MaxPerTick <= 0 {
		o.MaxPerTick = 1000
	}
	if o.RetrySchedule == nil {
		o.RetrySchedule = DefaultRetrySchedule
	}
	return o
}

// Tick processes every currently-due subscription once and returns how many it
// attempted. A daemon calls Tick on a timer with now = time.Now().Unix().
//
// A per-subscription failure (bad template, gateway/transport error) leaves the
// claim's lease in place, so that subscription is excluded from this tick and
// retried only after the lease expires (backoff) — it never blocks the others.
// The joined error reports what failed. A store error stops the tick.
func Tick(st store.Store, gw engine.Gateway, now int64, opt Options) (int, error) {
	opt = opt.withDefaults()
	var errs []error
	attempted := 0
	for attempted < opt.MaxPerTick {
		did, err := runOne(st, gw, now, opt)
		if err != nil {
			errs = append(errs, err)
		}
		if !did {
			break
		}
		attempted++
	}
	return attempted, errors.Join(errs...)
}

func runOne(st store.Store, gw engine.Gateway, now int64, opt Options) (attempted bool, err error) {
	c, ok, err := st.ClaimDue(now, opt.LeaseSeconds, opt.Worker)
	if err != nil {
		return false, err // store error — stop the tick
	}
	if !ok {
		return false, nil // nothing due (and unleased)
	}

	var lines []engine.Line
	if err := json.Unmarshal(c.Lines, &lines); err != nil {
		// bad template: leave the lease so it's excluded until fixed/retried.
		return true, fmt.Errorf("scheduler: %s bad lines: %w", c.Subscription, err)
	}

	res, perr := engine.ProcessPeriod(gw, engine.Period{
		Subscription: c.Subscription,
		PeriodStart:  c.PeriodStart,
		Attempt:      c.Attempts, // fresh idempotency key per dunning attempt
		Customer:     c.Customer,
		Currency:     c.Currency,
		Lines:        lines,
	})
	if perr != nil {
		// transport/rating error (not a decline): leave the lease → retried after
		// it expires. This is a system fault, not a customer payment failure.
		return true, fmt.Errorf("scheduler: %s process: %w", c.Subscription, perr)
	}

	ch := store.Charge{Amount: res.Amount, Status: outcome(res), ProviderRef: res.Charge.ProviderRef}
	ev := Event{Subscription: c.Subscription, PeriodStart: c.PeriodStart, Attempt: c.Attempts, Amount: res.Amount, Currency: c.Currency, ProviderRef: ch.ProviderRef}

	// A decline (not skipped, not succeeded) enters dunning: retry with backoff,
	// then give up (past_due) after the schedule is exhausted. Everything else
	// resolves the period now and advances to the next.
	if ch.Status == "failed" {
		if int(c.Attempts) < len(opt.RetrySchedule) {
			retryAt := now + opt.RetrySchedule[c.Attempts]
			if err := st.Reschedule(c.Subscription, retryAt, c.Attempts+1); err != nil {
				return true, fmt.Errorf("scheduler: %s reschedule: %w", c.Subscription, err)
			}
			ev.Type = "failed"
			return true, emit(opt, ev)
		}
		// exhausted: record the final failure and freeze the subscription.
		next := c.PeriodStart + c.IntervalSeconds
		if err := st.Complete(c.Subscription, c.PeriodStart, ch, next, now, "past_due"); err != nil {
			return true, fmt.Errorf("scheduler: %s complete: %w", c.Subscription, err)
		}
		ev.Type = "past_due"
		return true, emit(opt, ev)
	}

	// Succeeded or skipped: resolve and advance to the next period.
	next := c.PeriodStart + c.IntervalSeconds
	if err := st.Complete(c.Subscription, c.PeriodStart, ch, next, now, "active"); err != nil {
		return true, fmt.Errorf("scheduler: %s complete: %w", c.Subscription, err)
	}
	switch {
	case res.Skipped:
		ev.Type = "skipped"
	case c.Attempts > 0:
		ev.Type = "recovered" // succeeded after prior failed attempts
	default:
		ev.Type = "charged"
	}
	return true, emit(opt, ev)
}

// emit runs the Notify hook after a resolution. A panicking hook is recovered and
// returned (the period has already resolved durably), so a buggy notification can
// never crash the tick or the daemon — matching the TS engine, which logs a
// thrown notify to TickResult.errors.
func emit(opt Options, ev Event) (err error) {
	if opt.Notify == nil {
		return nil
	}
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("scheduler: %s notify %s: %v", ev.Subscription, ev.Type, r)
		}
	}()
	opt.Notify(ev)
	return nil
}

func outcome(res engine.Result) string {
	if res.Skipped {
		return "skipped"
	}
	if res.Charge.Status != "" {
		return res.Charge.Status
	}
	return "unknown"
}

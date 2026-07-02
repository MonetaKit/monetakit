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
	LeaseSeconds int64  // how long a claim is held (also the retry backoff on failure)
	Worker       string // identifies this worker in leases
	MaxPerTick   int    // cap on periods processed per tick — bounds catch-up so a
	// stale due date can't charge unboundedly in one tick; the rest catch up next tick.
}

func (o Options) withDefaults() Options {
	if o.LeaseSeconds <= 0 {
		o.LeaseSeconds = 300
	}
	if o.Worker == "" {
		o.Worker = "planfiled"
	}
	if o.MaxPerTick <= 0 {
		o.MaxPerTick = 1000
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
		Customer:     c.Customer,
		Currency:     c.Currency,
		Lines:        lines,
	})
	if perr != nil {
		// transport/rating error: leave the lease → retried after it expires.
		return true, fmt.Errorf("scheduler: %s process: %w", c.Subscription, perr)
	}

	// Record the outcome and advance to the next period. A decline is recorded
	// (status "failed") and the subscription still advances; dunning over failed
	// ledger entries is a separate concern.
	next := c.PeriodStart + c.IntervalSeconds
	if err := st.Complete(c.Subscription, c.PeriodStart, store.Charge{
		Amount:      res.Amount,
		Status:      outcome(res),
		ProviderRef: res.Charge.ProviderRef,
	}, next, now); err != nil {
		return true, fmt.Errorf("scheduler: %s complete: %w", c.Subscription, err)
	}
	return true, nil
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

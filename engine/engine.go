// Package engine is the core of the self-managed recurring engine (planfiled):
// it processes one subscription period end to end — aggregate usage, rate each
// line, and collect the total from the gateway with a period-scoped idempotency
// key. Pure orchestration over the rater and a gateway; the scheduler drives it.
package engine

import (
	"fmt"

	"github.com/monetakit/monetakit/adapterkit"
	"github.com/monetakit/monetakit/planfile"
	"github.com/monetakit/monetakit/rating"
)

// Gateway is the one capability the engine needs to collect money: charging a
// saved payment method off-session. adapterkit.PaymentProvider satisfies it.
type Gateway interface {
	Charge(token string, amount adapterkit.Money, opts adapterkit.ChargeOpts) (adapterkit.ChargeResult, error)
}

// Line is one billable item in a subscription period. A metered line rates its
// aggregated Usage; otherwise it rates the licensed Quantity (e.g. seats).
type Line struct {
	Key      string                // logical price key, for the record
	Price    planfile.PriceVersion // the price to rate
	Metered  bool                  // rate via Usage (true) or Quantity (false)
	Quantity int64                 // licensed quantity (when !Metered)
	Usage    []rating.UsagePoint   // metered events (when Metered)
	Formula  string                // aggregation formula for Usage (sum|count|last)
}

// Period is a subscription's charge for one billing period.
type Period struct {
	Subscription string // subscription id — the idempotency + record basis
	PeriodStart  int64  // unix seconds
	Attempt      int64  // dunning attempt (0-based) — part of the idempotency key
	Customer     string // charge token: "customer" or "customer:paymentMethod"
	Currency     string
	Lines        []Line
}

// LineResult is one line's rated breakdown.
type LineResult struct {
	Key    string        `json:"key"`
	Amount int64         `json:"amount"`
	Charge rating.Charge `json:"charge"`
}

// Result records what the processor did for a period.
type Result struct {
	Amount  int64                   `json:"amount"` // total, smallest currency unit
	Lines   []LineResult            `json:"lines"`
	Charge  adapterkit.ChargeResult `json:"charge,omitempty"`
	Skipped bool                    `json:"skipped,omitempty"` // total was 0 → no charge attempted
}

// ProcessPeriod rates every line, then charges the total off-session with an
// idempotency key of "<subscription>:<periodStart>:<attempt>" — so re-processing
// the same attempt never double-charges, while a dunning retry (a new attempt) is
// a fresh charge rather than the gateway's cached decline. A zero total (e.g. all
// usage within the included quota) skips the charge. A gateway decline is reported
// in Result.Charge, not returned as an error — the caller (dunning) decides.
func ProcessPeriod(gw Gateway, p Period) (Result, error) {
	var res Result
	for _, ln := range p.Lines {
		var (
			c   rating.Charge
			err error
		)
		if ln.Metered {
			c, err = rating.RateUsage(ln.Price, ln.Usage, ln.Formula)
		} else {
			c, err = rating.RatePrice(ln.Price, ln.Quantity)
		}
		if err != nil {
			return res, fmt.Errorf("engine: rate %s: %w", ln.Key, err)
		}
		res.Amount += c.Amount
		res.Lines = append(res.Lines, LineResult{Key: ln.Key, Amount: c.Amount, Charge: c})
	}

	if res.Amount == 0 {
		res.Skipped = true
		return res, nil
	}

	cr, err := gw.Charge(p.Customer,
		adapterkit.Money{Amount: int(res.Amount), Currency: p.Currency},
		adapterkit.ChargeOpts{
			IdempotencyKey: fmt.Sprintf("%s:%d:%d", p.Subscription, p.PeriodStart, p.Attempt),
			Description:    fmt.Sprintf("%s period %d", p.Subscription, p.PeriodStart),
		})
	if err != nil {
		return res, err
	}
	res.Charge = cr
	return res, nil
}

package rating

import (
	"fmt"

	"github.com/monetakit/monetakit/planfile"
)

// UsagePoint is one metered event: a quantity at a time (unix seconds). It's the
// minimal shape the rater needs — callers map their own usage records onto it.
type UsagePoint struct {
	Quantity int64
	At       int64
}

// Aggregate reduces a period's raw usage events to a single quantity per the
// meter's aggregation formula (matching Stripe's billing meters):
//
//	sum   — total of the event quantities (the default)
//	count — number of events
//	last  — quantity of the most recent event (by timestamp; ties: later in slice)
//
// The result is the quantity to rate. Included quota is NOT subtracted here — an
// entitlement's `included` compiles to a free first tier on the overage price, so
// RatePrice applies it. Feed the full aggregated usage in.
func Aggregate(points []UsagePoint, formula string) (int64, error) {
	switch formula {
	case "sum", "":
		var s int64
		for _, p := range points {
			s += p.Quantity
		}
		return s, nil
	case "count":
		return int64(len(points)), nil
	case "last":
		if len(points) == 0 {
			return 0, nil
		}
		last := points[0]
		for _, p := range points[1:] {
			if p.At >= last.At {
				last = p
			}
		}
		return last.Quantity, nil
	default:
		return 0, fmt.Errorf("rating: unknown aggregation %q", formula)
	}
}

// Billable returns the units beyond an included quota: max(0, aggregated -
// included). Overage prices already encode `included` as a free tier, so this is
// for callers that rate a plain metered price or want the overage count directly.
func Billable(aggregated, included int64) int64 {
	if aggregated <= included {
		return 0
	}
	return aggregated - included
}

// RateUsage aggregates a period's usage and rates it against the price — the full
// metered path: raw events -> quantity -> amount.
func RateUsage(v planfile.PriceVersion, points []UsagePoint, formula string) (Charge, error) {
	q, err := Aggregate(points, formula)
	if err != nil {
		return Charge{}, err
	}
	return RatePrice(v, q)
}

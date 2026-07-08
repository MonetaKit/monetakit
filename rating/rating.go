// Package rating is MonetaKit's self-managed rater: given a price version and a
// quantity (licensed count or aggregated metered usage for a period), it computes
// the amount to charge — per-unit, graduated tiers, volume tiers, fractional
// unit_amount_decimal, and per-tier flat amounts. Pure and PSP-agnostic; the
// self-managed recurring engine (planfiled) calls it once per subscription period,
// so we can run subscriptions on a pure gateway instead of Stripe Billing.
//
// Amounts are in the currency's smallest unit. Decimal math uses math/big.Rat so
// fractional per-unit prices don't accumulate float error; the final amount is
// rounded half-up to the smallest unit (matching Stripe's invoice rounding).
package rating

import (
	"fmt"
	"math/big"
	"regexp"

	"github.com/monetakit/monetakit/planfile"
)

// decimalRe is the canonical amount_decimal grammar (Stripe unit_amount_decimal
// form: optional sign, digits, optional fraction). big.Rat.SetString would also
// accept exponent and rational forms ("1e3", "1/3"); we reject those so the Go and
// TS raters agree on exactly which strings are valid money.
var decimalRe = regexp.MustCompile(`^-?\d+(\.\d+)?$`)

// parseDecimal parses a strict decimal string into an exact rational.
func parseDecimal(s string) (*big.Rat, error) {
	if !decimalRe.MatchString(s) {
		return nil, fmt.Errorf("rating: bad amount_decimal %q", s)
	}
	r, ok := new(big.Rat).SetString(s)
	if !ok {
		return nil, fmt.Errorf("rating: bad amount_decimal %q", s)
	}
	return r, nil
}

// Line is one component of a rated charge (a tier band, or the single per-unit line).
type Line struct {
	Description string `json:"description"`
	Quantity    int64  `json:"quantity"`
	Amount      int64  `json:"amount"` // smallest currency unit
}

// Charge is the rated result: the total plus a per-line breakdown.
type Charge struct {
	Amount int64  `json:"amount"`
	Lines  []Line `json:"lines"`
}

// RatePrice computes the charge for `quantity` units of a price version. quantity
// is the licensed count (e.g. seats) or the aggregated metered usage for a period.
func RatePrice(v planfile.PriceVersion, quantity int64) (Charge, error) {
	if quantity < 0 {
		return Charge{}, fmt.Errorf("rating: negative quantity %d", quantity)
	}
	if len(v.Tiers) == 0 {
		return ratePerUnit(v, quantity)
	}
	switch v.TiersMode {
	case "graduated":
		return rateGraduated(v.Tiers, quantity)
	case "volume":
		return rateVolume(v.Tiers, quantity)
	default:
		return Charge{}, fmt.Errorf("rating: unknown tiers_mode %q", v.TiersMode)
	}
}

func ratePerUnit(v planfile.PriceVersion, q int64) (Charge, error) {
	var total int64
	if v.AmountDecimal != "" {
		unit, err := parseDecimal(v.AmountDecimal)
		if err != nil {
			return Charge{}, err
		}
		total = roundRat(new(big.Rat).Mul(unit, big.NewRat(q, 1)))
	} else {
		total = int64(v.Amount) * q
	}
	return Charge{Amount: total, Lines: []Line{{Description: "per unit", Quantity: q, Amount: total}}}, nil
}

// rateGraduated: each tier's rate applies to the units that fall within its band.
func rateGraduated(tiers []planfile.PriceTier, q int64) (Charge, error) {
	var lines []Line
	total := new(big.Rat)
	lower, remaining := int64(0), q
	for i, t := range tiers {
		up, inf, err := tierBound(t)
		if err != nil {
			return Charge{}, err
		}
		band := remaining
		if !inf {
			if cap := up - lower; cap < band {
				band = cap
			}
		}
		if band < 0 {
			band = 0
		}
		if band > 0 {
			sub, err := tierSubtotal(t, band)
			if err != nil {
				return Charge{}, err
			}
			total.Add(total, sub)
			lines = append(lines, Line{Description: fmt.Sprintf("tier %d", i+1), Quantity: band, Amount: roundRat(sub)})
			remaining -= band
		}
		lower = up
		if inf || remaining <= 0 {
			break
		}
	}
	return Charge{Amount: roundRat(total), Lines: lines}, nil
}

// rateVolume: the whole quantity is charged at the single tier it falls into.
func rateVolume(tiers []planfile.PriceTier, q int64) (Charge, error) {
	for i, t := range tiers {
		up, inf, err := tierBound(t)
		if err != nil {
			return Charge{}, err
		}
		if inf || q <= up {
			sub, err := tierSubtotal(t, q)
			if err != nil {
				return Charge{}, err
			}
			amt := roundRat(sub)
			return Charge{Amount: amt, Lines: []Line{{Description: fmt.Sprintf("tier %d", i+1), Quantity: q, Amount: amt}}}, nil
		}
	}
	return Charge{}, fmt.Errorf("rating: quantity %d exceeds all volume tiers", q)
}

// tierSubtotal = units * unit_amount_decimal + flat_amount (exact, as a big.Rat).
func tierSubtotal(t planfile.PriceTier, units int64) (*big.Rat, error) {
	sub := new(big.Rat)
	if t.AmountDecimal != "" {
		unit, err := parseDecimal(t.AmountDecimal)
		if err != nil {
			return nil, err
		}
		sub.Mul(unit, big.NewRat(units, 1))
	}
	if t.FlatAmount != 0 {
		sub.Add(sub, big.NewRat(int64(t.FlatAmount), 1))
	}
	return sub, nil
}

// tierBound resolves a tier's UpTo (an int cap, or "inf"). JSON unmarshals numbers
// to float64; Go literals may be int/int64.
func tierBound(t planfile.PriceTier) (upTo int64, inf bool, err error) {
	switch u := t.UpTo.(type) {
	case string:
		if u == "inf" {
			return 0, true, nil
		}
		return 0, false, fmt.Errorf("rating: non-inf string upTo %q", u)
	case float64:
		return int64(u), false, nil
	case int:
		return int64(u), false, nil
	case int64:
		return u, false, nil
	case nil:
		return 0, true, nil
	default:
		return 0, false, fmt.Errorf("rating: unsupported upTo type %T", t.UpTo)
	}
}

// roundRat rounds a non-negative rate half-up to the smallest currency unit.
func roundRat(r *big.Rat) int64 {
	half := new(big.Rat).Add(r, big.NewRat(1, 2))
	return new(big.Int).Quo(half.Num(), half.Denom()).Int64()
}

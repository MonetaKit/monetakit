package rating

import (
	"testing"

	"github.com/monetakit/monetakit/planfile"
)

func TestAggregate(t *testing.T) {
	pts := []UsagePoint{{Quantity: 10, At: 100}, {Quantity: 20, At: 300}, {Quantity: 5, At: 200}}

	if s, _ := Aggregate(pts, "sum"); s != 35 {
		t.Errorf("sum: got %d, want 35", s)
	}
	if s, _ := Aggregate(pts, ""); s != 35 {
		t.Errorf("default formula should be sum: got %d", s)
	}
	if c, _ := Aggregate(pts, "count"); c != 3 {
		t.Errorf("count: got %d, want 3", c)
	}
	// last = most recent by timestamp (At=300 -> quantity 20)
	if l, _ := Aggregate(pts, "last"); l != 20 {
		t.Errorf("last: got %d, want 20", l)
	}
	if l, _ := Aggregate(nil, "last"); l != 0 {
		t.Errorf("last of empty: got %d, want 0", l)
	}
	if _, err := Aggregate(pts, "median"); err == nil {
		t.Error("unknown aggregation should error")
	}
}

func TestBillable(t *testing.T) {
	if b := Billable(100, 30); b != 70 {
		t.Errorf("100-30: got %d, want 70", b)
	}
	if b := Billable(20, 30); b != 0 {
		t.Errorf("under included: got %d, want 0", b)
	}
}

// End-to-end metered path: usage -> aggregate -> rate, with `included` applied via
// the overage price's free first tier (as overageTiers compiles it).
func TestRateUsage_includedFreeTier(t *testing.T) {
	// included = 5 (free), then 800 per extra unit — the shape overageTiers builds.
	v := planfile.PriceVersion{
		TiersMode: "graduated",
		Tiers: []planfile.PriceTier{
			{UpTo: 5, AmountDecimal: "0"},
			{UpTo: "inf", AmountDecimal: "800"},
		},
	}
	// 3 + 4 = 7 units of usage -> 2 billable over the included 5 -> 2 * 800 = 1600
	c, err := RateUsage(v, []UsagePoint{{Quantity: 3, At: 1}, {Quantity: 4, At: 2}}, "sum")
	if err != nil || c.Amount != 1600 {
		t.Fatalf("metered overage: got %d (%v), want 1600", c.Amount, err)
	}
	// under the included quota -> free
	c, _ = RateUsage(v, []UsagePoint{{Quantity: 4, At: 1}}, "sum")
	if c.Amount != 0 {
		t.Errorf("within included: got %d, want 0", c.Amount)
	}
}

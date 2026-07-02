package rating

import (
	"testing"

	"github.com/monetakit/monetakit/planfile"
)

func pv(v planfile.PriceVersion) planfile.PriceVersion { return v }

func TestRatePerUnit(t *testing.T) {
	c, err := RatePrice(pv(planfile.PriceVersion{Amount: 2000}), 3)
	if err != nil || c.Amount != 6000 {
		t.Fatalf("2000*3: got %d (%v), want 6000", c.Amount, err)
	}
	// fractional per-unit: 0.4 cents * 1000 = 400
	c, _ = RatePrice(pv(planfile.PriceVersion{AmountDecimal: "0.4"}), 1000)
	if c.Amount != 400 {
		t.Errorf("0.4 * 1000: got %d, want 400", c.Amount)
	}
	// rounding half-up: 0.5 * 3 = 1.5 -> 2
	c, _ = RatePrice(pv(planfile.PriceVersion{AmountDecimal: "0.5"}), 3)
	if c.Amount != 2 {
		t.Errorf("0.5 * 3: got %d, want 2 (half-up)", c.Amount)
	}
	// zero quantity -> 0
	if c, _ = RatePrice(pv(planfile.PriceVersion{Amount: 2000}), 0); c.Amount != 0 {
		t.Errorf("zero quantity: got %d, want 0", c.Amount)
	}
	// negative quantity -> error
	if _, err := RatePrice(pv(planfile.PriceVersion{Amount: 2000}), -1); err == nil {
		t.Error("negative quantity should error")
	}
}

// tiers: first 10 units @ 100, then @ 50 (Stripe's canonical graduated example)
func tiers() []planfile.PriceTier {
	return []planfile.PriceTier{
		{UpTo: 10, AmountDecimal: "100"},
		{UpTo: "inf", AmountDecimal: "50"},
	}
}

func TestRateGraduated(t *testing.T) {
	cases := []struct {
		q    int64
		want int64
	}{
		{5, 500},   // all in tier 1: 5*100
		{10, 1000}, // exact boundary: 10*100
		{15, 1250}, // 10*100 + 5*50
		{0, 0},     // nothing
	}
	for _, tc := range cases {
		c, err := RatePrice(pv(planfile.PriceVersion{Tiers: tiers(), TiersMode: "graduated"}), tc.q)
		if err != nil || c.Amount != tc.want {
			t.Errorf("graduated q=%d: got %d (%v), want %d", tc.q, c.Amount, err, tc.want)
		}
	}
	// graduated with a per-tier flat amount: 5*100 + 500 flat
	flat := []planfile.PriceTier{{UpTo: 10, AmountDecimal: "100", FlatAmount: 500}, {UpTo: "inf", AmountDecimal: "50"}}
	c, _ := RatePrice(pv(planfile.PriceVersion{Tiers: flat, TiersMode: "graduated"}), 5)
	if c.Amount != 1000 {
		t.Errorf("graduated+flat q=5: got %d, want 1000", c.Amount)
	}
}

func TestRateVolume(t *testing.T) {
	cases := []struct {
		q    int64
		want int64
	}{
		{5, 500},   // tier 1 (<=10): 5*100
		{10, 1000}, // tier 1 boundary: 10*100
		{15, 750},  // tier 2 (inf): all 15 * 50
	}
	for _, tc := range cases {
		c, err := RatePrice(pv(planfile.PriceVersion{Tiers: tiers(), TiersMode: "volume"}), tc.q)
		if err != nil || c.Amount != tc.want {
			t.Errorf("volume q=%d: got %d (%v), want %d", tc.q, c.Amount, err, tc.want)
		}
	}
}

func TestRateErrors(t *testing.T) {
	if _, err := RatePrice(pv(planfile.PriceVersion{Tiers: tiers(), TiersMode: "bogus"}), 5); err == nil {
		t.Error("unknown tiers_mode should error")
	}
	// volume with no inf tier and quantity over the cap
	capped := []planfile.PriceTier{{UpTo: 10, AmountDecimal: "100"}}
	if _, err := RatePrice(pv(planfile.PriceVersion{Tiers: capped, TiersMode: "volume"}), 20); err == nil {
		t.Error("volume over all tiers should error")
	}
}

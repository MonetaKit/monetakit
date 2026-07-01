package planfile

import (
	"os"
	"path/filepath"
	"testing"
)

const meteredPlanfile = `
feature "api" {
  type        = "meter"
  aggregation = "sum"
  unit        = "call"
}

product "metered" {
  name = "Metered"

  price "per_unit" {
    currency       = "usd"
    amount_decimal = "0.1"
    recurring      = { interval = "month", usage_type = "metered", meter = "api" }
  }

  price "tiered" {
    currency   = "usd"
    recurring  = { interval = "month", usage_type = "metered", meter = "api" }
    tiers_mode = "graduated"
    tiers = [
      { up_to = 1000, amount_decimal = "0" },
      { up_to = "inf", amount_decimal = "0.2" },
    ]
  }
}

routing { usd = "stripe" }
provider "stripe" { mode = "test" }
`

func TestCompile_metered(t *testing.T) {
	p := filepath.Join(t.TempDir(), "Planfile")
	if err := os.WriteFile(p, []byte(meteredPlanfile), 0o644); err != nil {
		t.Fatal(err)
	}
	ir, err := Compile([]string{p})
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateIR(ir); err != nil {
		t.Fatalf("metered IR not schema-valid: %v", err)
	}

	prod := ir.Products["metered"]
	pu := prod.Prices["per_unit"]
	if pu.Recurring == nil || pu.Recurring.UsageType != "metered" || pu.Recurring.Meter != "api" {
		t.Errorf("per_unit metered recurring wrong: %+v", pu.Recurring)
	}
	if pu.Versions[0].AmountDecimal != "0.1" {
		t.Errorf("per_unit amount_decimal: got %q", pu.Versions[0].AmountDecimal)
	}

	tv := prod.Prices["tiered"].Versions[0]
	if tv.TiersMode != "graduated" || len(tv.Tiers) != 2 {
		t.Fatalf("tiers: mode=%q tiers=%+v", tv.TiersMode, tv.Tiers)
	}
	if tv.Tiers[0].UpTo != 1000 || tv.Tiers[1].UpTo != "inf" {
		t.Errorf("tier upTo: got %v / %v", tv.Tiers[0].UpTo, tv.Tiers[1].UpTo)
	}

	// Round-trip: decompile -> recompile must preserve metered content (hashes stable).
	hcl, err := Decompile(ir)
	if err != nil {
		t.Fatal(err)
	}
	p2 := filepath.Join(t.TempDir(), "Planfile")
	if err := os.WriteFile(p2, []byte(hcl), 0o644); err != nil {
		t.Fatal(err)
	}
	ir2, err := Compile([]string{p2})
	if err != nil {
		t.Fatalf("recompiling decompiled metered HCL failed: %v\n%s", err, hcl)
	}
	if h1, h2 := ir.Products["metered"].Hash, ir2.Products["metered"].Hash; h1 != h2 {
		t.Errorf("metered product hash not stable across round-trip: %s vs %s", h1, h2)
	}
}

// TestMeterAggregation: aggregation is aligned to Stripe's meter formula (sum|count|last).
func TestMeterAggregation(t *testing.T) {
	mk := func(agg string) string {
		return `
feature "m" {
  type        = "meter"
  aggregation = "` + agg + `"
  unit        = "call"
}
product "p" {
  price "x" {
    amount   = 100
    currency = "usd"
  }
}
routing { usd = "stripe" }
provider "stripe" { mode = "test" }`
	}
	p := filepath.Join(t.TempDir(), "count")
	if err := os.WriteFile(p, []byte(mk("count")), 0o644); err != nil {
		t.Fatal(err)
	}
	ir, err := Compile([]string{p})
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateIR(ir); err != nil {
		t.Errorf("count must be valid (Stripe meter formula): %v", err)
	}

	p2 := filepath.Join(t.TempDir(), "max")
	if err := os.WriteFile(p2, []byte(mk("max")), 0o644); err != nil {
		t.Fatal(err)
	}
	ir2, _ := Compile([]string{p2})
	if err := ValidateIR(ir2); err == nil {
		t.Error("max must be rejected — aligned to sum|count|last")
	}
}

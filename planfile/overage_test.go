package planfile

import "testing"

const overagePlanfile = `
feature "calls" {
  type        = "meter"
  aggregation = "sum"
  unit        = "call"
}

feature "seats" {
  type = "seat"
}

product "pro" {
  name = "Pro"
  entitlements = {
    seats = { included = 5, overage = 800 }  # seat overage: NOT sunk (licensed, not metered)
    calls = {
      included = 1000
      overage  = { tiers = [
        { up_to = 9000, amount = 2 },
        { up_to = "inf", amount = 1 },
      ] }
    }
  }
  price "monthly" {
    amount    = 2000
    currency  = "usd"
    recurring = { interval = "month" }
  }
}

product "flat" {
  name = "Flat overage"
  entitlements = {
    calls = { included = 100, overage = 5 }  # flat per-unit overage
  }
  price "monthly" {
    amount    = 500
    currency  = "usd"
    recurring = { interval = "month" }
  }
}

routing { usd = "stripe" }
provider "stripe" { mode = "test" }
`

func TestOverageSink(t *testing.T) {
	p := writeTemp(t, overagePlanfile)
	ir, err := Compile([]string{p})
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateIR(ir); err != nil {
		t.Fatalf("overage IR not schema-valid: %v", err)
	}

	// seat overage must NOT generate a metered price.
	if _, ok := ir.Products["pro"].Prices["seats-overage-usd"]; ok {
		t.Error("seat overage should not be sunk into a metered price")
	}

	// tiered overage: included=1000 free, then overage tiers offset by included.
	op := ir.Products["pro"].Prices["calls-overage-usd"]
	if op.Recurring == nil || op.Recurring.UsageType != "metered" || op.Recurring.Meter != "calls" {
		t.Fatalf("overage price recurring wrong: %+v", op.Recurring)
	}
	tiers := op.Versions[0].Tiers
	if len(tiers) != 3 {
		t.Fatalf("want 3 tiers, got %+v", tiers)
	}
	if tiers[0].UpTo != 1000 || tiers[0].AmountDecimal != "0" {
		t.Errorf("free tier: %+v", tiers[0])
	}
	if tiers[1].UpTo != 10000 || tiers[1].AmountDecimal != "2" { // 1000 included + 9000 overage
		t.Errorf("offset tier: %+v", tiers[1])
	}
	if tiers[2].UpTo != "inf" || tiers[2].AmountDecimal != "1" {
		t.Errorf("inf tier: %+v", tiers[2])
	}

	// flat overage: 100 free, then flat per-unit 5.
	ft := ir.Products["flat"].Prices["calls-overage-usd"].Versions[0].Tiers
	if len(ft) != 2 || ft[0].UpTo != 100 || ft[1].UpTo != "inf" || ft[1].AmountDecimal != "5" {
		t.Errorf("flat overage tiers: %+v", ft)
	}
}

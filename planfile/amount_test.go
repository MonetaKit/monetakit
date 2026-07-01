package planfile

import "testing"

func TestValidateDecimal(t *testing.T) {
	good := []string{"0", "0.1", "0.002", "1000", "0.123456789012"} // 12 places max
	bad := []string{"", "abc", "-1", "0.1234567890123", "1.2.3", "1,5", ".5"}
	for _, s := range good {
		if err := validateDecimal(s); err != nil {
			t.Errorf("%q should be valid: %v", s, err)
		}
	}
	for _, s := range bad {
		if err := validateDecimal(s); err == nil {
			t.Errorf("%q should be invalid", s)
		}
	}
}

func TestValidateAmount(t *testing.T) {
	cases := []struct {
		name    string
		pb      map[string]any
		wantErr bool
	}{
		{"usd ok", map[string]any{"currency": "usd", "amount": float64(2000)}, false},
		{"jpy zero-decimal ok", map[string]any{"currency": "jpy", "amount": float64(2000)}, false},
		{"zero amount ok", map[string]any{"currency": "usd", "amount": float64(0)}, false},
		{"unknown currency", map[string]any{"currency": "xxx", "amount": float64(100)}, true},
		{"empty currency", map[string]any{"amount": float64(100)}, true},
		{"amount + amount_decimal both", map[string]any{"currency": "usd", "amount": float64(1), "amount_decimal": "0.1"}, true},
		{"amount too big", map[string]any{"currency": "usd", "amount": float64(100000000)}, true},
		{"negative amount", map[string]any{"currency": "usd", "amount": float64(-1)}, true},
		{"fractional amount_decimal ok", map[string]any{"currency": "usd", "amount_decimal": "0.1"}, false},
		{"bad amount_decimal", map[string]any{"currency": "usd", "amount_decimal": "1.2.3"}, true},
		{"tiered: currency only ok", map[string]any{"currency": "usd"}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if err := validateAmount(c.pb, "p"); (err != nil) != c.wantErr {
				t.Errorf("err=%v, wantErr=%v", err, c.wantErr)
			}
		})
	}
}

func TestCurrencyTable(t *testing.T) {
	if currencyDecimals["jpy"] != 0 {
		t.Error("jpy should be zero-decimal")
	}
	if currencyDecimals["usd"] != 2 || currencyDecimals["eur"] != 2 || currencyDecimals["brl"] != 2 {
		t.Error("usd/eur/brl should be 2-decimal")
	}
	if currencyDecimals["isk"] != 2 || currencyDecimals["ugx"] != 2 {
		t.Error("isk/ugx are Stripe charge-amount special cases -> 2-decimal (not ISO's 0)")
	}
	if _, ok := currencyDecimals["xxx"]; ok {
		t.Error("xxx must not be a supported currency")
	}
	if len(currencyDecimals) < 130 {
		t.Errorf("expected ~139 Stripe-supported currencies, got %d", len(currencyDecimals))
	}
}

// TestCompile_amountRules: the money rules fail loudly at compile time.
func TestCompile_amountRules(t *testing.T) {
	tmpl := func(amount, currency string) string {
		return `
product "p" {
  price "x" {
    amount   = ` + amount + `
    currency = "` + currency + `"
  }
}
routing { ` + currency + ` = "stripe" }
provider "stripe" { mode = "test" }`
	}
	bad := map[string]string{
		"unknown currency": tmpl("100", "xxx"),
		"amount too big":   tmpl("100000000", "usd"),
	}
	for name, src := range bad {
		t.Run(name, func(t *testing.T) {
			if _, err := Compile([]string{writeTemp(t, src)}); err == nil {
				t.Error("expected a compile error")
			}
		})
	}
}

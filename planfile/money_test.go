package planfile

import "testing"

func TestFormatAmount(t *testing.T) {
	cases := []struct {
		amount    int64
		cur, want string
	}{
		{2000, "usd", "20.00 USD"},
		{500, "jpy", "500 JPY"},      // zero-decimal
		{10000, "twd", "100.00 TWD"}, // two-decimal (the trap: NOT 100)
		{100, "twd", "1.00 TWD"},     // the confusion value renders as NT$1 -> visible
		{49900, "usd", "499.00 USD"},
		{5, "usd", "0.05 USD"},
		{3_000_000_000, "vnd", "3000000000 VND"}, // int64 range: a bound past 2^31 formats intact
		{100, "xxx", "100 XXX"},                  // unknown -> as-is
	}
	for _, c := range cases {
		if got := FormatAmount(c.amount, c.cur); got != c.want {
			t.Errorf("FormatAmount(%d,%q) = %q, want %q", c.amount, c.cur, got, c.want)
		}
	}
}

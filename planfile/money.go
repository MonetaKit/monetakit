package planfile

import (
	"fmt"
	"strings"
)

// FormatAmount renders a smallest-unit amount in its currency's decimal places —
// the guard against unit confusion: jpy 500 -> "500 JPY", usd 2000 -> "20.00 USD",
// twd 10000 -> "100.00 TWD". Unknown/zero-decimal currencies print as-is.
// int64 matches the money domain (adapterkit.Money, capability charge bounds)
// so no caller has to narrow; IR amounts (int) widen safely at the call site.
func FormatAmount(amount int64, currency string) string {
	up := strings.ToUpper(currency)
	d, ok := currencyDecimals[currency]
	if !ok || d == 0 {
		return fmt.Sprintf("%d %s", amount, up)
	}
	div := int64(1)
	for i := 0; i < d; i++ {
		div *= 10
	}
	return fmt.Sprintf("%d.%0*d %s", amount/div, d, amount%div, up)
}

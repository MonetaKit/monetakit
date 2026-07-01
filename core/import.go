package core

import (
	"fmt"
	"strings"

	"github.com/monetakit/monetakit/adapterkit"
	"github.com/monetakit/monetakit/planfile"
)

// ImportIR turns a provider's live catalog into an IR suitable for Decompile ->
// Planfile. Products are keyed by a slug of their display name; prices are
// relabeled by currency + interval (best-effort). Entitlements are empty (PSPs
// don't carry them); hashes are left blank (a subsequent compile fills them).
func ImportIR(state adapterkit.CanonicalState, provider string) planfile.IR {
	ir := planfile.IR{
		Version:   1,
		Features:  map[string]planfile.Feature{},
		Products:  map[string]planfile.Product{},
		Routing:   map[string]string{},
		Providers: map[string]planfile.Provider{provider: {Mode: "test"}},
	}
	currencies := map[string]bool{}

	for _, sp := range state.Products {
		name := slugKey(sp.DisplayName)
		key := "product:" + name
		np := planfile.Product{
			Key:          key,
			DisplayName:  sp.DisplayName,
			Status:       "active",
			ManagedBy:    "provider",
			Entitlements: map[string]any{},
			Prices:       map[string]planfile.LogicalPrice{},
		}
		for _, lp := range sp.Prices {
			label := priceLabel(lp)
			if _, dup := np.Prices[label]; dup {
				continue
			}
			currencies[lp.Currency] = true
			src := lp.Versions[0]
			np.Prices[label] = planfile.LogicalPrice{
				Key:          fmt.Sprintf("%s:price:%s", key, label),
				Currency:     lp.Currency,
				TaxInclusive: lp.TaxInclusive,
				Recurring:    lp.Recurring,
				Versions: []planfile.PriceVersion{{
					V: 1, Amount: src.Amount, AmountDecimal: src.AmountDecimal,
					Tiers: src.Tiers, TiersMode: src.TiersMode, Status: "current",
					ProviderIDs: map[string]planfile.ProviderBinding{provider: {Status: "pending"}},
				}},
			}
		}
		ir.Products[name] = np
	}
	for c := range currencies {
		ir.Routing[c] = provider
	}
	return ir
}

func priceLabel(lp planfile.LogicalPrice) string {
	suffix := "once"
	if lp.Recurring != nil {
		suffix = string(lp.Recurring.Interval)
		if lp.Recurring.UsageType == "metered" {
			// keep a licensed base and its metered overage as distinct labels.
			suffix += "-metered"
		}
	}
	return lp.Currency + "-" + suffix
}

func slugKey(s string) string {
	var out []rune
	prevDash := true
	for _, r := range strings.ToLower(s) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			out = append(out, r)
			prevDash = false
		default:
			if !prevDash {
				out = append(out, '-')
				prevDash = true
			}
		}
	}
	res := strings.TrimRight(string(out), "-")
	if res == "" {
		return "product"
	}
	return res
}

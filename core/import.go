package core

import (
	"fmt"
	"strings"

	"github.com/monetakit/monetakit/adapterkit"
	"github.com/monetakit/monetakit/planfile"
)

// ImportIR turns a provider's live catalog into an IR suitable for Decompile ->
// Planfile. Plans are keyed by a slug of their display name; prices are grouped
// by currency into regions (first price per currency wins — monthly/annual
// collapse, a known best-effort limitation of import). Entitlements are empty
// (PSPs don't carry them); hashes are left blank (a subsequent compile fills them).
func ImportIR(state adapterkit.CanonicalState, provider string) planfile.IR {
	ir := planfile.IR{
		Version:   1,
		Features:  map[string]planfile.Feature{},
		Plans:     map[string]planfile.Plan{},
		Routing:   map[string]string{},
		Providers: map[string]planfile.Provider{provider: {Mode: "test"}},
	}
	regions := map[string]bool{}

	for _, sp := range state.Plans {
		name := slugKey(sp.DisplayName)
		key := "plan:" + name
		np := planfile.Plan{
			Key:          key,
			DisplayName:  sp.DisplayName,
			Status:       "active",
			ManagedBy:    "provider",
			Entitlements: map[string]any{},
			Billing:      sp.Billing,
			Prices:       map[string]planfile.LogicalPrice{},
		}
		for _, lp := range sp.Prices {
			region := strings.ToUpper(lp.Currency)
			if _, dup := np.Prices[region]; dup {
				continue
			}
			regions[region] = true
			np.Prices[region] = planfile.LogicalPrice{
				Key:          fmt.Sprintf("%s:price:%s", key, region),
				Currency:     lp.Currency,
				TaxInclusive: lp.TaxInclusive,
				Versions: []planfile.PriceVersion{{
					V: 1, Amount: lp.Versions[0].Amount, Status: "current",
					ProviderIDs: map[string]planfile.ProviderBinding{provider: {Status: "pending"}},
				}},
			}
		}
		if len(np.Billing.Phases) == 0 {
			np.Billing = planfile.BillingCycle{
				UsageType: "licensed", Anchor: "signup", Proration: "create_prorations",
				Phases: []planfile.Phase{{Kind: "recurring", Every: &planfile.Duration{Count: 1, Unit: "month"}, Timing: "advance", Cycles: "infinite"}},
			}
		}
		ir.Plans[name] = np
	}
	for r := range regions {
		ir.Routing[r] = provider
	}
	return ir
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
		return "plan"
	}
	return res
}

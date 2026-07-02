package core

import (
	"fmt"
	"sort"
	"strings"

	"github.com/monetakit/monetakit/adapterkit"
	"github.com/monetakit/monetakit/planfile"
)

// Diff compares the desired IR against a provider's live managed state and
// returns the changes for that provider. Only entities that materialize on
// `provider` (per routing) are considered; matching is by pac.key metadata, so
// objects the provider didn't tag as managed are ignored (unmanaged).
func Diff(provider string, desired planfile.IR, live adapterkit.CanonicalState) adapterkit.Plan {
	p := adapterkit.Plan{Provider: provider}

	// want: logical key -> content hash for entities that should exist here.
	want := map[string]string{}
	for _, product := range desired.Products {
		if !productOnProvider(product, desired.Routing, provider) {
			continue
		}
		want[product.Key] = product.Hash // the product
		for _, lp := range product.Prices {
			if desired.Routing[lp.Currency] != provider {
				continue
			}
			cur := lp.Versions[len(lp.Versions)-1]
			want[lp.Key] = cur.Hash // the current price version

			// A metered price needs its meter (a meter-type feature) on this PSP.
			if lp.Recurring != nil && lp.Recurring.UsageType == "metered" {
				if f, ok := desired.Features[lp.Recurring.Meter]; ok {
					want[f.Key] = f.Hash
				}
			}
		}
	}

	for key, hash := range want {
		ref, managed := live.Managed[key]
		switch {
		case !managed:
			p.Changes = append(p.Changes, change(key, "create", provider, "create on "+provider))
		case isMeter(key):
			// meters are immutable and carry no hash — existence match => noop.
			p.Changes = append(p.Changes, change(key, "noop", provider, ""))
		case ref.Hash != hash:
			typ := "update"
			if isPrice(key) {
				typ = "new_version" // prices are immutable -> new version + migration
			}
			detail := "content changed"
			if ref.Hash == "" {
				detail = "no recorded hash (drift/unknown)"
			}
			p.Changes = append(p.Changes, change(key, typ, provider, detail))
		default:
			p.Changes = append(p.Changes, change(key, "noop", provider, ""))
		}
	}

	// managed live objects no longer desired -> archive (prevent-destroy applies).
	for key := range live.Managed {
		if _, ok := want[key]; !ok {
			c := change(key, "archive", provider, "in live state but not in Planfile")
			c.RequiresMigration = true
			p.Changes = append(p.Changes, c)
		}
	}

	sort.Slice(p.Changes, func(i, j int) bool {
		if ri, rj := typeRank(p.Changes[i].Type), typeRank(p.Changes[j].Type); ri != rj {
			return ri < rj
		}
		return p.Changes[i].Key < p.Changes[j].Key
	})
	return p
}

func productOnProvider(product planfile.Product, routing map[string]string, provider string) bool {
	for _, lp := range product.Prices {
		if routing[lp.Currency] == provider {
			return true
		}
	}
	return false
}

func change(key, typ, provider, detail string) adapterkit.PlanChange {
	return adapterkit.PlanChange{Key: key, Type: typ, Provider: provider, Detail: detail}
}

func isPrice(key string) bool { return strings.Contains(key, ":price:") }
func isMeter(key string) bool { return strings.HasPrefix(key, "feature:") }

func typeRank(t string) int {
	switch t {
	case "create":
		return 0
	case "new_version":
		return 1
	case "update":
		return 2
	case "archive":
		return 3
	default:
		return 4 // noop
	}
}

// Format renders a plan as a human-readable summary (Terraform-ish).
func Format(p adapterkit.Plan) string { return FormatWith(p, nil) }

// FormatWith is Format with an optional per-key annotation (e.g. a decoded,
// human-readable price amount) inserted before the change detail.
func FormatWith(p adapterkit.Plan, annotate func(key string) string) string {
	counts := map[string]int{}
	for _, c := range p.Changes {
		counts[c.Type]++
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s: %d to create, %d new price version, %d to update, %d to archive (%d unchanged)\n",
		p.Provider, counts["create"], counts["new_version"], counts["update"], counts["archive"], counts["noop"])
	for _, c := range p.Changes {
		if c.Type == "noop" {
			continue
		}
		var parts []string
		if annotate != nil {
			if a := annotate(c.Key); a != "" {
				parts = append(parts, a)
			}
		}
		if c.Detail != "" {
			parts = append(parts, c.Detail)
		}
		if c.AffectedSubscriptions > 0 {
			parts = append(parts, fmt.Sprintf("⚠ %d active subscription(s)", c.AffectedSubscriptions))
		}
		if info := strings.Join(parts, "  "); info != "" {
			fmt.Fprintf(&b, "  %s %-30s %s\n", symbol(c.Type), c.Key, info)
		} else {
			fmt.Fprintf(&b, "  %s %s\n", symbol(c.Type), c.Key)
		}
	}
	return b.String()
}

func symbol(t string) string {
	switch t {
	case "create":
		return "+"
	case "new_version", "update":
		return "~"
	case "archive":
		return "-"
	default:
		return " "
	}
}

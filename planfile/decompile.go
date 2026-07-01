package planfile

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// Decompile renders an IR back into a *.pf.hcl Planfile. It drives `moneta import`
// (PSP read -> IR -> Planfile). Output re-compiles to an equivalent IR.
func Decompile(ir IR) (string, error) {
	var b strings.Builder

	for _, name := range sortedKeys(ir.Features) {
		f := ir.Features[name]
		fmt.Fprintf(&b, "feature %q {\n  type = %q\n", strings.TrimPrefix(f.Key, "feature:"), f.Type)
		if f.Type == "meter" {
			fmt.Fprintf(&b, "  aggregation = %q\n  unit        = %q\n", f.Aggregation, f.Unit)
		}
		b.WriteString("}\n\n")
	}

	for _, pk := range sortedKeys(ir.Products) {
		p := ir.Products[pk]
		fmt.Fprintf(&b, "product %q {\n", pk)
		fmt.Fprintf(&b, "  name       = %q\n", p.DisplayName)
		fmt.Fprintf(&b, "  managed_by = %q\n", p.ManagedBy)
		if len(p.Entitlements) > 0 {
			fmt.Fprintf(&b, "\n  entitlements = %s\n", emitValue(p.Entitlements))
		}
		for _, label := range sortedKeys(p.Prices) {
			lp := p.Prices[label]
			ver := lp.Versions[len(lp.Versions)-1]
			fmt.Fprintf(&b, "\n  price %q {\n    currency = %q\n", label, lp.Currency)
			if len(ver.Tiers) == 0 {
				if ver.AmountDecimal != "" {
					fmt.Fprintf(&b, "    amount_decimal = %q\n", ver.AmountDecimal)
				} else {
					fmt.Fprintf(&b, "    amount   = %d\n", ver.Amount)
				}
			}
			if lp.TaxInclusive {
				b.WriteString("    tax_inclusive = true\n")
			}
			if lp.Recurring != nil {
				fmt.Fprintf(&b, "    recurring = { %s }\n", recurringExpr(lp.Recurring))
			}
			if len(ver.Tiers) > 0 {
				fmt.Fprintf(&b, "    tiers_mode = %q\n", ver.TiersMode)
				b.WriteString("    tiers = [\n")
				for _, t := range ver.Tiers {
					fmt.Fprintf(&b, "      %s,\n", tierExpr(t))
				}
				b.WriteString("    ]\n")
			}
			b.WriteString("  }\n")
		}
		b.WriteString("}\n\n")
	}

	b.WriteString("routing {\n")
	for _, c := range sortedKeys(ir.Routing) {
		fmt.Fprintf(&b, "  %s = %q\n", c, ir.Routing[c])
	}
	b.WriteString("}\n\n")

	for _, name := range sortedKeys(ir.Providers) {
		fmt.Fprintf(&b, "provider %q {\n  mode = %q\n}\n\n", name, ir.Providers[name].Mode)
	}
	return b.String(), nil
}

func recurringExpr(r *Recurring) string {
	parts := []string{fmt.Sprintf("interval = %q", string(r.Interval))}
	if r.Count > 1 {
		parts = append(parts, fmt.Sprintf("count = %d", r.Count))
	}
	if r.UsageType != "" {
		parts = append(parts, fmt.Sprintf("usage_type = %q", r.UsageType))
	}
	if r.Meter != "" {
		parts = append(parts, fmt.Sprintf("meter = %q", r.Meter))
	}
	return strings.Join(parts, ", ")
}

func tierExpr(t PriceTier) string {
	var up string
	switch v := t.UpTo.(type) {
	case string:
		up = fmt.Sprintf("up_to = %q", v)
	case int:
		up = fmt.Sprintf("up_to = %d", v)
	case float64:
		up = fmt.Sprintf("up_to = %d", int(v))
	default:
		up = `up_to = "inf"`
	}
	parts := []string{up}
	if t.AmountDecimal != "" {
		parts = append(parts, fmt.Sprintf("amount_decimal = %q", t.AmountDecimal))
	}
	if t.FlatAmount > 0 {
		parts = append(parts, fmt.Sprintf("flat_amount = %d", t.FlatAmount))
	}
	return "{ " + strings.Join(parts, ", ") + " }"
}

// emitValue renders a pass-through IR value (entitlements) as an HCL expression,
// reversing the compiler's up_to -> upTo rename so output stays idiomatic.
func emitValue(v any) string {
	switch t := v.(type) {
	case bool:
		return strconv.FormatBool(t)
	case float64:
		if t == float64(int64(t)) {
			return strconv.FormatInt(int64(t), 10)
		}
		return strconv.FormatFloat(t, 'g', -1, 64)
	case int:
		return strconv.Itoa(t)
	case string:
		return strconv.Quote(t)
	case map[string]any:
		var parts []string
		for _, k := range sortedKeys(t) {
			hk := k
			if hk == "upTo" {
				hk = "up_to"
			}
			parts = append(parts, fmt.Sprintf("%s = %s", hk, emitValue(t[k])))
		}
		return "{ " + strings.Join(parts, ", ") + " }"
	case []any:
		var parts []string
		for _, e := range t {
			parts = append(parts, emitValue(e))
		}
		return "[" + strings.Join(parts, ", ") + "]"
	}
	return "null"
}

func sortedKeys[V any](m map[string]V) []string {
	ks := make([]string, 0, len(m))
	for k := range m {
		ks = append(ks, k)
	}
	sort.Strings(ks)
	return ks
}

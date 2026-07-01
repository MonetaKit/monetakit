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
			amount := lp.Versions[len(lp.Versions)-1].Amount
			fmt.Fprintf(&b, "\n  price %q {\n    amount   = %d\n    currency = %q\n", label, amount, lp.Currency)
			if lp.TaxInclusive {
				b.WriteString("    tax_inclusive = true\n")
			}
			if lp.Recurring != nil {
				if lp.Recurring.Count > 1 {
					fmt.Fprintf(&b, "    recurring = { interval = %q, count = %d }\n", lp.Recurring.Interval, lp.Recurring.Count)
				} else {
					fmt.Fprintf(&b, "    recurring = { interval = %q }\n", lp.Recurring.Interval)
				}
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

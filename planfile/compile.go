package planfile

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/tmccombs/hcl2json/convert"
)

// Compile reads one or more *.pf.hcl / Planfile files, merges them, and
// transforms the result into a canonical IR. Deterministic: encoding/json
// sorts map keys, so content hashes are stable across runs.
func Compile(files []string) (IR, error) {
	merged := map[string]any{}
	for _, f := range files {
		src, err := os.ReadFile(f)
		if err != nil {
			return IR{}, fmt.Errorf("read %s: %w", f, err)
		}
		jsonBytes, err := convert.Bytes(src, f, convert.Options{})
		if err != nil {
			return IR{}, fmt.Errorf("parse %s: %w", f, err)
		}
		var m map[string]any
		if err := json.Unmarshal(jsonBytes, &m); err != nil {
			return IR{}, fmt.Errorf("decode %s: %w", f, err)
		}
		if err := mergeInto(merged, m, f); err != nil {
			return IR{}, err
		}
	}
	return transform(merged)
}

// mergeInto merges labeled blocks across files; duplicate keys are an error.
func mergeInto(dst, src map[string]any, file string) error {
	for blockType, v := range src {
		existing, ok := dst[blockType]
		if !ok {
			dst[blockType] = v
			continue
		}
		em, emok := existing.(map[string]any)
		vm, vmok := v.(map[string]any)
		if emok && vmok {
			for k, val := range vm {
				if _, dup := em[k]; dup {
					return fmt.Errorf("duplicate %s %q (in %s)", blockType, k, file)
				}
				em[k] = val
			}
			continue
		}
		dst[blockType] = v // routing and other singletons: last wins
	}
	return nil
}

func transform(root map[string]any) (IR, error) {
	ir := IR{
		Version:   1,
		Features:  map[string]Feature{},
		Products:  map[string]Product{},
		Routing:   map[string]string{},
		Providers: map[string]Provider{},
	}

	// routing first (needed to resolve providerIds); keyed by currency.
	for currency, prov := range firstBody(root["routing"]) {
		ir.Routing[currency] = toString(prov)
	}

	for name, v := range asMap(root["feature"]) {
		b := firstBody(v)
		if err := checkKeys("feature", name, b, "type", "aggregation", "unit"); err != nil {
			return ir, err
		}
		f := Feature{
			Key:         "feature:" + name,
			Type:        toString(b["type"]),
			Aggregation: toString(b["aggregation"]),
			Unit:        toString(b["unit"]),
		}
		f.Hash = hashOf(map[string]any{"type": f.Type, "aggregation": f.Aggregation, "unit": f.Unit})
		ir.Features[name] = f
	}

	for name, v := range asMap(root["provider"]) {
		b := firstBody(v)
		if err := checkKeys("provider", name, b, "mode", "account"); err != nil {
			return ir, err
		}
		ir.Providers[name] = Provider{Mode: toString(b["mode"]), Account: toString(b["account"])}
	}

	for productKey, v := range asMap(root["product"]) {
		b := firstBody(v)
		if err := checkKeys("product", productKey, b, "name", "managed_by", "entitlements", "price"); err != nil {
			return ir, err
		}
		ent, _ := fixKeys(b["entitlements"]).(map[string]any)
		if ent == nil {
			ent = map[string]any{}
		}
		p := Product{
			Key:          "product:" + productKey,
			DisplayName:  toString(b["name"]),
			Status:       "active",
			ManagedBy:    defStr(toString(b["managed_by"]), "self"),
			Entitlements: ent,
			Prices:       map[string]LogicalPrice{},
		}

		for label, pv := range asMap(b["price"]) {
			pb := firstBody(pv)
			if err := checkKeys("price", label, pb, "amount", "currency", "tax_inclusive", "recurring", "amount_decimal", "tiers", "tiers_mode"); err != nil {
				return ir, err
			}
			if err := validateAmount(pb, label); err != nil {
				return ir, err
			}
			for _, e := range sliceOf(pb["tiers"]) {
				tm := asMap(e)
				if err := checkKeys("tier", label, tm, "up_to", "amount_decimal", "flat_amount"); err != nil {
					return ir, err
				}
				if d := toString(tm["amount_decimal"]); d != "" {
					if err := validateDecimal(d); err != nil {
						return ir, fmt.Errorf("tier in price %q: amount_decimal %q: %w", label, d, err)
					}
				}
			}
			amount := toInt(pb["amount"])
			lp := LogicalPrice{
				Key:          fmt.Sprintf("product:%s:price:%s", productKey, label),
				Currency:     toString(pb["currency"]),
				TaxInclusive: toBool(pb["tax_inclusive"]),
			}
			if rec, ok := pb["recurring"].(map[string]any); ok {
				if err := checkKeys("recurring", label, rec, "interval", "count", "usage_type", "meter"); err != nil {
					return ir, err
				}
				lp.Recurring = &Recurring{
					Interval:  Interval(toString(rec["interval"])),
					Count:     toInt(rec["count"]),
					UsageType: toString(rec["usage_type"]),
					Meter:     toString(rec["meter"]),
				}
			}
			ver := PriceVersion{
				V:             1,
				Amount:        amount,
				AmountDecimal: toString(pb["amount_decimal"]),
				Tiers:         parseTiers(pb["tiers"]),
				TiersMode:     toString(pb["tiers_mode"]),
				Status:        "current",
				ProviderIDs:   bindingFor(lp.Currency, ir.Routing),
			}
			ver.Hash = hashOf(priceHashInput(lp, ver))
			lp.Versions = []PriceVersion{ver}
			p.Prices[label] = lp
		}

		ir.Products[productKey] = p
	}

	// Sink metered-feature overage into metered overage prices (one per currency),
	// so entitlement overage that was only declared now actually bills.
	for productKey := range ir.Products {
		p := ir.Products[productKey]
		currencies := map[string]bool{}
		for _, lp := range p.Prices {
			currencies[lp.Currency] = true
		}
		for fname, entVal := range p.Entitlements {
			feat, ok := ir.Features[fname]
			if !ok || feat.Type != "meter" {
				continue
			}
			ent, ok := entVal.(map[string]any)
			if !ok {
				continue
			}
			incl, hasI := ent["included"]
			over, hasO := ent["overage"]
			if !hasI || !hasO {
				continue
			}
			for c := range currencies {
				label := fname + "-overage-" + c
				lp := LogicalPrice{
					Key:       fmt.Sprintf("product:%s:price:%s", productKey, label),
					Currency:  c,
					Recurring: &Recurring{Interval: IntervalMonth, UsageType: "metered", Meter: fname},
				}
				ver := PriceVersion{
					V: 1, Status: "current", TiersMode: "graduated",
					Tiers:       overageTiers(toInt(incl), over),
					ProviderIDs: bindingFor(c, ir.Routing),
				}
				ver.Hash = hashOf(priceHashInput(lp, ver))
				lp.Versions = []PriceVersion{ver}
				p.Prices[label] = lp
			}
		}
		p.Hash = hashOf(map[string]any{
			"displayName":  p.DisplayName,
			"managedBy":    p.ManagedBy,
			"entitlements": p.Entitlements,
			"prices":       p.Prices,
		})
		ir.Products[productKey] = p
	}

	return ir, nil
}

// overageTiers builds graduated tiers for a metered overage price: the included
// quota is a free tier, then the overage pricing (offset by included).
func overageTiers(included int, overage any) []PriceTier {
	tiers := []PriceTier{{UpTo: included, AmountDecimal: "0"}}
	switch o := overage.(type) {
	case map[string]any: // { tiers: [...] } — entitlement tiers use camelCase upTo
		arr, _ := o["tiers"].([]any)
		for _, e := range arr {
			m := asMap(e)
			pt := PriceTier{AmountDecimal: decimalStr(m["amount"])}
			if s, ok := m["upTo"].(string); ok {
				pt.UpTo = s // "inf"
			} else {
				pt.UpTo = included + toInt(m["upTo"]) // overage units -> total usage
			}
			tiers = append(tiers, pt)
		}
	default: // flat per-unit overage price
		tiers = append(tiers, PriceTier{UpTo: "inf", AmountDecimal: decimalStr(overage)})
	}
	return tiers
}

func decimalStr(v any) string {
	switch n := v.(type) {
	case float64:
		return strconv.FormatFloat(n, 'g', -1, 64)
	case int:
		return strconv.Itoa(n)
	}
	return "0"
}

func parseTiers(v any) []PriceTier {
	arr, ok := v.([]any)
	if !ok {
		return nil
	}
	var out []PriceTier
	for _, e := range arr {
		m := asMap(e)
		t := PriceTier{AmountDecimal: toString(m["amount_decimal"]), FlatAmount: toInt(m["flat_amount"])}
		if s, ok := m["up_to"].(string); ok {
			t.UpTo = s
		} else {
			t.UpTo = toInt(m["up_to"])
		}
		out = append(out, t)
	}
	return out
}

// priceHashInput hashes only the fields that are present, so licensed per-unit
// prices keep their historical {amount, currency} hash and metered/tiered fields
// don't perturb it.
func priceHashInput(lp LogicalPrice, ver PriceVersion) map[string]any {
	h := map[string]any{"amount": ver.Amount, "currency": lp.Currency}
	if ver.AmountDecimal != "" {
		h["amountDecimal"] = ver.AmountDecimal
	}
	if len(ver.Tiers) > 0 {
		h["tiers"] = ver.Tiers
		h["tiersMode"] = ver.TiersMode
	}
	if lp.Recurring != nil && lp.Recurring.UsageType == "metered" {
		h["usageType"] = "metered"
		h["meter"] = lp.Recurring.Meter
	}
	return h
}

// maxAmount is Stripe's documented cap (amounts support up to eight digits).
const maxAmount = 99999999

var decimalRe = regexp.MustCompile(`^[0-9]+(\.[0-9]+)?$`)

// validateDecimal enforces a non-negative decimal with <= 12 fractional digits
// (Stripe's unit_amount_decimal precision).
func validateDecimal(s string) error {
	if !decimalRe.MatchString(s) {
		return errors.New("must be a non-negative decimal number")
	}
	if i := strings.IndexByte(s, '.'); i >= 0 && len(s)-i-1 > 12 {
		return errors.New("more than 12 decimal places")
	}
	return nil
}

// validateAmount enforces the money rules Stripe only checks server-side, at
// compile time: a supported currency, amount/amount_decimal are exclusive, and
// each is in range. amount is always the currency's smallest unit.
func validateAmount(pb map[string]any, label string) error {
	currency := toString(pb["currency"])
	if _, ok := currencyDecimals[currency]; !ok {
		return fmt.Errorf("price %q: unknown/unsupported currency %q", label, currency)
	}
	_, hasAmt := pb["amount"]
	dec := toString(pb["amount_decimal"])
	if hasAmt && dec != "" {
		return fmt.Errorf("price %q: set amount OR amount_decimal, not both", label)
	}
	if hasAmt {
		if a := toInt(pb["amount"]); a < 0 || a > maxAmount {
			return fmt.Errorf("price %q: amount %d out of range [0, %d]", label, a, maxAmount)
		}
	}
	if dec != "" {
		if err := validateDecimal(dec); err != nil {
			return fmt.Errorf("price %q: amount_decimal %q: %w", label, dec, err)
		}
	}
	return nil
}

// bindingFor resolves the PSP for a price's currency and returns a pending binding.
func bindingFor(currency string, routing map[string]string) map[string]ProviderBinding {
	out := map[string]ProviderBinding{}
	if p, ok := routing[currency]; ok {
		out[p] = ProviderBinding{Status: "pending", ID: nil} // resolved at apply time
	}
	return out
}

// --- helpers over hcl2json's generic representation ---

func asMap(v any) map[string]any { m, _ := v.(map[string]any); return m }
func sliceOf(v any) []any        { s, _ := v.([]any); return s }

// checkKeys rejects unknown attributes in a block so mistakes fail loudly
// instead of being silently dropped (e.g. an invented `metered = {...}` on a
// price would otherwise compile to a wrong, un-metered price).
func checkKeys(kind, name string, body map[string]any, allowed ...string) error {
	ok := map[string]bool{}
	for _, a := range allowed {
		ok[a] = true
	}
	var bad []string
	for k := range body {
		if !ok[k] {
			bad = append(bad, k)
		}
	}
	if len(bad) > 0 {
		sort.Strings(bad)
		return fmt.Errorf("%s %q: unknown attribute(s) %v — allowed: %v", kind, name, bad, allowed)
	}
	return nil
}

func firstBody(v any) map[string]any {
	switch t := v.(type) {
	case []any:
		if len(t) > 0 {
			return asMap(t[0])
		}
	case map[string]any:
		return t
	}
	return map[string]any{}
}

func toString(v any) string { s, _ := v.(string); return s }
func toBool(v any) bool     { b, _ := v.(bool); return b }

func toInt(v any) int {
	switch t := v.(type) {
	case float64:
		return int(t)
	case int:
		return t
	case json.Number:
		n, _ := t.Int64()
		return int(n)
	}
	return 0
}

func defStr(s, d string) string {
	if s == "" {
		return d
	}
	return s
}

// fixKeys renames HCL snake_case keys to the IR's camelCase inside pass-through
// generic values (currently just tier `up_to` -> `upTo`).
func fixKeys(v any) any {
	switch t := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(t))
		for k, val := range t {
			if k == "up_to" {
				k = "upTo"
			}
			out[k] = fixKeys(val)
		}
		return out
	case []any:
		for i := range t {
			t[i] = fixKeys(t[i])
		}
		return t
	}
	return v
}

func hashOf(v any) string {
	data, _ := json.Marshal(v)
	sum := sha256.Sum256(data)
	return "sha256:" + hex.EncodeToString(sum[:])
}

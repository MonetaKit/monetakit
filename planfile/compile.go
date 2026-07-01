package planfile

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"strconv"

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
		Plans:     map[string]Plan{},
		Routing:   map[string]string{},
		Providers: map[string]Provider{},
	}

	// routing first (needed to resolve providerIds)
	for region, prov := range firstBody(root["routing"]) {
		ir.Routing[region] = toString(prov)
	}

	for name, v := range asMap(root["feature"]) {
		b := firstBody(v)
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
		ir.Providers[name] = Provider{Mode: toString(b["mode"]), Account: toString(b["account"])}
	}

	for planKey, v := range asMap(root["plan"]) {
		b := firstBody(v)
		ent, _ := fixKeys(b["entitlements"]).(map[string]any)
		if ent == nil {
			ent = map[string]any{}
		}
		p := Plan{
			Key:          "plan:" + planKey,
			DisplayName:  toString(b["name"]),
			Status:       "active",
			ManagedBy:    defStr(toString(b["managed_by"]), "self"),
			Entitlements: ent,
			Prices:       map[string]LogicalPrice{},
		}
		bc, err := transformBilling(b["billing"])
		if err != nil {
			return IR{}, fmt.Errorf("plan %s: %w", planKey, err)
		}
		p.Billing = bc

		for region, pv := range asMap(b["price"]) {
			pb := firstBody(pv)
			amount := toInt(pb["amount"])
			lp := LogicalPrice{
				Key:          fmt.Sprintf("plan:%s:price:%s", planKey, region),
				Currency:     toString(pb["currency"]),
				TaxInclusive: toBool(pb["tax_inclusive"]),
			}
			ver := PriceVersion{
				V:           1,
				Amount:      amount,
				Status:      "current",
				ProviderIDs: bindingFor(region, ir.Routing),
			}
			ver.Hash = hashOf(map[string]any{"amount": amount, "currency": lp.Currency})
			lp.Versions = []PriceVersion{ver}
			p.Prices[region] = lp
		}

		p.Hash = hashOf(map[string]any{
			"displayName":  p.DisplayName,
			"managedBy":    p.ManagedBy,
			"entitlements": p.Entitlements,
			"billing":      p.Billing,
			"prices":       p.Prices,
		})
		ir.Plans[planKey] = p
	}

	return ir, nil
}

func transformBilling(v any) (BillingCycle, error) {
	bc := BillingCycle{UsageType: "licensed", Anchor: "signup", Proration: "create_prorations"}
	phases, _ := firstBody(v)["phases"].([]any)
	for _, pv := range phases {
		pm := asMap(pv)
		switch kind := toString(pm["kind"]); kind {
		case "trial":
			d, err := parseDuration(toString(pm["duration"]))
			if err != nil {
				return bc, err
			}
			bc.Phases = append(bc.Phases, Phase{Kind: "trial", Duration: &d, Amount: 0})
		case "recurring":
			e := asMap(pm["every"])
			dur := Duration{Count: toInt(e["count"]), Unit: toString(e["unit"])}
			bc.Phases = append(bc.Phases, Phase{
				Kind: "recurring", Every: &dur, Amount: toInt(pm["amount"]),
				Timing: defStr(toString(pm["timing"]), "advance"), Cycles: "infinite",
			})
		default:
			return bc, fmt.Errorf("unknown phase kind %q", kind)
		}
	}
	return bc, nil
}

var durRe = regexp.MustCompile(`^(\d+)(d|w|mo|m|y)$`)

func parseDuration(s string) (Duration, error) {
	mm := durRe.FindStringSubmatch(s)
	if mm == nil {
		return Duration{}, fmt.Errorf("bad duration %q (want e.g. 14d, 2w, 1mo, 1y)", s)
	}
	n, _ := strconv.Atoi(mm[1])
	unit := map[string]string{"d": "day", "w": "week", "mo": "month", "m": "month", "y": "year"}[mm[2]]
	return Duration{Count: n, Unit: unit}, nil
}

func bindingFor(region string, routing map[string]string) map[string]ProviderBinding {
	out := map[string]ProviderBinding{}
	if p, ok := routing[region]; ok {
		out[p] = ProviderBinding{Status: "pending", ID: nil} // resolved to created/unmanaged at apply time
	}
	return out
}

// --- helpers over hcl2json's generic representation ---

func asMap(v any) map[string]any { m, _ := v.(map[string]any); return m }

// firstBody unwraps hcl2json's block encoding: a block body is a []any of one
// object (labeled or label-less), or already a map.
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

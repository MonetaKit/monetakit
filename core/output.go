package core

import (
	"github.com/monetakit/monetakit/adapterkit"
	"github.com/monetakit/monetakit/planfile"
)

// FormatVersion is the version of the machine-readable output contract
// (schema/plan.schema.json, schema/drift.schema.json). Changes are additive-only
// within a version, like Terraform's plan JSON format_version.
const FormatVersion = "1.0"

// PlanOutput is the `moneta plan --json` document (schema/plan.schema.json).
type PlanOutput struct {
	FormatVersion string   `json:"formatVersion"`
	Provider      string   `json:"provider"`
	Summary       Summary  `json:"summary"`
	Changes       []Change `json:"changes"`
}

type Summary struct {
	Create     int `json:"create"`
	NewVersion int `json:"newVersion"`
	Update     int `json:"update"`
	Archive    int `json:"archive"`
	Noop       int `json:"noop"`
}

type Change struct {
	Key                   string         `json:"key"`
	Type                  string         `json:"type"`
	Detail                string         `json:"detail,omitempty"`
	AmountHuman           string         `json:"amountHuman,omitempty"`
	Before                map[string]any `json:"before,omitempty"`
	After                 map[string]any `json:"after,omitempty"`
	RequiresMigration     bool           `json:"requiresMigration,omitempty"`
	AffectedSubscriptions int            `json:"affectedSubscriptions,omitempty"`
}

// PlanJSON builds the schema-conforming plan output from a diff Plan and the IR
// (used to decode price amounts for review).
func PlanJSON(p adapterkit.Plan, ir planfile.IR) PlanOutput {
	out := PlanOutput{FormatVersion: FormatVersion, Provider: p.Provider, Changes: []Change{}}
	for _, c := range p.Changes {
		switch c.Type {
		case "create":
			out.Summary.Create++
		case "new_version":
			out.Summary.NewVersion++
		case "update":
			out.Summary.Update++
		case "archive":
			out.Summary.Archive++
		default:
			out.Summary.Noop++
		}
		out.Changes = append(out.Changes, Change{
			Key:                   c.Key,
			Type:                  c.Type,
			Detail:                c.Detail,
			AmountHuman:           priceAmountHuman(ir, c.Key),
			RequiresMigration:     c.RequiresMigration,
			AffectedSubscriptions: c.AffectedSubscriptions,
		})
	}
	return out
}

// priceAmountHuman decodes a per-unit price's amount for a change key (empty for
// products/meters, and for metered/tiered prices which have no single amount).
func priceAmountHuman(ir planfile.IR, key string) string {
	for _, p := range ir.Products {
		for _, lp := range p.Prices {
			if lp.Key != key {
				continue
			}
			ver := lp.Versions[len(lp.Versions)-1]
			if len(ver.Tiers) > 0 || ver.AmountDecimal != "" {
				return ""
			}
			return planfile.FormatAmount(int64(ver.Amount), lp.Currency)
		}
	}
	return ""
}

// DriftEntry is one append-only drift ledger record (schema/drift.schema.json).
type DriftEntry struct {
	FormatVersion string       `json:"formatVersion"`
	Index         int          `json:"index"`
	DetectedAt    string       `json:"detectedAt"`
	Provider      string       `json:"provider"`
	Kind          string       `json:"kind"`
	Key           string       `json:"key"`
	Object        string       `json:"object,omitempty"`
	Field         string       `json:"field,omitempty"`
	Before        string       `json:"before,omitempty"`
	After         string       `json:"after,omitempty"`
	Reason        string       `json:"reason,omitempty"`
	Impact        *DriftImpact `json:"impact,omitempty"`
}

type DriftImpact struct {
	AffectedSubscriptions int `json:"affectedSubscriptions"`
}

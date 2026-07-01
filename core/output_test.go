package core

import (
	"bytes"
	"encoding/json"
	"os"
	"testing"

	"github.com/monetakit/monetakit/adapterkit"
	"github.com/monetakit/monetakit/planfile"
	"github.com/santhosh-tekuri/jsonschema/v6"
)

// validateAgainst compiles a schema file and validates the marshaled value — so
// the Go output types provably conform to the versioned output contract.
func validateAgainst(t *testing.T, schemaPath, url string, v any) {
	t.Helper()
	sb, err := os.ReadFile(schemaPath)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(sb))
	if err != nil {
		t.Fatal(err)
	}
	c := jsonschema.NewCompiler()
	if err := c.AddResource(url, doc); err != nil {
		t.Fatal(err)
	}
	sch, err := c.Compile(url)
	if err != nil {
		t.Fatal(err)
	}
	vb, _ := json.Marshal(v)
	inst, err := jsonschema.UnmarshalJSON(bytes.NewReader(vb))
	if err != nil {
		t.Fatal(err)
	}
	if err := sch.Validate(inst); err != nil {
		t.Fatalf("does not conform to %s: %v\n%s", schemaPath, err, vb)
	}
}

func TestPlanOutput_conformsToSchema(t *testing.T) {
	ir := planfile.IR{Products: map[string]planfile.Product{
		"pro": {Prices: map[string]planfile.LogicalPrice{
			"monthly": {Key: "product:pro:price:monthly", Currency: "usd", Versions: []planfile.PriceVersion{{Amount: 2500}}},
		}},
	}}
	plan := adapterkit.Plan{Provider: "stripe", Changes: []adapterkit.PlanChange{
		{Key: "product:pro:price:monthly", Type: "new_version", Detail: "content changed", RequiresMigration: true},
		{Key: "product:pro", Type: "noop"},
	}}

	out := PlanJSON(plan, ir)
	if out.Summary.NewVersion != 1 || out.Summary.Noop != 1 {
		t.Errorf("summary: %+v", out.Summary)
	}
	if out.Changes[0].AmountHuman != "25.00 USD" {
		t.Errorf("amountHuman: %q", out.Changes[0].AmountHuman)
	}
	validateAgainst(t, "../schema/plan.schema.json", "https://planfile.dev/schema/plan.schema.json", out)
}

func TestDriftEntry_conformsToSchema(t *testing.T) {
	e := DriftEntry{
		FormatVersion: FormatVersion, Index: 1, DetectedAt: "2026-07-01T12:00:00Z",
		Provider: "stripe", Kind: "display", Key: "product:pro", Object: "prod_x",
		Field: "name", Before: "Pro", After: "Pro (renamed)", Reason: "product renamed in Stripe",
		Impact: &DriftImpact{AffectedSubscriptions: 0},
	}
	validateAgainst(t, "../schema/drift.schema.json", "https://planfile.dev/schema/drift.schema.json", e)
}

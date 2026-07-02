package core

import (
	"path/filepath"
	"testing"

	"github.com/monetakit/monetakit/adapterkit"
)

func TestDriftLedger(t *testing.T) {
	ledger := filepath.Join(t.TempDir(), "drift.jsonl")

	e1, err := AppendDrift(ledger, "stripe", adapterkit.Drift{
		Kind: "display", Key: "product:pro", Object: "prod_x", Field: "name",
		Expected: "Pro", Actual: "Pro (renamed)", Detail: "product renamed in Stripe",
	}, -1)
	if err != nil {
		t.Fatal(err)
	}
	e2, err := AppendDrift(ledger, "stripe", adapterkit.Drift{
		Kind: "structural", Key: "product:pro:price:monthly", Object: "price_x", Field: "active",
		Expected: "active", Actual: "archived", Detail: "price archived out of band",
	}, 2)
	if err != nil {
		t.Fatal(err)
	}

	if e1.Index != 1 || e2.Index != 2 {
		t.Errorf("monotonic index: got %d, %d", e1.Index, e2.Index)
	}
	if e1.Before != "Pro" || e1.After != "Pro (renamed)" || e1.Reason == "" || e1.DetectedAt == "" {
		t.Errorf("entry mapping: %+v", e1)
	}
	// display drift (affected < 0) records no impact; structural records the count.
	if e1.Impact != nil {
		t.Errorf("display drift should not carry impact: %+v", e1.Impact)
	}
	if e2.Impact == nil || e2.Impact.AffectedSubscriptions != 2 {
		t.Errorf("structural drift should record impact=2: %+v", e2.Impact)
	}

	got, err := ReadDrift(ledger)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Kind != "display" || got[1].Kind != "structural" {
		t.Errorf("read back: %+v", got)
	}

	// each entry conforms to the versioned drift schema
	validateAgainst(t, "../schema/drift.schema.json", "https://planfile.dev/schema/drift.schema.json", got[0])
	validateAgainst(t, "../schema/drift.schema.json", "https://planfile.dev/schema/drift.schema.json", got[1])

	// missing ledger -> empty, no error
	if entries, err := ReadDrift(filepath.Join(t.TempDir(), "none.jsonl")); err != nil || entries != nil {
		t.Errorf("missing ledger should be empty: %v %v", entries, err)
	}
}

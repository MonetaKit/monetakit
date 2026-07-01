package planfile

import (
	"bytes"
	"os"
	"testing"
)

// TestSchemaInSync ensures the embedded copy used for validation matches the
// canonical schema. Keep in sync with: make sync-schema
func TestSchemaInSync(t *testing.T) {
	embedded, err := os.ReadFile("ir.schema.json")
	if err != nil {
		t.Fatal(err)
	}
	canonical, err := os.ReadFile("../schema/ir.schema.json")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(embedded, canonical) {
		t.Error("planfile/ir.schema.json is out of sync with schema/ir.schema.json (run: make sync-schema)")
	}
}

package planfile

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// TestDecompileRoundTrip: compile -> decompile -> recompile must produce an
// equivalent IR (same plan keys, entitlements, and content hashes).
func TestDecompileRoundTrip(t *testing.T) {
	ir1, err := Compile([]string{"../examples/Planfile"})
	if err != nil {
		t.Fatal(err)
	}
	hcl, err := Decompile(ir1)
	if err != nil {
		t.Fatal(err)
	}

	p := filepath.Join(t.TempDir(), "Planfile")
	if err := os.WriteFile(p, []byte(hcl), 0o644); err != nil {
		t.Fatal(err)
	}
	ir2, err := Compile([]string{p})
	if err != nil {
		t.Fatalf("recompiling decompiled HCL failed: %v\n--- HCL ---\n%s", err, hcl)
	}
	if err := ValidateIR(ir2); err != nil {
		t.Fatalf("decompiled IR is not schema-valid: %v", err)
	}

	if !reflect.DeepEqual(sortedKeys(ir1.Products), sortedKeys(ir2.Products)) {
		t.Fatalf("product keys differ: %v vs %v", sortedKeys(ir1.Products), sortedKeys(ir2.Products))
	}
	for _, k := range sortedKeys(ir1.Products) {
		if h1, h2 := ir1.Products[k].Hash, ir2.Products[k].Hash; h1 != h2 {
			t.Errorf("%s hash differs after round-trip: %s vs %s\nentitlements: %v vs %v",
				k, h1, h2, ir1.Products[k].Entitlements, ir2.Products[k].Entitlements)
		}
	}
}

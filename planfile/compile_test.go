package planfile

import (
	"encoding/json"
	"os"
	"testing"
)

const examplePlanfile = "../examples/Planfile"

// TestCompileExample compiles the flagship Planfile, asserts it is schema-valid,
// and diffs it against a golden IR. Regenerate with: UPDATE_GOLDEN=1 go test ./planfile
func TestCompileExample(t *testing.T) {
	ir, err := Compile([]string{examplePlanfile})
	if err != nil {
		t.Fatalf("compile: %v", err)
	}
	if got := len(ir.Products); got != 4 {
		t.Fatalf("products: want 4, got %d", got)
	}
	if got := len(ir.Features); got != 3 {
		t.Fatalf("features: want 3, got %d", got)
	}

	// schema is the oracle: every compiled IR must validate.
	if err := ValidateIR(ir); err != nil {
		t.Fatalf("compiled IR failed schema validation: %v", err)
	}

	got, err := json.MarshalIndent(ir, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	got = append(got, '\n')

	const golden = "testdata/example.ir.json"
	if os.Getenv("UPDATE_GOLDEN") == "1" {
		if err := os.WriteFile(golden, got, 0o644); err != nil {
			t.Fatal(err)
		}
		t.Log("golden updated")
		return
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatalf("read golden (run UPDATE_GOLDEN=1 to create): %v", err)
	}
	if string(got) != string(want) {
		t.Errorf("IR differs from golden %s (run UPDATE_GOLDEN=1 to update)", golden)
	}
}

// TestCompileReference keeps the annotated reference (docs' source of truth) valid.
func TestCompileReference(t *testing.T) {
	ir, err := Compile([]string{"../examples/reference/Planfile"})
	if err != nil {
		t.Fatalf("reference Planfile does not compile: %v", err)
	}
	if err := ValidateIR(ir); err != nil {
		t.Fatalf("reference Planfile is not schema-valid: %v", err)
	}
}

// TestCompileDeterministic guards the "content hashes must be stable" invariant.
func TestCompileDeterministic(t *testing.T) {
	a, err := Compile([]string{examplePlanfile})
	if err != nil {
		t.Fatal(err)
	}
	b, err := Compile([]string{examplePlanfile})
	if err != nil {
		t.Fatal(err)
	}
	ab, _ := json.Marshal(a)
	bb, _ := json.Marshal(b)
	if string(ab) != string(bb) {
		t.Error("Compile is not deterministic")
	}
}

// TestProviderBindingsPending verifies pre-apply prices bind to their routed PSP
// as pending (id null), resolved to created/unmanaged only at apply time.
func TestProviderBindingsPending(t *testing.T) {
	ir, err := Compile([]string{examplePlanfile})
	if err != nil {
		t.Fatal(err)
	}
	v := ir.Products["free"].Prices["monthly-br"].Versions[0]
	b, ok := v.ProviderIDs["paypal"]
	if !ok {
		t.Fatalf("free/monthly-br (brl) should bind paypal (routing), got %v", v.ProviderIDs)
	}
	if b.Status != "pending" || b.ID != nil {
		t.Errorf("want {pending,nil}, got {%s,%v}", b.Status, b.ID)
	}
}

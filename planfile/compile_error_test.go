package planfile

import (
	"os"
	"path/filepath"
	"testing"
)

func writeTemp(t *testing.T, content string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "Planfile")
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestCompile_badHCL(t *testing.T) {
	p := writeTemp(t, `product "x" { name = }`) // syntax error
	if _, err := Compile([]string{p}); err == nil {
		t.Error("expected a parse error for malformed HCL")
	}
}

func TestValidateIR_invalid(t *testing.T) {
	// A meter feature without aggregation/unit violates the schema.
	ir := IR{
		Version:   1,
		Features:  map[string]Feature{"m": {Key: "feature:m", Hash: "sha256:aa", Type: "meter"}},
		Products:  map[string]Product{},
		Routing:   map[string]string{},
		Providers: map[string]Provider{},
	}
	if err := ValidateIR(ir); err == nil {
		t.Error("expected a schema validation error for a meter without aggregation/unit")
	}
}

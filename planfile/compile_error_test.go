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

// TestCompile_strictKeys: unknown attributes fail loudly instead of being
// silently dropped (which used to compile a wrong, un-metered price).
func TestCompile_strictKeys(t *testing.T) {
	cases := map[string]string{
		"unknown price attr": `
product "api" {
  price "usage" {
    amount    = 0
    currency  = "usd"
    recurring = { interval = "month" }
    metered   = { meter = "requests" }
  }
}
routing { usd = "stripe" }
provider "stripe" { mode = "test" }`,
		"unknown tier key": `
product "api" {
  price "usage" {
    currency   = "usd"
    recurring  = { interval = "month", usage_type = "metered", meter = "m" }
    tiers_mode = "graduated"
    tiers      = [{ up_to = 1000, price = 0 }]
  }
}
routing { usd = "stripe" }
provider "stripe" { mode = "test" }`,
	}
	for name, src := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := Compile([]string{writeTemp(t, src)}); err == nil {
				t.Error("expected an unknown-attribute error")
			}
		})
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

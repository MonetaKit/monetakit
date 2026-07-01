package stripe

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/monetakit/monetakit/core"
	"github.com/monetakit/monetakit/planfile"
	"gopkg.in/dnaeon/go-vcr.v3/recorder"
)

// TestImport_endToEnd replays the recorded Stripe catalog, imports it to an IR,
// decompiles to a Planfile, and asserts the result re-compiles and validates.
func TestImport_endToEnd(t *testing.T) {
	r, err := recorder.NewWithOptions(&recorder.Options{
		CassetteName: "testdata/cassettes/stripe_read",
		Mode:         recorder.ModeReplayOnly,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = r.Stop() }()

	live, err := New(WithHTTPClient(r.GetDefaultClient()), WithBaseURL("https://api.stripe.com"), WithAPIKey("x")).Read()
	if err != nil {
		t.Fatal(err)
	}

	hcl, err := planfile.Decompile(core.ImportIR(live, "stripe"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(hcl, `name       = "Pro Plan"`) {
		t.Errorf("imported HCL should include Pro Plan:\n%s", hcl)
	}

	// The imported Planfile must re-compile and be schema-valid.
	p := filepath.Join(t.TempDir(), "Planfile")
	if err := os.WriteFile(p, []byte(hcl), 0o644); err != nil {
		t.Fatal(err)
	}
	ir, err := planfile.Compile([]string{p})
	if err != nil {
		t.Fatalf("imported Planfile does not compile: %v\n--- HCL ---\n%s", err, hcl)
	}
	if err := planfile.ValidateIR(ir); err != nil {
		t.Fatalf("imported Planfile is not schema-valid: %v", err)
	}
	if len(ir.Products) < 5 {
		t.Errorf("want >=5 imported plans, got %d", len(ir.Products))
	}
}

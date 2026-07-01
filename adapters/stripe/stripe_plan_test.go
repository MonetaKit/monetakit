package stripe

import (
	"testing"

	"github.com/monetakit/monetakit/core"
	"github.com/monetakit/monetakit/planfile"
	"gopkg.in/dnaeon/go-vcr.v3/recorder"
)

// TestPlan_endToEnd exercises the whole chain hermetically: compile the example
// Planfile -> IR, replay the recorded Stripe catalog -> live state, then diff.
func TestPlan_endToEnd(t *testing.T) {
	r, err := recorder.NewWithOptions(&recorder.Options{
		CassetteName: "testdata/cassettes/stripe_read",
		Mode:         recorder.ModeReplayOnly,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = r.Stop() }()

	live, err := New(
		WithHTTPClient(r.GetDefaultClient()),
		WithBaseURL("https://api.stripe.com"),
		WithAPIKey("x"),
	).Read()
	if err != nil {
		t.Fatalf("Read: %v", err)
	}

	ir, err := planfile.Compile([]string{"../../examples/Planfile"})
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}

	byType := map[string][]string{}
	for _, c := range core.Diff("stripe", ir, live).Changes {
		byType[c.Type] = append(byType[c.Type], c.Key)
	}

	// The recorded catalog has an old product tagged pac.key=plan:pro (managed),
	// so plan:pro is matched (update — no recorded hash), while plan:free and
	// plan:enterprise are creates.
	if !contains(byType["update"], "plan:pro") {
		t.Errorf("plan:pro should be an update (managed match); changes=%v", byType)
	}
	if contains(byType["create"], "plan:pro") {
		t.Errorf("plan:pro must not be a create (it is managed)")
	}
	for _, k := range []string{"plan:free", "plan:enterprise"} {
		if !contains(byType["create"], k) {
			t.Errorf("%s should be a create; creates=%v", k, byType["create"])
		}
	}
}

func contains(ss []string, s string) bool {
	for _, x := range ss {
		if x == s {
			return true
		}
	}
	return false
}

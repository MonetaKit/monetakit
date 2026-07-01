package stripe

import (
	"testing"

	"gopkg.in/dnaeon/go-vcr.v3/recorder"
)

// TestRead_vcr is the fidelity layer: it replays recorded Stripe HTTP responses
// so tests exercise real API response shapes. Hermetic — no network, no creds.
//
// To (re)record against Stripe test mode: delete testdata/cassettes/stripe_read.yaml,
// switch Mode to recorder.ModeRecordOnce, export STRIPE_API_KEY, and run.
func TestRead_vcr(t *testing.T) {
	r, err := recorder.NewWithOptions(&recorder.Options{
		CassetteName: "testdata/cassettes/stripe_read",
		Mode:         recorder.ModeReplayOnly,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = r.Stop() }()

	a := New(
		WithHTTPClient(r.GetDefaultClient()),
		WithBaseURL("https://api.stripe.com"),
		WithAPIKey("sk_test_replayed"),
	)
	assertRead(t, a)
}

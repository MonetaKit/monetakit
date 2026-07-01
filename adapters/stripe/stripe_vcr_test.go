package stripe

import (
	"os"
	"testing"

	"gopkg.in/dnaeon/go-vcr.v3/cassette"
	"gopkg.in/dnaeon/go-vcr.v3/recorder"
)

// TestRead_vcr is the fidelity layer: it replays recorded *real* Stripe responses
// so the adapter is exercised against real API response shapes. Hermetic — no
// network, no creds.
//
// Re-record against Stripe test mode:
//
//	rm adapters/stripe/testdata/cassettes/stripe_read.yaml
//	RECORD=1 STRIPE_API_KEY=sk_test_... go test ./adapters/stripe -run TestRead_vcr
func TestRead_vcr(t *testing.T) {
	mode := recorder.ModeReplayOnly
	apiKey := "sk_test_replayed"
	if os.Getenv("RECORD") == "1" {
		mode = recorder.ModeRecordOnce
		apiKey = os.Getenv("STRIPE_API_KEY")
	}

	r, err := recorder.NewWithOptions(&recorder.Options{
		CassetteName: "testdata/cassettes/stripe_read",
		Mode:         mode,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = r.Stop() }()

	// Never persist the bearer token to a committed cassette.
	r.AddHook(func(i *cassette.Interaction) error {
		delete(i.Request.Headers, "Authorization")
		return nil
	}, recorder.AfterCaptureHook)

	a := New(
		WithHTTPClient(r.GetDefaultClient()),
		WithBaseURL("https://api.stripe.com"),
		WithAPIKey(apiKey),
	)
	state, err := a.Read()
	if err != nil {
		t.Fatalf("Read: %v", err)
	}

	// Assert against the demo catalog (created_by=monetakit-demo).
	if len(state.Products) < 5 {
		t.Fatalf("expected >=5 plans from the demo catalog, got %d", len(state.Products))
	}
	pro := findByName(state.Products, "Pro Plan")
	if pro == nil {
		t.Fatalf("no 'Pro Plan' in imported catalog")
	}
	if !hasAmount(*pro, 2900) {
		t.Errorf("Pro Plan should have a $29.00 price; got %v", pro.Prices)
	}
	biz := findByName(state.Products, "Business Plan")
	if biz == nil {
		t.Fatalf("no 'Business Plan' in imported catalog")
	}
	if !hasAmount(*biz, 9900) {
		t.Errorf("Business Plan should have a $99.00 price; got %v", biz.Prices)
	}
}

package stripe

import (
	"testing"

	"github.com/monetakit/monetakit/adapterkit"
	"github.com/monetakit/monetakit/adapterkit/certify"
)

// TestCertify runs the shared adapter certification battery (see
// adapterkit/certify/SCENARIOS.md). The battery is derived from the
// capabilities this adapter declares; testdata/certify_scenarios.json
// supplies the Stripe wire fixtures.
func TestCertify(t *testing.T) {
	certify.Run(t, certify.Target{
		New: func(t testing.TB, baseURL string) adapterkit.PaymentProvider {
			return New(WithBaseURL(baseURL), WithAPIKey("sk_test_certify"))
		},
		ScenariosFile: "testdata/certify_scenarios.json",
	})
}

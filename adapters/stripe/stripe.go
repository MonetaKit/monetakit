// Package stripe is the first-class (tier: core) MonetaKit adapter and the
// reference implementation other adapters mirror. Bundled into the moneta CLI.
package stripe

import (
	"errors"

	"github.com/monetakit/monetakit/adapterkit"
	"github.com/monetakit/monetakit/planfile"
)

type Adapter struct{}

func New() *Adapter { return &Adapter{} }

func (a *Adapter) Name() string { return "stripe" }

func (a *Adapter) Capabilities() adapterkit.Capabilities {
	return adapterkit.Capabilities{
		RecurringEngine:    "native",
		HasCatalog:         true,
		ImmutablePrices:    true,
		UsageMetering:      true,
		NativeEntitlements: true,
		APICreatablePlans:  true,
		TieredPricing:      "full",
		MultiPhase:         true,
	}
}

func (a *Adapter) Charge(token string, amount adapterkit.Money, opts adapterkit.ChargeOpts) (adapterkit.ChargeResult, error) {
	return adapterkit.ChargeResult{}, errTODO
}
func (a *Adapter) Vault(paymentMethod any) (string, error) { return "", errTODO }
func (a *Adapter) Read() (adapterkit.CanonicalState, error) {
	return adapterkit.CanonicalState{}, errTODO
}
func (a *Adapter) Diff(desired planfile.IR, live adapterkit.CanonicalState) adapterkit.Plan {
	return adapterkit.Plan{Provider: "stripe"}
}
func (a *Adapter) Apply(plan adapterkit.Plan) (adapterkit.ApplyResult, error) {
	return adapterkit.ApplyResult{}, errTODO
}

var errTODO = errors.New("stripe: not implemented")

// Compile-time proof the adapter satisfies the contract.
var _ adapterkit.PaymentProvider = (*Adapter)(nil)

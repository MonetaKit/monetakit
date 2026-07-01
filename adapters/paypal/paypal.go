// Package paypal is an official-tier MonetaKit adapter (installed on demand).
package paypal

import (
	"errors"

	"github.com/monetakit/monetakit/adapterkit"
	"github.com/monetakit/monetakit/planfile"
)

type Adapter struct{}

func New() *Adapter { return &Adapter{} }

func (a *Adapter) Name() string { return "paypal" }

func (a *Adapter) Capabilities() adapterkit.Capabilities {
	return adapterkit.Capabilities{
		RecurringEngine:    "native",
		HasCatalog:         true,
		ImmutablePrices:    false,
		UsageMetering:      false,
		NativeEntitlements: false,
		APICreatablePlans:  true,
		TieredPricing:      "limited",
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
	return adapterkit.Plan{Provider: "paypal"}
}
func (a *Adapter) Apply(desired planfile.IR, live adapterkit.CanonicalState, plan adapterkit.Plan) (adapterkit.ApplyResult, error) {
	return adapterkit.ApplyResult{}, errTODO
}

var errTODO = errors.New("paypal: not implemented")

var _ adapterkit.PaymentProvider = (*Adapter)(nil)

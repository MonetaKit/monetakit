package promptpay

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"

	"github.com/monetakit/monetakit/adapterkit"
	"github.com/monetakit/monetakit/planfile"
)

// Adapter accepts one-time PromptPay payments. It holds the merchant proxy that
// receives the money; Charge turns an amount into a scannable QR.
type Adapter struct {
	proxyType ProxyType
	proxy     string
}

// Option configures an Adapter.
type Option func(*Adapter)

// WithProxy sets the merchant PromptPay account that receives payment.
func WithProxy(t ProxyType, v string) Option {
	return func(a *Adapter) { a.proxyType = t; a.proxy = v }
}

func New(opts ...Option) *Adapter {
	a := &Adapter{}
	for _, o := range opts {
		o(a)
	}
	return a
}

func (a *Adapter) Name() string { return "promptpay" }

// Capabilities: PromptPay is a push, catalog-less rail with no native recurring
// engine — Negotiate() therefore forces self-managed for any managed product.
func (a *Adapter) Capabilities() adapterkit.Capabilities {
	return adapterkit.Capabilities{
		RecurringEngine:    "none",
		HasCatalog:         false,
		ImmutablePrices:    false,
		UsageMetering:      false,
		NativeEntitlements: false,
		APICreatablePlans:  false,
		TieredPricing:      "none",
		MultiPhase:         false,
	}
}

// Charge builds a one-time PromptPay QR for `amount` (THB, satang) against the
// merchant proxy. The payment is push: it returns Status "pending" with the QR
// in Action; a later "paid" webhook (ParseWebhook) confirms settlement. token
// is the caller's customer reference — recorded via the deterministic ref, not
// pulled (PromptPay has nothing to pull).
//
// The returned ProviderRef is derived from the idempotency key and is
// INDEPENDENT of the acquirer's webhook PaymentRef — do not assume they are
// equal until the acquirer-wiring slice threads a shared merchant reference.
// When IdempotencyKey is empty, the ref is derived from token|amount|currency,
// so two identical one-time charges to the same customer collapse to the same
// ref. This is a push provider: although it structurally satisfies
// engine.Gateway, it must NOT be used as an off-session engine.Gateway — a
// "pending" QR charge is not a settled pull.
func (a *Adapter) Charge(token string, amount adapterkit.Money, opts adapterkit.ChargeOpts) (adapterkit.ChargeResult, error) {
	if amount.Currency != "thb" {
		return adapterkit.ChargeResult{}, fmt.Errorf("promptpay: only thb supported, got %q", amount.Currency)
	}
	payload, err := QR(a.proxyType, a.proxy, amount.Amount)
	if err != nil {
		return adapterkit.ChargeResult{}, err
	}
	key := opts.IdempotencyKey
	if key == "" {
		key = fmt.Sprintf("%s|%d|%s", token, amount.Amount, amount.Currency)
	}
	sum := sha256.Sum256([]byte(key))
	return adapterkit.ChargeResult{
		Status:      "pending",
		ProviderRef: "pp_" + hex.EncodeToString(sum[:])[:12],
		Action:      &adapterkit.ChargeAction{Type: "promptpay_qr", Value: payload},
	}, nil
}

// Vault is unsupported: a one-time PromptPay payment has no saved instrument.
func (a *Adapter) Vault(paymentMethod any) (string, error) {
	return "", errors.New("promptpay: vaulting not supported (one-time push payments)")
}

// Catalog reconcile is a no-op: PromptPay has no catalog (HasCatalog=false).
func (a *Adapter) Read() (adapterkit.CanonicalState, error) {
	return adapterkit.CanonicalState{}, nil
}
func (a *Adapter) Diff(desired planfile.IR, live adapterkit.CanonicalState) adapterkit.Plan {
	return adapterkit.Plan{Provider: "promptpay"}
}
func (a *Adapter) Apply(desired planfile.IR, live adapterkit.CanonicalState, plan adapterkit.Plan) (adapterkit.ApplyResult, error) {
	return adapterkit.ApplyResult{}, nil
}

var _ adapterkit.PaymentProvider = (*Adapter)(nil)

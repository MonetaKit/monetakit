// Package adapterkit is the stable contract every PSP adapter implements —
// first-class (core/official) and community alike. It also hosts the conformance
// harness. Adapters run in-process with the engine/CLI, so they are Go.
package adapterkit

import (
	"fmt"

	"github.com/monetakit/monetakit/planfile"
)

// Capabilities declares what a PSP type supports. Mirrors
// schema/capabilities.schema.json. recurringEngine=none forces self-managed.
type Capabilities struct {
	RecurringEngine    string `json:"recurringEngine"` // native | none
	HasCatalog         bool   `json:"hasCatalog"`      // false => providerIds always unmanaged
	ImmutablePrices    bool   `json:"immutablePrices"`
	UsageMetering      bool   `json:"usageMetering"`
	NativeEntitlements bool   `json:"nativeEntitlements"`
	APICreatablePlans  bool   `json:"apiCreatablePlans"`
	TieredPricing      string `json:"tieredPricing"` // full | limited | none
	MultiPhase         bool   `json:"multiPhase"`

	// MaxIntervalCount declares, per supported billing interval, the maximum
	// interval_count this PSP accepts. Keys = supported intervals; values = the
	// count cap (e.g. Stripe {month:12, year:1} => interval x count <= 1 year).
	// A nil/empty map means "no interval constraints declared" (checks skipped).
	MaxIntervalCount map[planfile.Interval]int `json:"maxIntervalCount,omitempty"`

	// Currencies declares the currencies this PSP accepts (lowercase ISO 4217
	// keys) and, per currency, bounds on a single charge. Like
	// MaxIntervalCount, a nil/empty map means "no currency constraints
	// declared" (checks skipped).
	Currencies map[string]CurrencyLimit `json:"currencies,omitempty"`

	// ChargeModes declares how money moves on this rail: "pull" (off-session
	// charge of a vaulted instrument) and/or "push" (payer-initiated — Charge
	// returns pending plus a next Action). Empty means undeclared.
	ChargeModes []string `json:"chargeModes,omitempty"`
}

// CurrencyLimit bounds a single charge in the smallest currency unit. A zero
// value means "unbounded on that side". Negative values and Min > Max are
// invalid declarations — schema validation (minimum: 0) and the certify
// harness's CAP-ENUM law reject them at adapter-authorship time; Negotiate
// assumes declarations are sane and does not re-lint them per plan.
type CurrencyLimit struct {
	Min int64 `json:"min,omitempty"`
	Max int64 `json:"max,omitempty"`
}

// Money is the layer-1 primitive unit.
type Money struct {
	Amount   int64  `json:"amount"` // smallest currency unit (matches rating's int64)
	Currency string `json:"currency"`
}

type ChargeOpts struct {
	IdempotencyKey string `json:"idempotencyKey"` // `${subscription}:${periodStart}:${attempt}` (pinned by conformance/engine)
	Description    string `json:"description,omitempty"`
}

// ChargeAction is a push PSP's next step for the payer — e.g. a PromptPay QR to
// scan — when a charge settles asynchronously (Status "pending") instead of
// pulling from a saved method. Card PSPs leave ChargeResult.Action nil.
type ChargeAction struct {
	Type  string `json:"type"`  // e.g. "promptpay_qr"
	Value string `json:"value"` // the payload: QR string / payment URL
}

type ChargeResult struct {
	Status      string        `json:"status"` // succeeded | failed | pending (async callback)
	ProviderRef string        `json:"providerRef"`
	Action      *ChargeAction `json:"action,omitempty"` // set by push PSPs (PromptPay QR / link)
}

type PlanChange struct {
	Key                   string `json:"key"`
	Type                  string `json:"type"` // create | update | new_version | archive | noop
	Provider              string `json:"provider"`
	Detail                string `json:"detail"`
	RequiresMigration     bool   `json:"requiresMigration,omitempty"`
	AffectedSubscriptions int    `json:"affectedSubscriptions,omitempty"`
}

type Plan struct {
	Provider string       `json:"provider"`
	Changes  []PlanChange `json:"changes"`
}

type ApplyResult struct {
	Applied     []PlanChange      `json:"applied"`
	ProviderIDs map[string]string `json:"providerIds"`
	Migrations  []Migration       `json:"migrations,omitempty"`
}

// Migration records an immutable price version bump: the old object is retained
// for existing subscribers (grandfather) while new customers get the new one.
type Migration struct {
	Key    string `json:"key"`
	FromID string `json:"fromId"`
	ToID   string `json:"toId"`
	Policy string `json:"policy"` // grandfather (default)
}

// CanonicalState is the live catalog read back from a PSP, in IR terms.
type CanonicalState struct {
	Products map[string]planfile.Product `json:"products"`
	Features map[string]planfile.Feature `json:"features"`

	// Managed maps a MonetaKit logical key (pac.key metadata) to the live object
	// we manage on this PSP. Built from provider metadata; the basis for Diff
	// (objects without pac.managed are unmanaged and ignored).
	Managed map[string]ManagedRef `json:"managed,omitempty"`
}

// ManagedRef is a live provider object we manage: its id, content hash
// (pac.hash) and version (pac.version), used to detect create / update / drift
// and to mint the next immutable price version.
type ManagedRef struct {
	ID      string `json:"id"`
	Hash    string `json:"hash"`
	Version int    `json:"version,omitempty"`
}

// UsageEvent is a single metered-usage report for a customer.
type UsageEvent struct {
	Feature    string `json:"feature"`              // meter-type feature (short name)
	Customer   string `json:"customer"`             // PSP customer id
	Quantity   int    `json:"quantity"`             // amount of usage
	Identifier string `json:"identifier,omitempty"` // idempotency / dedup key
	Timestamp  int64  `json:"timestamp,omitempty"`  // unix seconds; 0 = now
}

// UsageReporter is an optional capability: adapters that support usage metering
// implement it. Callers type-assert (not every PSP meters), so it stays off the
// core PaymentProvider interface.
type UsageReporter interface {
	ReportUsage(events []UsageEvent) error
}

// WebhookEvent is a PSP webhook normalized to MonetaKit terms — enough for an app
// to update its own subscriptions table. PriceKey is our logical key (resolved
// from the price's pac.key metadata) when the PSP includes it.
type WebhookEvent struct {
	Type           string `json:"type"` // subscribed | updated | canceled | payment_failed | paid | ignored
	Raw            string `json:"raw"`  // original PSP event type
	Customer       string `json:"customer,omitempty"`
	SubscriptionID string `json:"subscriptionId,omitempty"`
	PriceKey       string `json:"priceKey,omitempty"`

	// One-time inbound payment — set only when Type is "paid" (push rails
	// like PromptPay). Amount is int64 in the smallest currency unit,
	// matching Money. Adapters MUST set PaymentRef, Amount and Currency
	// together; consumers treat a paid event missing any of them as invalid.
	PaymentRef string `json:"paymentRef,omitempty"`
	Amount     int64  `json:"amount,omitempty"`
	Currency   string `json:"currency,omitempty"`
}

// WebhookParser verifies a PSP webhook's signature and normalizes it. Optional —
// callers type-assert. Signature verification is security-critical, so adapters
// should use the PSP's official verification (e.g. stripe-go/webhook), never roll
// their own crypto.
type WebhookParser interface {
	ParseWebhook(payload []byte, signature, secret string) (WebhookEvent, error)
}

// Drift is an out-of-band change to a managed catalog object, detected from a
// catalog webhook (product/price updated/deleted) compared against the lock.
type Drift struct {
	Kind     string `json:"kind"`             // none | display | structural | unmanaged
	Key      string `json:"key,omitempty"`    // logical pac.key of the managed object
	Object   string `json:"object,omitempty"` // PSP object id
	Field    string `json:"field,omitempty"`  // name | active | deleted | existence
	Expected string `json:"expected,omitempty"`
	Actual   string `json:"actual,omitempty"`
	Detail   string `json:"detail,omitempty"`
}

// DriftDetector inspects a catalog webhook and reports out-of-band changes to
// managed objects. display drift is tolerable (a dashboard rename); structural
// drift (archive/delete out of band) warrants a warning. Optional — type-assert.
type DriftDetector interface {
	DetectDrift(payload []byte, signature, secret string, lock planfile.IR) (Drift, error)
}

// SubscriptionCounter reports how many active subscriptions ride on a live price
// — the major-impact indicator for a new_version or archive change (MonetaKit's
// analog of Terraform's "forces replacement"). Optional — type-assert.
type SubscriptionCounter interface {
	CountActiveSubscriptions(priceID string) (int, error)
}

// PaymentProvider is implemented by every adapter. Don't freeze this interface
// until a second PSP (PayPal) has forced out the Stripe-isms (Rule of Three).
type PaymentProvider interface {
	Name() string
	Capabilities() Capabilities

	// Layer 1: money movement (every PSP has this).
	Charge(token string, amount Money, opts ChargeOpts) (ChargeResult, error)
	Vault(paymentMethod any) (token string, err error)

	// Catalog reconcile (delegated only; self-managed PSPs are mostly no-ops).
	Read() (CanonicalState, error)
	Diff(desired planfile.IR, live CanonicalState) Plan
	Apply(desired planfile.IR, live CanonicalState, plan Plan) (ApplyResult, error)
}

// Negotiate checks, at plan-time, that the IR only uses capabilities the target
// supports — failing loudly here instead of mid-apply. Empty slice => OK.
func Negotiate(ir planfile.IR, p PaymentProvider) []string {
	var problems []string
	caps := p.Capabilities()
	for key, product := range ir.Products {
		if product.ManagedBy == "provider" && caps.RecurringEngine == "none" {
			problems = append(problems, fmt.Sprintf("%s: managedBy=provider, but %s has no recurring engine (self-managed only)", key, p.Name()))
		}
		if len(caps.MaxIntervalCount) == 0 {
			continue // PSP declared no interval constraints
		}
		for label, lp := range product.Prices {
			if lp.Recurring == nil {
				continue
			}
			count := lp.Recurring.Count
			if count == 0 {
				count = 1
			}
			max, ok := caps.MaxIntervalCount[lp.Recurring.Interval]
			if !ok {
				problems = append(problems, fmt.Sprintf("%s/%s: %s doesn't support %q billing intervals", key, label, p.Name(), lp.Recurring.Interval))
			} else if count > max {
				problems = append(problems, fmt.Sprintf("%s/%s: %s caps %q interval_count at %d (got %d)", key, label, p.Name(), lp.Recurring.Interval, max, count))
			}
		}
	}
	problems = append(problems, negotiateCurrencies(ir, p.Name(), caps)...)
	return problems
}

// negotiateCurrencies checks, for the prices ROUTED TO this provider, that the
// currency is one the PSP declared and the current plain amount sits inside
// its declared single-charge bounds. Tiered / fractional-decimal versions are
// skipped (their charge amounts are usage-dependent), as are retained/archived
// versions (existing subscribers were accepted under the old rules).
func negotiateCurrencies(ir planfile.IR, provider string, caps Capabilities) []string {
	if len(caps.Currencies) == 0 {
		return nil // no currency constraints declared
	}
	var problems []string
	for key, product := range ir.Products {
		for label, lp := range product.Prices {
			if ir.Routing[lp.Currency] != provider {
				continue // routed elsewhere; unrouted prices bind to no provider and
				// deploy nowhere, so no provider owns their checks (#5 tracks
				// surfacing them at compile/plan time)
			}
			lim, ok := caps.Currencies[lp.Currency]
			if !ok {
				problems = append(problems, fmt.Sprintf("%s/%s: %s does not support currency %q", key, label, provider, lp.Currency))
				continue
			}
			for _, ver := range lp.Versions {
				if ver.Status != "current" || len(ver.Tiers) > 0 || ver.AmountDecimal != "" {
					continue
				}
				if lim.Min > 0 && int64(ver.Amount) < lim.Min {
					problems = append(problems, fmt.Sprintf("%s/%s: %s is below %s's minimum charge of %s", key, label, planfile.FormatAmount(int64(ver.Amount), lp.Currency), provider, planfile.FormatAmount(lim.Min, lp.Currency)))
				}
				if lim.Max > 0 && int64(ver.Amount) > lim.Max {
					problems = append(problems, fmt.Sprintf("%s/%s: %s exceeds %s's maximum charge of %s", key, label, planfile.FormatAmount(int64(ver.Amount), lp.Currency), provider, planfile.FormatAmount(lim.Max, lp.Currency)))
				}
			}
		}
	}
	return problems
}

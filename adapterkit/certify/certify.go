// Package certify is the adapter certification harness: a capability-driven
// battery every PaymentProvider must pass. Adapter authors do not write these
// tests — they import the harness, hand it a factory and a scenarios file, and
// the battery is DERIVED from the capabilities the adapter declares:
//
//	func TestCertify(t *testing.T) {
//		certify.Run(t, certify.Target{
//			New: func(t testing.TB, baseURL string) adapterkit.PaymentProvider {
//				return myadapter.New(myadapter.WithBaseURL(baseURL))
//			},
//			ScenariosFile: "testdata/certify_scenarios.json",
//		})
//	}
//
// The scenarios file supplies the PSP-specific wire fixtures (canned responses
// per named scenario); the INVARIANTS each scenario must satisfy are owned by
// the harness — see SCENARIOS.md for the catalog and which scenarios are
// required for which declared capabilities.
package certify

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/monetakit/monetakit/adapterkit"
	"github.com/monetakit/monetakit/planfile"
)

// Target describes the adapter under certification.
type Target struct {
	// New returns a provider wired to baseURL (a harness-owned test server).
	// Credentials should be test stubs; nothing hits a real PSP.
	New func(t testing.TB, baseURL string) adapterkit.PaymentProvider
	// ScenariosFile is the adapter's wire-fixture file (see SCENARIOS.md).
	ScenariosFile string
}

// ChargeFixture is a scenario's Charge input.
type ChargeFixture struct {
	Token          string `json:"token"`
	Amount         int64  `json:"amount"`
	Currency       string `json:"currency"`
	IdempotencyKey string `json:"idempotencyKey"`
	Description    string `json:"description,omitempty"`
}

// WebhookFixture is a scenario's ParseWebhook input.
type WebhookFixture struct {
	Payload   json.RawMessage `json:"payload"`
	Signature string          `json:"signature,omitempty"`
	Secret    string          `json:"secret,omitempty"`
}

// Response is one canned PSP response, keyed by request path.
type Response struct {
	Status int             `json:"status"`
	Body   json.RawMessage `json:"body"`
}

// Scenario is one named wire fixture. Exactly one of Charge/Webhook is set.
type Scenario struct {
	ID        string              `json:"id"`
	Charge    *ChargeFixture      `json:"charge,omitempty"`
	Webhook   *WebhookFixture     `json:"webhook,omitempty"`
	Responses map[string]Response `json:"responses,omitempty"`
}

// Violation is one broken certification law.
type Violation struct {
	Law string
	Msg string
}

func (v Violation) String() string { return v.Law + ": " + v.Msg }

func violate(law, format string, args ...any) Violation {
	return Violation{Law: law, Msg: fmt.Sprintf(format, args...)}
}

// Run executes the full battery and reports every violation as a test error.
func Run(t *testing.T, target Target) {
	t.Helper()
	scenarios, err := loadScenarios(target.ScenariosFile)
	if err != nil {
		t.Fatalf("certify: %v", err)
	}
	for _, v := range Check(t, target, scenarios) {
		t.Errorf("certify %s", v)
	}
}

// Check runs every law and returns the violations (Run's testable core).
func Check(t testing.TB, target Target, scenarios []Scenario) []Violation {
	// A provider for the wire-free laws: any request is a violation by
	// construction (the server always 500s and records the hit).
	var strayCalls int
	dead := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		strayCalls++
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer dead.Close()
	p := target.New(t, dead.URL)
	caps := p.Capabilities()

	var vs []Violation
	vs = append(vs, lawCapabilities(caps)...)
	vs = append(vs, lawUsageCoherence(p, caps)...)
	vs = append(vs, lawCatalogNoop(p, caps)...)
	vs = append(vs, lawWebhookFailClosed(p)...)
	vs = append(vs, lawScenarioCoverage(caps, scenarios)...)
	for _, sc := range scenarios {
		vs = append(vs, runScenario(t, target, sc)...)
	}
	vs = append(vs, lawUnsupportedCurrency(t, target, caps, scenarios)...)
	if strayCalls > 0 {
		vs = append(vs, violate("NET-QUIET", "wire-free laws (capabilities/catalog/webhook) made %d network call(s)", strayCalls))
	}
	return vs
}

func loadScenarios(path string) ([]Scenario, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var doc struct {
		Scenarios []Scenario `json:"scenarios"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return doc.Scenarios, nil
}

// --- Static laws ---

// CAP-ENUM: declared capabilities use the schema's vocabulary.
func lawCapabilities(caps adapterkit.Capabilities) []Violation {
	var vs []Violation
	if caps.RecurringEngine != "native" && caps.RecurringEngine != "none" {
		vs = append(vs, violate("CAP-ENUM", "recurringEngine %q is not native|none", caps.RecurringEngine))
	}
	switch caps.TieredPricing {
	case "full", "limited", "none":
	default:
		vs = append(vs, violate("CAP-ENUM", "tieredPricing %q is not full|limited|none", caps.TieredPricing))
	}
	seen := map[string]bool{}
	for _, m := range caps.ChargeModes {
		if m != "pull" && m != "push" {
			vs = append(vs, violate("CAP-ENUM", "chargeModes entry %q is not pull|push", m))
		}
		if seen[m] {
			vs = append(vs, violate("CAP-ENUM", "chargeModes entry %q is duplicated", m))
		}
		seen[m] = true
	}
	for cur, lim := range caps.Currencies {
		if len(cur) != 3 || cur != lower(cur) {
			vs = append(vs, violate("CAP-ENUM", "currency key %q is not lowercase ISO 4217", cur))
		}
		if lim.Min < 0 || lim.Max < 0 || (lim.Min > 0 && lim.Max > 0 && lim.Min > lim.Max) {
			vs = append(vs, violate("CAP-ENUM", "currency %q has impossible bounds min=%d max=%d", cur, lim.Min, lim.Max))
		}
	}
	return vs
}

func lower(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] = c + 'a' - 'A'
		}
	}
	return string(b)
}

// CAP-USAGE: usageMetering and the UsageReporter interface agree.
func lawUsageCoherence(p adapterkit.PaymentProvider, caps adapterkit.Capabilities) []Violation {
	_, implements := p.(adapterkit.UsageReporter)
	switch {
	case caps.UsageMetering && !implements:
		return []Violation{violate("CAP-USAGE", "usageMetering declared but UsageReporter is not implemented")}
	case !caps.UsageMetering && implements:
		return []Violation{violate("CAP-USAGE", "UsageReporter implemented but usageMetering is not declared — a silent capability is worse than a missing one")}
	}
	return nil
}

// CAT-NOOP: a catalog-less PSP's Read/Diff are true no-ops — empty state, no
// error, no changes, no network.
func lawCatalogNoop(p adapterkit.PaymentProvider, caps adapterkit.Capabilities) []Violation {
	if caps.HasCatalog {
		return nil // catalog laws are exercised by the adapter's own apply tests (v1)
	}
	var vs []Violation
	state, err := p.Read()
	if err != nil {
		vs = append(vs, violate("CAT-NOOP", "hasCatalog=false but Read errored: %v", err))
	}
	if len(state.Products) != 0 || len(state.Features) != 0 || len(state.Managed) != 0 {
		vs = append(vs, violate("CAT-NOOP", "hasCatalog=false but Read returned a non-empty state"))
	}
	plan := p.Diff(planfile.IR{}, state)
	if len(plan.Changes) != 0 {
		vs = append(vs, violate("CAT-NOOP", "hasCatalog=false but Diff produced %d change(s)", len(plan.Changes)))
	}
	return vs
}

// WHK-CLOSED: a webhook parser given an unverifiable signature/secret must
// error — for signed rails because verification fails, for unsigned rails
// because there is nothing to verify against. Silence is the only wrong answer.
func lawWebhookFailClosed(p adapterkit.PaymentProvider) []Violation {
	parser, ok := p.(adapterkit.WebhookParser)
	if !ok {
		return nil
	}
	if _, err := parser.ParseWebhook([]byte(`{}`), "certify-bogus-signature", "certify-bogus-secret"); err == nil {
		return []Violation{violate("WHK-CLOSED", "ParseWebhook accepted a bogus signature/secret without error")}
	}
	return nil
}

// SCN-REQUIRED: the fixture file covers every scenario the declared
// capabilities demand. This list IS the adapter author's checklist.
func lawScenarioCoverage(caps adapterkit.Capabilities, scenarios []Scenario) []Violation {
	present := map[string]bool{}
	var vs []Violation
	for _, sc := range scenarios {
		if present[sc.ID] {
			vs = append(vs, violate("SCN-REQUIRED", "scenario %s is duplicated", sc.ID))
		}
		present[sc.ID] = true
	}
	for _, id := range RequiredScenarios(caps) {
		if !present[id] {
			vs = append(vs, violate("SCN-REQUIRED", "missing required scenario %s (see adapterkit/certify/SCENARIOS.md)", id))
		}
	}
	return vs
}

// RequiredScenarios derives the mandatory fixture list from the declared
// capabilities.
func RequiredScenarios(caps adapterkit.Capabilities) []string {
	req := []string{"CHG-01", "CHG-03", "CHG-04"}
	for _, m := range caps.ChargeModes {
		if m == "push" {
			req = append(req, "PSH-01")
		}
	}
	return req
}

// --- Scenario execution ---

// runScenario replays one fixture and asserts the harness-owned invariants.
// Malformed fixtures fail loudly — a certification harness never guesses.
func runScenario(t testing.TB, target Target, sc Scenario) []Violation {
	if sc.ID == "" {
		return []Violation{violate("SCN-INVALID", "scenario with an empty id")}
	}
	if sc.Charge != nil && sc.Webhook != nil {
		return []Violation{violate(sc.ID, "scenario sets both charge and webhook fixtures — exactly one")}
	}
	switch {
	case sc.Charge != nil:
		return runChargeScenario(t, target, sc)
	case sc.Webhook != nil:
		return runWebhookScenario(t, target, sc)
	}
	return []Violation{violate(sc.ID, "scenario has neither charge nor webhook fixture")}
}

func runChargeScenario(t testing.TB, target Target, sc Scenario) []Violation {
	res, err, _ := chargeAgainst(t, target, sc.Responses, *sc.Charge)
	v := func(format string, args ...any) []Violation {
		return []Violation{violate(sc.ID, format, args...)}
	}
	assertOutcome := func(status string) []Violation {
		if err != nil {
			return v("want ChargeResult %q, got error: %v", status, err)
		}
		if res.Status != status {
			return v("status = %q, want %q", res.Status, status)
		}
		return nil
	}
	switch sc.ID {
	case "CHG-01":
		if vs := assertOutcome("succeeded"); vs != nil {
			return vs
		}
		if res.ProviderRef == "" {
			return v("succeeded charge must carry a providerRef")
		}
	case "CHG-02":
		return assertOutcome("pending")
	case "CHG-03":
		// The dunning/retry split: a business decline is a RESULT, not an error.
		if vs := assertOutcome("failed"); vs != nil {
			return vs
		}
	case "CHG-04":
		if err == nil {
			return v("a transport-class failure must be an error (lease retry), got result %+v", res)
		}
	case "PSH-01":
		if vs := assertOutcome("pending"); vs != nil {
			return vs
		}
		if res.Action == nil || res.Action.Type == "" || res.Action.Value == "" {
			return v("push charge must carry a populated Action, got %+v", res.Action)
		}
	default:
		return v("unknown charge scenario id (see SCENARIOS.md)")
	}
	return nil
}

func runWebhookScenario(t testing.TB, target Target, sc Scenario) []Violation {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()
	p := target.New(t, srv.URL)
	parser, ok := p.(adapterkit.WebhookParser)
	if !ok {
		return []Violation{violate(sc.ID, "webhook scenario supplied but WebhookParser is not implemented")}
	}
	ev, err := parser.ParseWebhook(sc.Webhook.Payload, sc.Webhook.Signature, sc.Webhook.Secret)
	v := func(format string, args ...any) []Violation {
		return []Violation{violate(sc.ID, format, args...)}
	}
	switch sc.ID {
	case "WHK-PAID":
		if err != nil {
			return v("parse: %v", err)
		}
		if ev.Type != "paid" {
			return v("type = %q, want paid", ev.Type)
		}
		// The adapterkit invariant: the paid triple travels together.
		if ev.PaymentRef == "" || ev.Amount <= 0 || ev.Currency == "" {
			return v("paid event must set paymentRef+amount+currency together, got %+v", ev)
		}
	case "WHK-IGNORED":
		if err != nil {
			return v("an unrecognized event must normalize to ignored, not error: %v", err)
		}
		if ev.Type != "ignored" {
			return v("type = %q, want ignored", ev.Type)
		}
	default:
		return v("unknown webhook scenario id (see SCENARIOS.md)")
	}
	return nil
}

// CUR-REJECT: with Currencies declared, an undeclared currency is rejected
// before any wire call. Reuses CHG-01's inputs with a bogus currency.
func lawUnsupportedCurrency(t testing.TB, target Target, caps adapterkit.Capabilities, scenarios []Scenario) []Violation {
	if len(caps.Currencies) == 0 {
		return nil
	}
	var base *ChargeFixture
	for _, sc := range scenarios {
		if sc.ID == "CHG-01" && sc.Charge != nil {
			base = sc.Charge
			break
		}
	}
	if base == nil {
		return nil // SCN-REQUIRED already flags the missing CHG-01
	}
	fx := *base
	fx.Currency = undeclaredCurrency(caps)
	res, err, calls := chargeAgainst(t, target, nil, fx)
	var vs []Violation
	if err == nil {
		vs = append(vs, violate("CUR-REJECT", "charge in undeclared currency %q returned %+v, want error", fx.Currency, res))
	}
	if calls > 0 {
		vs = append(vs, violate("CUR-REJECT", "charge in undeclared currency hit the wire %d time(s); reject before the network", calls))
	}
	return vs
}

// undeclaredCurrency returns a 3-letter code guaranteed absent from
// caps.Currencies (no assumption that any particular code, "xxx" included,
// went undeclared).
func undeclaredCurrency(caps adapterkit.Capabilities) string {
	for a := 'a'; a <= 'z'; a++ {
		for b := 'a'; b <= 'z'; b++ {
			for c := 'a'; c <= 'z'; c++ {
				code := string([]rune{a, b, c})
				if _, ok := caps.Currencies[code]; !ok {
					return code
				}
			}
		}
	}
	return "" // unreachable: 17576 codes cannot all be declared
}

// chargeAgainst runs one Charge against a canned server, returning the result
// and how many wire calls were made.
func chargeAgainst(t testing.TB, target Target, responses map[string]Response, fx ChargeFixture) (adapterkit.ChargeResult, error, int) {
	var calls int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		resp, ok := responses[r.URL.Path]
		if !ok {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(`{"certify":"unexpected path ` + r.URL.Path + `"}`))
			return
		}
		w.WriteHeader(resp.Status)
		_, _ = w.Write(resp.Body)
	}))
	defer srv.Close()
	p := target.New(t, srv.URL)
	res, err := p.Charge(fx.Token, adapterkit.Money{Amount: fx.Amount, Currency: fx.Currency}, adapterkit.ChargeOpts{
		IdempotencyKey: fx.IdempotencyKey,
		Description:    fx.Description,
	})
	return res, err, calls
}

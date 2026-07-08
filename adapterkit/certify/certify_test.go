package certify

import (
	"errors"
	"net/http"
	"testing"

	"github.com/monetakit/monetakit/adapterkit"
	"github.com/monetakit/monetakit/planfile"
)

// fake is a fully programmable provider for exercising every law.
type fake struct {
	caps    adapterkit.Capabilities
	baseURL string
	charge  func(f *fake, token string, m adapterkit.Money, o adapterkit.ChargeOpts) (adapterkit.ChargeResult, error)
	read    func(f *fake) (adapterkit.CanonicalState, error)
}

func (f *fake) Name() string                          { return "fake" }
func (f *fake) Capabilities() adapterkit.Capabilities { return f.caps }
func (f *fake) Vault(any) (string, error)             { return "", errors.New("no") }
func (f *fake) Diff(planfile.IR, adapterkit.CanonicalState) adapterkit.Plan {
	return adapterkit.Plan{Provider: "fake"}
}
func (f *fake) Apply(planfile.IR, adapterkit.CanonicalState, adapterkit.Plan) (adapterkit.ApplyResult, error) {
	return adapterkit.ApplyResult{}, nil
}
func (f *fake) Read() (adapterkit.CanonicalState, error) {
	if f.read != nil {
		return f.read(f)
	}
	return adapterkit.CanonicalState{}, nil
}
func (f *fake) Charge(token string, m adapterkit.Money, o adapterkit.ChargeOpts) (adapterkit.ChargeResult, error) {
	if f.charge != nil {
		return f.charge(f, token, m, o)
	}
	return adapterkit.ChargeResult{}, errors.New("no charge programmed")
}

// fakeUsage adds UsageReporter; fakeParser adds WebhookParser.
type fakeUsage struct{ *fake }

func (fakeUsage) ReportUsage([]adapterkit.UsageEvent) error { return nil }

type fakeParser struct {
	*fake
	parse func(payload []byte, sig, secret string) (adapterkit.WebhookEvent, error)
}

func (p fakeParser) ParseWebhook(payload []byte, sig, secret string) (adapterkit.WebhookEvent, error) {
	return p.parse(payload, sig, secret)
}

func target(p func(baseURL string) adapterkit.PaymentProvider) Target {
	return Target{New: func(t testing.TB, baseURL string) adapterkit.PaymentProvider { return p(baseURL) }}
}

func lawIDs(vs []Violation) []string {
	ids := make([]string, len(vs))
	for i, v := range vs {
		ids[i] = v.Law
	}
	return ids
}

func wantLaws(t *testing.T, vs []Violation, want ...string) {
	t.Helper()
	if len(vs) != len(want) {
		t.Fatalf("violations = %v, want laws %v", vs, want)
	}
	for i, w := range want {
		if vs[i].Law != w {
			t.Errorf("violation[%d] = %v, want law %s", i, vs[i], w)
		}
	}
}

func validCaps() adapterkit.Capabilities {
	return adapterkit.Capabilities{RecurringEngine: "none", TieredPricing: "none"}
}

func TestLawCapabilities(t *testing.T) {
	tests := []struct {
		name string
		caps adapterkit.Capabilities
		want int
	}{
		{"valid minimal", validCaps(), 0},
		{"valid rich", adapterkit.Capabilities{
			RecurringEngine: "native", TieredPricing: "full",
			ChargeModes: []string{"pull", "push"},
			Currencies:  map[string]adapterkit.CurrencyLimit{"jpy": {Min: 50, Max: 500000}},
		}, 0},
		{"bad recurringEngine", adapterkit.Capabilities{RecurringEngine: "sometimes", TieredPricing: "none"}, 1},
		{"bad tieredPricing", adapterkit.Capabilities{RecurringEngine: "none", TieredPricing: "lots"}, 1},
		{"bad charge mode", withModes(validCaps(), "pull", "teleport"), 1},
		{"duplicate charge mode", withModes(validCaps(), "pull", "pull"), 1},
		{"uppercase currency key", withCurrency(validCaps(), "JPY", adapterkit.CurrencyLimit{}), 1},
		{"min above max", withCurrency(validCaps(), "usd", adapterkit.CurrencyLimit{Min: 100, Max: 50}), 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if vs := lawCapabilities(tt.caps); len(vs) != tt.want {
				t.Errorf("violations = %v, want %d", vs, tt.want)
			}
		})
	}
}

func withModes(c adapterkit.Capabilities, modes ...string) adapterkit.Capabilities {
	c.ChargeModes = modes
	return c
}

func withCurrency(c adapterkit.Capabilities, cur string, lim adapterkit.CurrencyLimit) adapterkit.Capabilities {
	c.Currencies = map[string]adapterkit.CurrencyLimit{cur: lim}
	return c
}

func TestLawUsageCoherence(t *testing.T) {
	base := &fake{caps: validCaps()}
	metered := &fake{caps: adapterkit.Capabilities{RecurringEngine: "none", TieredPricing: "none", UsageMetering: true}}

	wantLaws(t, lawUsageCoherence(metered, metered.caps), "CAP-USAGE")      // declared, not implemented
	wantLaws(t, lawUsageCoherence(fakeUsage{base}, base.caps), "CAP-USAGE") // implemented, not declared
	wantLaws(t, lawUsageCoherence(base, base.caps))                         // neither
	wantLaws(t, lawUsageCoherence(fakeUsage{metered}, metered.caps))        // both
}

func TestLawCatalogNoop(t *testing.T) {
	catalogful := validCaps()
	catalogful.HasCatalog = true
	wantLaws(t, lawCatalogNoop(&fake{caps: catalogful}, catalogful)) // skipped

	clean := &fake{caps: validCaps()}
	wantLaws(t, lawCatalogNoop(clean, clean.caps))

	erroring := &fake{caps: validCaps(), read: func(*fake) (adapterkit.CanonicalState, error) {
		return adapterkit.CanonicalState{}, errors.New("boom")
	}}
	wantLaws(t, lawCatalogNoop(erroring, erroring.caps), "CAT-NOOP")

	nonEmpty := &fake{caps: validCaps(), read: func(*fake) (adapterkit.CanonicalState, error) {
		return adapterkit.CanonicalState{Managed: map[string]adapterkit.ManagedRef{"x": {}}}, nil
	}}
	wantLaws(t, lawCatalogNoop(nonEmpty, nonEmpty.caps), "CAT-NOOP")
}

func TestLawWebhookFailClosed(t *testing.T) {
	wantLaws(t, lawWebhookFailClosed(&fake{caps: validCaps()})) // no parser => skipped

	open := fakeParser{&fake{caps: validCaps()}, func([]byte, string, string) (adapterkit.WebhookEvent, error) {
		return adapterkit.WebhookEvent{Type: "ignored"}, nil // accepts bogus signature
	}}
	wantLaws(t, lawWebhookFailClosed(open), "WHK-CLOSED")

	closed := fakeParser{&fake{caps: validCaps()}, func(_ []byte, sig, secret string) (adapterkit.WebhookEvent, error) {
		if sig != "" || secret != "" {
			return adapterkit.WebhookEvent{}, errors.New("cannot verify")
		}
		return adapterkit.WebhookEvent{Type: "ignored"}, nil
	}}
	wantLaws(t, lawWebhookFailClosed(closed))
}

func TestLawScenarioCoverage(t *testing.T) {
	chg := func(id string) Scenario { return Scenario{ID: id, Charge: &ChargeFixture{}} }

	wantLaws(t, lawScenarioCoverage(validCaps(), []Scenario{chg("CHG-01"), chg("CHG-03"), chg("CHG-04")}))
	wantLaws(t, lawScenarioCoverage(validCaps(), []Scenario{chg("CHG-01"), chg("CHG-03")}), "SCN-REQUIRED") // CHG-04 missing
	wantLaws(t, lawScenarioCoverage(withModes(validCaps(), "push"),
		[]Scenario{chg("CHG-01"), chg("CHG-03"), chg("CHG-04")}), "SCN-REQUIRED") // push demands PSH-01
	wantLaws(t, lawScenarioCoverage(validCaps(),
		[]Scenario{chg("CHG-01"), chg("CHG-01"), chg("CHG-03"), chg("CHG-04")}), "SCN-REQUIRED") // duplicate
}

func chargeReturning(res adapterkit.ChargeResult, err error) func(baseURL string) adapterkit.PaymentProvider {
	return func(string) adapterkit.PaymentProvider {
		return &fake{caps: validCaps(), charge: func(*fake, string, adapterkit.Money, adapterkit.ChargeOpts) (adapterkit.ChargeResult, error) {
			return res, err
		}}
	}
}

func TestRunChargeScenario(t *testing.T) {
	sc := func(id string) Scenario {
		return Scenario{ID: id, Charge: &ChargeFixture{Token: "t", Amount: 1, Currency: "jpy", IdempotencyKey: "k"}}
	}
	ok := adapterkit.ChargeResult{Status: "succeeded", ProviderRef: "ref_1"}

	tests := []struct {
		name string
		sc   Scenario
		res  adapterkit.ChargeResult
		err  error
		want int
	}{
		{"CHG-01 pass", sc("CHG-01"), ok, nil, 0},
		{"CHG-01 wrong status", sc("CHG-01"), adapterkit.ChargeResult{Status: "pending"}, nil, 1},
		{"CHG-01 missing providerRef", sc("CHG-01"), adapterkit.ChargeResult{Status: "succeeded"}, nil, 1},
		{"CHG-02 pass", sc("CHG-02"), adapterkit.ChargeResult{Status: "pending"}, nil, 0},
		{"CHG-03 pass", sc("CHG-03"), adapterkit.ChargeResult{Status: "failed"}, nil, 0},
		{"CHG-03 decline surfaced as error", sc("CHG-03"), adapterkit.ChargeResult{}, errors.New("declined"), 1},
		{"CHG-04 pass", sc("CHG-04"), adapterkit.ChargeResult{}, errors.New("rate limited"), 0},
		{"CHG-04 transport fault swallowed into a result", sc("CHG-04"), adapterkit.ChargeResult{Status: "failed"}, nil, 1},
		{"PSH-01 pass", sc("PSH-01"), adapterkit.ChargeResult{Status: "pending", Action: &adapterkit.ChargeAction{Type: "qr", Value: "https://x"}}, nil, 0},
		{"PSH-01 missing action", sc("PSH-01"), adapterkit.ChargeResult{Status: "pending"}, nil, 1},
		{"unknown id", sc("CHG-99"), ok, nil, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			vs := runScenario(t, target(chargeReturning(tt.res, tt.err)), tt.sc)
			if len(vs) != tt.want {
				t.Errorf("violations = %v, want %d", vs, tt.want)
			}
		})
	}
}

func TestRunWebhookScenario(t *testing.T) {
	whk := func(id string) Scenario {
		return Scenario{ID: id, Webhook: &WebhookFixture{Payload: []byte(`{}`)}}
	}
	parserReturning := func(ev adapterkit.WebhookEvent, err error) func(string) adapterkit.PaymentProvider {
		return func(string) adapterkit.PaymentProvider {
			return fakeParser{&fake{caps: validCaps()}, func([]byte, string, string) (adapterkit.WebhookEvent, error) {
				return ev, err
			}}
		}
	}
	paid := adapterkit.WebhookEvent{Type: "paid", Raw: "x", PaymentRef: "p1", Amount: 100, Currency: "jpy"}

	tests := []struct {
		name string
		sc   Scenario
		p    func(string) adapterkit.PaymentProvider
		want int
	}{
		{"WHK-PAID pass", whk("WHK-PAID"), parserReturning(paid, nil), 0},
		{"WHK-PAID missing currency", whk("WHK-PAID"), parserReturning(adapterkit.WebhookEvent{Type: "paid", PaymentRef: "p1", Amount: 100}, nil), 1},
		{"WHK-IGNORED pass", whk("WHK-IGNORED"), parserReturning(adapterkit.WebhookEvent{Type: "ignored"}, nil), 0},
		{"WHK-IGNORED errored", whk("WHK-IGNORED"), parserReturning(adapterkit.WebhookEvent{}, errors.New("unknown event")), 1},
		{"no parser implemented", whk("WHK-IGNORED"), func(string) adapterkit.PaymentProvider { return &fake{caps: validCaps()} }, 1},
		{"unknown id", whk("WHK-99"), parserReturning(paid, nil), 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			vs := runScenario(t, target(tt.p), tt.sc)
			if len(vs) != tt.want {
				t.Errorf("violations = %v, want %d", vs, tt.want)
			}
		})
	}
}

func TestLawUnsupportedCurrency(t *testing.T) {
	caps := withCurrency(validCaps(), "jpy", adapterkit.CurrencyLimit{})
	scenarios := []Scenario{{ID: "CHG-01", Charge: &ChargeFixture{Token: "t", Amount: 1, Currency: "jpy", IdempotencyKey: "k"}}}

	// Undeclared Currencies => law skipped entirely.
	wantLaws(t, lawUnsupportedCurrency(t, target(func(string) adapterkit.PaymentProvider {
		return &fake{caps: validCaps()}
	}), validCaps(), scenarios))

	// Rejects before the wire => clean.
	pre := func(string) adapterkit.PaymentProvider {
		return &fake{caps: caps, charge: func(_ *fake, _ string, m adapterkit.Money, _ adapterkit.ChargeOpts) (adapterkit.ChargeResult, error) {
			return adapterkit.ChargeResult{}, errors.New("unsupported currency " + m.Currency)
		}}
	}
	wantLaws(t, lawUnsupportedCurrency(t, target(pre), caps, scenarios))

	// Hits the wire first => violation (and errors, so exactly one).
	wired := func(baseURL string) adapterkit.PaymentProvider {
		return &fake{caps: caps, baseURL: baseURL, charge: func(f *fake, _ string, m adapterkit.Money, _ adapterkit.ChargeOpts) (adapterkit.ChargeResult, error) {
			resp, err := http.Get(f.baseURL + "/charge")
			if err == nil {
				resp.Body.Close()
			}
			return adapterkit.ChargeResult{}, errors.New("psp rejected " + m.Currency)
		}}
	}
	wantLaws(t, lawUnsupportedCurrency(t, target(wired), caps, scenarios), "CUR-REJECT")

	// Accepts the bogus currency without error => violation.
	accepting := chargeReturning(adapterkit.ChargeResult{Status: "succeeded", ProviderRef: "r"}, nil)
	acceptingCaps := func(baseURL string) adapterkit.PaymentProvider {
		p := accepting(baseURL).(*fake)
		p.caps = caps
		return p
	}
	wantLaws(t, lawUnsupportedCurrency(t, target(acceptingCaps), caps, scenarios), "CUR-REJECT")
}

func TestNetQuiet(t *testing.T) {
	noisy := func(baseURL string) adapterkit.PaymentProvider {
		return &fake{caps: validCaps(), baseURL: baseURL, read: func(f *fake) (adapterkit.CanonicalState, error) {
			resp, err := http.Get(f.baseURL + "/catalog")
			if err == nil {
				resp.Body.Close()
			}
			return adapterkit.CanonicalState{}, nil
		}}
	}
	scenarios := []Scenario{
		{ID: "CHG-01", Charge: &ChargeFixture{Token: "t", Amount: 1, Currency: "jpy", IdempotencyKey: "k"}},
		{ID: "CHG-03", Charge: &ChargeFixture{Token: "t", Amount: 1, Currency: "jpy", IdempotencyKey: "k"}},
		{ID: "CHG-04", Charge: &ChargeFixture{Token: "t", Amount: 1, Currency: "jpy", IdempotencyKey: "k"}},
	}
	vs := Check(t, target(noisy), scenarios)
	found := false
	for _, v := range vs {
		if v.Law == "NET-QUIET" {
			found = true
		}
	}
	if !found {
		t.Errorf("want a NET-QUIET violation, got %v", vs)
	}
}

// A fully well-behaved fake passes the whole battery with zero violations.
func TestCheckHappyPath(t *testing.T) {
	well := func(string) adapterkit.PaymentProvider {
		return fakeParser{
			&fake{caps: validCaps(), charge: func(_ *fake, token string, m adapterkit.Money, o adapterkit.ChargeOpts) (adapterkit.ChargeResult, error) {
				switch o.IdempotencyKey {
				case "k-ok":
					return adapterkit.ChargeResult{Status: "succeeded", ProviderRef: "r1"}, nil
				case "k-decline":
					return adapterkit.ChargeResult{Status: "failed", ProviderRef: "r2"}, nil
				}
				return adapterkit.ChargeResult{}, errors.New("transport")
			}},
			func(_ []byte, sig, secret string) (adapterkit.WebhookEvent, error) {
				if sig != "" || secret != "" {
					return adapterkit.WebhookEvent{}, errors.New("cannot verify")
				}
				return adapterkit.WebhookEvent{Type: "ignored", Raw: "x"}, nil
			},
		}
	}
	scenarios := []Scenario{
		{ID: "CHG-01", Charge: &ChargeFixture{Token: "t", Amount: 1, Currency: "jpy", IdempotencyKey: "k-ok"}},
		{ID: "CHG-03", Charge: &ChargeFixture{Token: "t", Amount: 1, Currency: "jpy", IdempotencyKey: "k-decline"}},
		{ID: "CHG-04", Charge: &ChargeFixture{Token: "t", Amount: 1, Currency: "jpy", IdempotencyKey: "k-transport"}},
		{ID: "WHK-IGNORED", Webhook: &WebhookFixture{Payload: []byte(`{"type":"unknown"}`)}},
	}
	if vs := Check(t, target(well), scenarios); len(vs) != 0 {
		t.Errorf("well-behaved provider violated: %v", vs)
	}
}

// Malformed fixtures are loud violations, never silent preference.
func TestRunScenarioMalformedFixtures(t *testing.T) {
	tgt := target(chargeReturning(adapterkit.ChargeResult{Status: "succeeded", ProviderRef: "r"}, nil))

	vs := runScenario(t, tgt, Scenario{ID: "", Charge: &ChargeFixture{Token: "t", Currency: "jpy", IdempotencyKey: "k"}})
	wantLaws(t, vs, "SCN-INVALID")

	both := Scenario{ID: "CHG-01",
		Charge:  &ChargeFixture{Token: "t", Currency: "jpy", IdempotencyKey: "k"},
		Webhook: &WebhookFixture{Payload: []byte(`{}`)}}
	if vs := runScenario(t, tgt, both); len(vs) != 1 {
		t.Errorf("both fixtures set: violations = %v, want exactly 1", vs)
	}

	if vs := runScenario(t, tgt, Scenario{ID: "CHG-01"}); len(vs) != 1 {
		t.Errorf("no fixture set: violations = %v, want exactly 1", vs)
	}
}

// The probe currency is derived, not assumed: declaring "xxx" must not blind
// the law.
func TestUndeclaredCurrencyDerivation(t *testing.T) {
	caps := withCurrency(validCaps(), "xxx", adapterkit.CurrencyLimit{})
	caps.Currencies["aaa"] = adapterkit.CurrencyLimit{}
	code := undeclaredCurrency(caps)
	if code == "" {
		t.Fatal("no code derived")
	}
	if _, declared := caps.Currencies[code]; declared {
		t.Errorf("derived %q is declared", code)
	}
}

// Package stripe is the first-class (tier: core) MonetaKit adapter and the
// reference implementation other adapters mirror. Bundled into the moneta CLI.
package stripe

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"

	"github.com/monetakit/monetakit/adapterkit"
	"github.com/monetakit/monetakit/core"
	"github.com/monetakit/monetakit/planfile"
	stripesdk "github.com/stripe/stripe-go/v82"
	stripeclient "github.com/stripe/stripe-go/v82/client"
	"github.com/stripe/stripe-go/v82/webhook"
)

const defaultBaseURL = "https://api.stripe.com"

// Adapter talks to Stripe. The HTTP client and base URL are injectable so tests
// can drive it with stdlib httptest / gock / go-vcr / stripe-mock without
// touching the network.
type Adapter struct {
	http    *http.Client
	baseURL string
	apiKey  string
}

// Option configures an Adapter.
type Option func(*Adapter)

func WithHTTPClient(c *http.Client) Option { return func(a *Adapter) { a.http = c } }
func WithBaseURL(u string) Option          { return func(a *Adapter) { a.baseURL = strings.TrimRight(u, "/") } }
func WithAPIKey(k string) Option           { return func(a *Adapter) { a.apiKey = k } }

// New returns a Stripe adapter. Defaults hit the real API with STRIPE_API_KEY;
// tests override via options.
func New(opts ...Option) *Adapter {
	a := &Adapter{http: http.DefaultClient, baseURL: defaultBaseURL, apiKey: os.Getenv("STRIPE_API_KEY")}
	for _, o := range opts {
		o(a)
	}
	return a
}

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
		ChargeModes:        []string{"pull"},
		// Stripe requires interval x count <= 1 year.
		MaxIntervalCount: map[planfile.Interval]int{
			planfile.IntervalDay:   365,
			planfile.IntervalWeek:  52,
			planfile.IntervalMonth: 12,
			planfile.IntervalYear:  1,
		},
	}
}

// --- Layer 1 / catalog stubs (implemented incrementally) ---

// Charge collects `amount` from a saved payment method off-session — the gateway
// primitive the self-managed engine uses to bill a subscription period without
// Stripe Billing. token is "customer" (charge the customer's default payment
// method) or "customer:paymentMethod" (a specific saved method). A card decline
// or authentication-required is a ChargeResult{Status:"failed"}, not a transport
// error. IdempotencyKey makes a retried period-charge safe.
func (a *Adapter) Charge(token string, amount adapterkit.Money, opts adapterkit.ChargeOpts) (adapterkit.ChargeResult, error) {
	customer, pm, ok := parseChargeToken(token)
	if !ok {
		return adapterkit.ChargeResult{}, fmt.Errorf("stripe: invalid charge token %q", token)
	}
	sc := a.stripeClient()

	// Off-session PaymentIntents need an explicit payment method (Stripe won't
	// auto-use the customer's default). Resolve it: the token's method, or the
	// customer's default_payment_method when the token is customer-only.
	if pm == "" {
		cust, err := sc.Customers.Get(customer, nil)
		if err != nil {
			return adapterkit.ChargeResult{}, err
		}
		if cust.InvoiceSettings != nil && cust.InvoiceSettings.DefaultPaymentMethod != nil {
			pm = cust.InvoiceSettings.DefaultPaymentMethod.ID
		}
		if pm == "" {
			return adapterkit.ChargeResult{}, fmt.Errorf("stripe: customer %s has no default payment method (use %q)", customer, "customer:paymentMethod")
		}
	}

	params := &stripesdk.PaymentIntentParams{
		Amount:        stripesdk.Int64(amount.Amount),
		Currency:      stripesdk.String(amount.Currency),
		Customer:      stripesdk.String(customer),
		PaymentMethod: stripesdk.String(pm),
		OffSession:    stripesdk.Bool(true),
		Confirm:       stripesdk.Bool(true),
	}
	if opts.Description != "" {
		params.Description = stripesdk.String(opts.Description)
	}
	if opts.IdempotencyKey != "" {
		params.SetIdempotencyKey(opts.IdempotencyKey)
	}

	pi, err := sc.PaymentIntents.New(params)
	if err != nil {
		// A decline / authentication-required is a business outcome, not a
		// transport error — Stripe attaches the PaymentIntent to the error.
		var se *stripesdk.Error
		if errors.As(err, &se) && se.PaymentIntent != nil {
			return adapterkit.ChargeResult{Status: "failed", ProviderRef: se.PaymentIntent.ID}, nil
		}
		return adapterkit.ChargeResult{}, err
	}
	return adapterkit.ChargeResult{Status: chargeStatus(pi.Status), ProviderRef: pi.ID}, nil
}

// parseChargeToken splits a charge token: "customer" or "customer:paymentMethod".
func parseChargeToken(token string) (customer, paymentMethod string, ok bool) {
	if token == "" {
		return "", "", false
	}
	if i := strings.IndexByte(token, ':'); i >= 0 {
		customer, paymentMethod = token[:i], token[i+1:]
		return customer, paymentMethod, customer != ""
	}
	return token, "", true
}

// chargeStatus maps a Stripe PaymentIntent status to the neutral charge status.
func chargeStatus(s stripesdk.PaymentIntentStatus) string {
	switch s {
	case stripesdk.PaymentIntentStatusSucceeded:
		return "succeeded"
	case stripesdk.PaymentIntentStatusRequiresPaymentMethod, stripesdk.PaymentIntentStatusCanceled:
		return "failed"
	default: // requires_action / requires_confirmation / processing / requires_capture
		return "pending"
	}
}
func (a *Adapter) Vault(paymentMethod any) (string, error) { return "", errTODO }
func (a *Adapter) Diff(desired planfile.IR, live adapterkit.CanonicalState) adapterkit.Plan {
	return core.Diff("stripe", desired, live)
}

var errTODO = errors.New("stripe: not implemented")

// Apply executes a plan against Stripe: create/update products, then create
// prices — including immutable new_version changes (create a new price, archive
// the old one, grandfathering existing subscribers). Objects are tagged with
// pac.* metadata so later plans see them as managed. Archive-of-plans is TODO.
func (a *Adapter) Apply(desired planfile.IR, live adapterkit.CanonicalState, plan adapterkit.Plan) (adapterkit.ApplyResult, error) {
	res := adapterkit.ApplyResult{ProviderIDs: map[string]string{}}

	// Resolve ids from existing managed objects.
	product := map[string]string{}
	meters := map[string]string{}
	for k, ref := range live.Managed {
		switch {
		case isMeterKey(k):
			meters[k] = ref.ID
		case !isPriceKey(k):
			product[k] = ref.ID
		}
	}

	// Pass 0: meters — metered prices reference them, so create them first.
	for _, c := range plan.Changes {
		if !isMeterKey(c.Key) {
			continue
		}
		f := findFeature(desired, c.Key)
		if f == nil {
			continue
		}
		switch c.Type {
		case "create":
			id, err := a.createMeter(*f)
			if err != nil {
				return res, err
			}
			meters[c.Key] = id
			res.ProviderIDs[c.Key] = id
			res.Applied = append(res.Applied, c)
		case "update":
			if id := live.Managed[c.Key].ID; id != "" {
				meters[c.Key] = id
				res.Applied = append(res.Applied, c)
			}
		}
	}

	// Pass 1: products (create or update metadata).
	for _, c := range plan.Changes {
		if isPriceKey(c.Key) || isMeterKey(c.Key) {
			continue
		}
		prod := findProduct(desired, c.Key)
		if prod == nil {
			continue
		}
		switch c.Type {
		case "create":
			id, err := a.createProduct(prod.Key, prod.DisplayName, prod.Hash)
			if err != nil {
				return res, err
			}
			product[prod.Key] = id
			res.ProviderIDs[prod.Key] = id
			res.Applied = append(res.Applied, c)
		case "update":
			id := live.Managed[c.Key].ID
			if id == "" {
				continue
			}
			if err := a.updateProduct(id, prod.Key, prod.Hash); err != nil {
				return res, err
			}
			res.ProviderIDs[prod.Key] = id
			res.Applied = append(res.Applied, c)
		}
	}

	// Pass 2: prices (create / new_version) — need their product id from pass 1.
	for _, c := range plan.Changes {
		if !isPriceKey(c.Key) || (c.Type != "create" && c.Type != "new_version") {
			continue
		}
		prod, lp := findPrice(desired, c.Key)
		if prod == nil {
			continue
		}
		prodID := product[prod.Key]
		if prodID == "" {
			continue // product neither managed nor created — cannot attach a price
		}
		ver := lp.Versions[len(lp.Versions)-1]
		old, hadOld := live.Managed[c.Key]
		version := 1
		if hadOld {
			version = old.Version + 1
			if version < 2 {
				version = 2
			}
		}
		meterID := ""
		if lp.Recurring != nil && lp.Recurring.UsageType == "metered" {
			if meterID = meters["feature:"+lp.Recurring.Meter]; meterID == "" {
				return res, fmt.Errorf("stripe: metered price %s references unknown meter %q", lp.Key, lp.Recurring.Meter)
			}
		}
		id, err := a.createPrice(prodID, *lp, ver, meterID, version)
		if err != nil {
			return res, err
		}
		res.ProviderIDs[lp.Key] = id
		res.Applied = append(res.Applied, c)

		// Immutable price change: archive the old price for new sales; existing
		// subscribers stay on it (grandfather).
		if c.Type == "new_version" && hadOld && old.ID != "" {
			if err := a.archivePrice(old.ID); err != nil {
				return res, err
			}
			res.Migrations = append(res.Migrations, adapterkit.Migration{
				Key: c.Key, FromID: old.ID, ToID: id, Policy: "grandfather",
			})
		}
	}

	// Pass 3: archives (deactivate managed objects no longer desired; never delete).
	// The prevent-destroy policy (whether to archive on omission) lives in the CLI.
	for _, c := range plan.Changes {
		if c.Type != "archive" {
			continue
		}
		ref, ok := live.Managed[c.Key]
		if !ok || ref.ID == "" {
			continue
		}
		var err error
		switch {
		case isMeterKey(c.Key):
			err = a.archiveMeter(ref.ID)
		case isPriceKey(c.Key):
			err = a.archivePrice(ref.ID)
		default:
			err = a.archiveProduct(ref.ID)
		}
		if err != nil {
			return res, err
		}
		res.Applied = append(res.Applied, c)
	}
	return res, nil
}

func (a *Adapter) createProduct(key, name, hash string) (string, error) {
	params := &stripesdk.ProductParams{Name: stripesdk.String(name)}
	params.Metadata = pacMetadata(key, hash, 0)
	p, err := a.stripeClient().Products.New(params)
	if err != nil {
		return "", err
	}
	return p.ID, nil
}

// updateProduct refreshes a managed product's pac.hash (Stripe products are mutable).
func (a *Adapter) updateProduct(id, key, hash string) error {
	params := &stripesdk.ProductParams{}
	params.Metadata = pacMetadata(key, hash, 0)
	_, err := a.stripeClient().Products.Update(id, params)
	return err
}

// createPrice creates a price for one version: recurring or one-time; licensed
// or metered; per-unit (integer or fractional) or tiered. meterID is the
// resolved Stripe meter for a metered price.
func (a *Adapter) createPrice(productID string, lp planfile.LogicalPrice, ver planfile.PriceVersion, meterID string, pacVersion int) (string, error) {
	params := &stripesdk.PriceParams{
		Product:  stripesdk.String(productID),
		Currency: stripesdk.String(lp.Currency),
	}
	params.Metadata = pacMetadata(lp.Key, ver.Hash, pacVersion)

	if r := lp.Recurring; r != nil {
		if !r.Interval.Valid() {
			return "", fmt.Errorf("stripe: invalid recurring interval %q", r.Interval)
		}
		rec := &stripesdk.PriceRecurringParams{Interval: stripesdk.String(string(r.Interval))}
		if r.Count > 1 {
			rec.IntervalCount = stripesdk.Int64(int64(r.Count))
		}
		if r.UsageType == "metered" {
			rec.UsageType = stripesdk.String("metered")
			rec.Meter = stripesdk.String(meterID)
		}
		params.Recurring = rec
	}

	switch {
	case len(ver.Tiers) > 0:
		params.BillingScheme = stripesdk.String("tiered")
		params.TiersMode = stripesdk.String(ver.TiersMode)
		for _, t := range ver.Tiers {
			tier := &stripesdk.PriceTierParams{UnitAmountDecimal: decimalPtr(t.AmountDecimal)}
			if s, ok := t.UpTo.(string); ok && s == "inf" {
				tier.UpToInf = stripesdk.Bool(true)
			} else {
				tier.UpTo = stripesdk.Int64(int64(tierUpToInt(t.UpTo)))
			}
			if t.FlatAmount > 0 {
				tier.FlatAmount = stripesdk.Int64(int64(t.FlatAmount))
			}
			params.Tiers = append(params.Tiers, tier)
		}
	case ver.AmountDecimal != "":
		params.UnitAmountDecimal = decimalPtr(ver.AmountDecimal)
	default:
		params.UnitAmount = stripesdk.Int64(int64(ver.Amount))
	}

	p, err := a.stripeClient().Prices.New(params)
	if err != nil {
		return "", err
	}
	return p.ID, nil
}

// archivePrice deactivates a price for new sales (existing subscriptions keep it)
// and marks it pac.managed=false so it no longer collides with the new version's
// pac.key when we read state back.
func (a *Adapter) archivePrice(id string) error {
	params := &stripesdk.PriceParams{Active: stripesdk.Bool(false)}
	params.Metadata = map[string]string{"pac.managed": "false"}
	_, err := a.stripeClient().Prices.Update(id, params)
	return err
}

// archiveProduct deactivates a product and unmanages it (never deletes).
func (a *Adapter) archiveProduct(id string) error {
	params := &stripesdk.ProductParams{Active: stripesdk.Bool(false)}
	params.Metadata = map[string]string{"pac.managed": "false"}
	_, err := a.stripeClient().Products.Update(id, params)
	return err
}

func pacMetadata(key, hash string, version int) map[string]string {
	m := map[string]string{"pac.key": key, "pac.managed": "true", "pac.hash": hash}
	if version > 0 {
		m["pac.version"] = strconv.Itoa(version)
	}
	return m
}

func decimalPtr(s string) *float64 {
	if s == "" {
		return nil
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return nil
	}
	return stripesdk.Float64(f)
}

func tierUpToInt(v any) int {
	switch n := v.(type) {
	case int:
		return n
	case float64:
		return int(n)
	}
	return 0
}

func isPriceKey(key string) bool { return strings.Contains(key, ":price:") }
func isMeterKey(key string) bool { return strings.HasPrefix(key, "feature:") }

func findFeature(ir planfile.IR, key string) *planfile.Feature {
	for _, f := range ir.Features {
		if f.Key == key {
			ff := f
			return &ff
		}
	}
	return nil
}

// Stripe Billing Meters don't accept metadata, so a managed meter is identified
// by a deterministic event_name (pac_<feature>) instead of pac.* tags.
func meterEventName(featureKey string) string {
	return "pac_" + strings.TrimPrefix(featureKey, "feature:")
}

func meterFeatureKey(eventName string) (string, bool) {
	if !strings.HasPrefix(eventName, "pac_") {
		return "", false
	}
	return "feature:" + strings.TrimPrefix(eventName, "pac_"), true
}

// createMeter creates a Stripe Billing Meter from a meter-type feature. Stripe
// aggregation formula is sum|count|last (anything else falls back to sum).
func (a *Adapter) createMeter(f planfile.Feature) (string, error) {
	agg := f.Aggregation
	if agg != "sum" && agg != "count" && agg != "last" {
		agg = "sum"
	}
	m, err := a.stripeClient().BillingMeters.New(&stripesdk.BillingMeterParams{
		DisplayName:        stripesdk.String(strings.TrimPrefix(f.Key, "feature:")),
		EventName:          stripesdk.String(meterEventName(f.Key)),
		DefaultAggregation: &stripesdk.BillingMeterDefaultAggregationParams{Formula: stripesdk.String(agg)},
		ValueSettings:      &stripesdk.BillingMeterValueSettingsParams{EventPayloadKey: stripesdk.String("value")},
	})
	if err != nil {
		return "", err
	}
	return m.ID, nil
}

// archiveMeter deactivates a meter (meters can't be deleted, only deactivated).
func (a *Adapter) archiveMeter(id string) error {
	_, err := a.stripeClient().BillingMeters.Deactivate(id, &stripesdk.BillingMeterDeactivateParams{})
	return err
}

func findProduct(ir planfile.IR, key string) *planfile.Product {
	for _, p := range ir.Products {
		if p.Key == key {
			pp := p
			return &pp
		}
	}
	return nil
}

func findPrice(ir planfile.IR, key string) (*planfile.Product, *planfile.LogicalPrice) {
	for _, p := range ir.Products {
		for _, lp := range p.Prices {
			if lp.Key == key {
				pp, ll := p, lp
				return &pp, &ll
			}
		}
	}
	return nil, nil
}

// --- Read: live Stripe catalog -> CanonicalState (drives `moneta import` / drift) ---

type stripeProduct struct {
	ID       string            `json:"id"`
	Name     string            `json:"name"`
	Active   bool              `json:"active"`
	Metadata map[string]string `json:"metadata"`
}

type stripePrice struct {
	ID                string            `json:"id"`
	Product           string            `json:"product"`
	Currency          string            `json:"currency"`
	UnitAmount        int               `json:"unit_amount"`
	UnitAmountDecimal string            `json:"unit_amount_decimal"`
	BillingScheme     string            `json:"billing_scheme"`
	TiersMode         string            `json:"tiers_mode"`
	Tiers             []stripeTier      `json:"tiers"`
	Active            bool              `json:"active"`
	Metadata          map[string]string `json:"metadata"`
	Recurring         *struct {
		Interval      string `json:"interval"`
		IntervalCount int    `json:"interval_count"`
		UsageType     string `json:"usage_type"`
		Meter         string `json:"meter"`
	} `json:"recurring"`
}

type stripeTier struct {
	UpTo              *int    `json:"up_to"` // null => inf (last tier)
	UnitAmountDecimal *string `json:"unit_amount_decimal"`
	FlatAmount        *int    `json:"flat_amount"`
}

type stripeMeter struct {
	ID        string `json:"id"`
	EventName string `json:"event_name"`
	Status    string `json:"status"` // active | inactive
}

// Read lists Stripe products and prices and maps them into CanonicalState.
// Region is keyed by currency for now (Stripe has no region concept) — import
// will map currency->region via config later.
func (a *Adapter) Read() (adapterkit.CanonicalState, error) {
	state := adapterkit.CanonicalState{
		Products: map[string]planfile.Product{},
		Features: map[string]planfile.Feature{},
		Managed:  map[string]adapterkit.ManagedRef{},
	}

	products, err := listAll(a, "/v1/products", func(p stripeProduct) string { return p.ID })
	if err != nil {
		return state, err
	}
	// expand tiers so tiered/graduated metered prices come back with their tiers.
	prices, err := listAll(a, "/v1/prices", func(p stripePrice) string { return p.ID }, "expand[]=data.tiers")
	if err != nil {
		return state, err
	}
	meters, err := listAll(a, "/v1/billing/meters", func(m stripeMeter) string { return m.ID })
	if err != nil {
		return state, err
	}

	// Objects tagged pac.managed=true are ours; index them by logical key.
	addManaged := func(meta map[string]string, id string) {
		if meta["pac.managed"] == "true" {
			if k := meta["pac.key"]; k != "" {
				v, _ := strconv.Atoi(meta["pac.version"])
				state.Managed[k] = adapterkit.ManagedRef{ID: id, Hash: meta["pac.hash"], Version: v}
			}
		}
	}
	for _, p := range products {
		addManaged(p.Metadata, p.ID)
	}
	for _, p := range prices {
		addManaged(p.Metadata, p.ID)
	}
	for _, m := range meters {
		if k, ok := meterFeatureKey(m.EventName); ok {
			state.Managed[k] = adapterkit.ManagedRef{ID: m.ID} // meters carry no hash
		}
	}

	byProduct := map[string][]stripePrice{}
	for _, p := range prices {
		byProduct[p.Product] = append(byProduct[p.Product], p)
	}

	for _, prod := range products {
		p := planfile.Product{
			Key:         "product:" + prod.ID,
			DisplayName: prod.Name,
			Status:      statusOf(prod.Active),
			ManagedBy:   "provider",
			Prices:      map[string]planfile.LogicalPrice{},
		}
		// Key live prices by their Stripe price id: a product can have several
		// prices in the same currency (e.g. monthly + annual), so currency is not
		// a unique key. Desired<->live matching happens via providerIds anyway.
		for _, pr := range byProduct[prod.ID] {
			id := pr.ID
			var rec *planfile.Recurring
			if pr.Recurring != nil {
				count := pr.Recurring.IntervalCount
				if count == 0 {
					count = 1
				}
				rec = &planfile.Recurring{Interval: planfile.Interval(pr.Recurring.Interval), Count: count}
				if pr.Recurring.UsageType == "metered" {
					rec.UsageType = "metered"
					rec.Meter = pr.Recurring.Meter
				}
			}
			ver := planfile.PriceVersion{
				V:      1,
				Amount: pr.UnitAmount,
				Status: "current",
				ProviderIDs: map[string]planfile.ProviderBinding{
					"stripe": {Status: "created", ID: &id},
				},
			}
			if pr.BillingScheme == "tiered" {
				ver.TiersMode = pr.TiersMode
				ver.Tiers = toPriceTiers(pr.Tiers)
			} else if strings.Contains(pr.UnitAmountDecimal, ".") {
				// fractional per-unit (e.g. metered $0.001) can't be an integer amount.
				ver.Amount = 0
				ver.AmountDecimal = pr.UnitAmountDecimal
			}
			p.Prices[pr.ID] = planfile.LogicalPrice{
				Key:       fmt.Sprintf("product:%s:price:%s", prod.ID, pr.ID),
				Currency:  pr.Currency,
				Recurring: rec,
				Versions:  []planfile.PriceVersion{ver},
			}
		}
		state.Products[prod.ID] = p
	}
	return state, nil
}

func toPriceTiers(ts []stripeTier) []planfile.PriceTier {
	var out []planfile.PriceTier
	for _, t := range ts {
		pt := planfile.PriceTier{UpTo: "inf"}
		if t.UpTo != nil {
			pt.UpTo = *t.UpTo
		}
		if t.UnitAmountDecimal != nil {
			pt.AmountDecimal = *t.UnitAmountDecimal
		}
		if t.FlatAmount != nil {
			pt.FlatAmount = *t.FlatAmount
		}
		out = append(out, pt)
	}
	return out
}

func statusOf(active bool) string {
	if active {
		return "active"
	}
	return "archived"
}

// listAll fetches every page of a Stripe list endpoint via cursor pagination
// (has_more + starting_after), so accounts with >100 objects aren't truncated.
func listAll[T any](a *Adapter, path string, idOf func(T) string, extra ...string) ([]T, error) {
	var all []T
	after := ""
	for {
		q := path + "?limit=100"
		for _, e := range extra {
			q += "&" + e
		}
		if after != "" {
			q += "&starting_after=" + after
		}
		var page struct {
			Data    []T  `json:"data"`
			HasMore bool `json:"has_more"`
		}
		if err := a.get(q, &page); err != nil {
			return nil, err
		}
		all = append(all, page.Data...)
		if !page.HasMore || len(page.Data) == 0 {
			return all, nil
		}
		after = idOf(page.Data[len(page.Data)-1])
		if after == "" {
			return all, nil
		}
	}
}

func (a *Adapter) get(path string, out any) error {
	req, err := http.NewRequest(http.MethodGet, a.baseURL+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+a.apiKey)
	resp, err := a.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("stripe GET %s: %d: %s", path, resp.StatusCode, body)
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

// stripeClient builds the official stripe-go client over this adapter's HTTP
// client and base URL, so go-vcr / httptest still drive it. Errors from it are
// typed (*stripe.Error). Stripe is our first-class PSP: the SDK is the standard.
func (a *Adapter) stripeClient() *stripeclient.API {
	cfg := &stripesdk.BackendConfig{
		HTTPClient: a.http,
		URL:        stripesdk.String(a.baseURL),
		// We surface errors ourselves (typed); silence stripe-go's own stderr logger.
		LeveledLogger: &stripesdk.LeveledLogger{Level: stripesdk.LevelNull},
	}
	return stripeclient.New(a.apiKey, &stripesdk.Backends{
		API:     stripesdk.GetBackendWithConfig(stripesdk.APIBackend, cfg),
		Connect: stripesdk.GetBackendWithConfig(stripesdk.ConnectBackend, cfg),
		Uploads: stripesdk.GetBackendWithConfig(stripesdk.UploadsBackend, cfg),
	})
}

// ReportUsage sends metered-usage events to Stripe Billing Meters (stripe-go).
// Each event references its meter by event_name (pac_<feature>) and maps to a
// customer via stripe_customer_id; Identifier gives idempotent de-duplication.
func (a *Adapter) ReportUsage(events []adapterkit.UsageEvent) error {
	sc := a.stripeClient()
	for _, e := range events {
		params := &stripesdk.BillingMeterEventParams{
			EventName: stripesdk.String(meterEventName("feature:" + e.Feature)),
			Payload: map[string]string{
				"value":              strconv.Itoa(e.Quantity),
				"stripe_customer_id": e.Customer,
			},
		}
		if e.Identifier != "" {
			params.Identifier = stripesdk.String(e.Identifier)
		}
		if e.Timestamp > 0 {
			params.Timestamp = stripesdk.Int64(e.Timestamp)
		}
		if _, err := sc.BillingMeterEvents.New(params); err != nil {
			return fmt.Errorf("stripe: report usage for %q: %w", e.Customer, err)
		}
	}
	return nil
}

// ParseWebhook verifies a Stripe webhook signature (stripe-go/webhook, HMAC +
// replay tolerance) and normalizes the event. The subscription's price carries
// our pac.key metadata, so we resolve the logical price key straight from the
// event — no extra API call.
func (a *Adapter) ParseWebhook(payload []byte, signature, secret string) (adapterkit.WebhookEvent, error) {
	// The endpoint's API version is set by the user's Stripe config and needn't
	// match stripe-go's pin; we read only stable fields, so tolerate a mismatch.
	ev, err := webhook.ConstructEventWithOptions(payload, signature, secret,
		webhook.ConstructEventOptions{IgnoreAPIVersionMismatch: true})
	if err != nil {
		return adapterkit.WebhookEvent{}, fmt.Errorf("stripe: webhook verification: %w", err)
	}
	out := adapterkit.WebhookEvent{Type: "ignored", Raw: string(ev.Type)}

	switch ev.Type {
	case "checkout.session.completed":
		var s stripesdk.CheckoutSession
		if err := json.Unmarshal(ev.Data.Raw, &s); err != nil {
			return out, err
		}
		out.Type = "subscribed"
		out.Customer = customerID(s.Customer)
		if s.Subscription != nil {
			out.SubscriptionID = s.Subscription.ID
		}

	case "customer.subscription.created", "customer.subscription.updated", "customer.subscription.deleted":
		var s stripesdk.Subscription
		if err := json.Unmarshal(ev.Data.Raw, &s); err != nil {
			return out, err
		}
		switch ev.Type {
		case "customer.subscription.created":
			out.Type = "subscribed"
		case "customer.subscription.deleted":
			out.Type = "canceled"
		default:
			out.Type = "updated"
		}
		out.Customer = customerID(s.Customer)
		out.SubscriptionID = s.ID
		out.PriceKey = subscriptionPriceKey(&s)

	case "invoice.payment_failed":
		var inv stripesdk.Invoice
		if err := json.Unmarshal(ev.Data.Raw, &inv); err != nil {
			return out, err
		}
		out.Type = "payment_failed"
		out.Customer = customerID(inv.Customer)
	}
	return out, nil
}

func customerID(c *stripesdk.Customer) string {
	if c != nil {
		return c.ID
	}
	return ""
}

// subscriptionPriceKey returns our logical price key from the subscription's
// first item price pac.key metadata (empty if the price is unmanaged).
func subscriptionPriceKey(s *stripesdk.Subscription) string {
	if s.Items == nil {
		return ""
	}
	for _, it := range s.Items.Data {
		if it.Price != nil {
			if k := it.Price.Metadata["pac.key"]; k != "" {
				return k
			}
		}
	}
	return ""
}

// DetectDrift verifies a catalog webhook (product/price updated or deleted) and,
// for objects we manage (pac.managed=true), reports out-of-band changes vs the
// lock. We tag our own archives pac.managed=false, so an object still marked
// managed but archived/renamed means a human edited it directly in Stripe.
func (a *Adapter) DetectDrift(payload []byte, signature, secret string, lock planfile.IR) (adapterkit.Drift, error) {
	ev, err := webhook.ConstructEventWithOptions(payload, signature, secret,
		webhook.ConstructEventOptions{IgnoreAPIVersionMismatch: true})
	if err != nil {
		return adapterkit.Drift{}, fmt.Errorf("stripe: webhook verification: %w", err)
	}
	switch ev.Type {
	case "product.updated", "product.deleted":
		var p stripeProduct
		if err := json.Unmarshal(ev.Data.Raw, &p); err != nil {
			return adapterkit.Drift{}, err
		}
		return productDrift(string(ev.Type), p, lock), nil
	case "price.updated", "price.deleted":
		var pr stripePrice
		if err := json.Unmarshal(ev.Data.Raw, &pr); err != nil {
			return adapterkit.Drift{}, err
		}
		return priceDrift(string(ev.Type), pr, lock), nil
	}
	return adapterkit.Drift{Kind: "none"}, nil
}

func productDrift(evType string, p stripeProduct, lock planfile.IR) adapterkit.Drift {
	key := p.Metadata["pac.key"]
	if p.Metadata["pac.managed"] != "true" || key == "" {
		return adapterkit.Drift{Kind: "unmanaged", Object: p.ID}
	}
	prod := findProduct(lock, key)
	switch {
	case evType == "product.deleted" || prod == nil:
		return adapterkit.Drift{Kind: "structural", Key: key, Object: p.ID, Field: "deleted", Detail: "managed product removed out of band"}
	case !p.Active:
		return adapterkit.Drift{Kind: "structural", Key: key, Object: p.ID, Field: "active", Expected: "active", Actual: "archived", Detail: "product archived out of band"}
	case p.Name != prod.DisplayName:
		return adapterkit.Drift{Kind: "display", Key: key, Object: p.ID, Field: "name", Expected: prod.DisplayName, Actual: p.Name, Detail: "product renamed in Stripe"}
	}
	return adapterkit.Drift{Kind: "none", Key: key, Object: p.ID}
}

func priceDrift(evType string, pr stripePrice, lock planfile.IR) adapterkit.Drift {
	key := pr.Metadata["pac.key"]
	if pr.Metadata["pac.managed"] != "true" || key == "" {
		return adapterkit.Drift{Kind: "unmanaged", Object: pr.ID}
	}
	_, lp := findPrice(lock, key)
	switch {
	case evType == "price.deleted" || lp == nil:
		return adapterkit.Drift{Kind: "structural", Key: key, Object: pr.ID, Field: "deleted", Detail: "managed price removed out of band"}
	case !pr.Active:
		// prices are immutable, so out-of-band changes show up as archival.
		return adapterkit.Drift{Kind: "structural", Key: key, Object: pr.ID, Field: "active", Expected: "active", Actual: "archived", Detail: "price archived out of band"}
	}
	return adapterkit.Drift{Kind: "none", Key: key, Object: pr.ID}
}

// CountActiveSubscriptions counts active subscriptions riding on a live price —
// the major-impact indicator for a new_version/archive change. Stripe has no
// count endpoint, so it paginates the (test-mode-small) result set.
func (a *Adapter) CountActiveSubscriptions(priceID string) (int, error) {
	subs, err := listAll(a, "/v1/subscriptions", func(s stripeSubRef) string { return s.ID },
		"price="+url.QueryEscape(priceID), "status=active")
	if err != nil {
		return 0, err
	}
	return len(subs), nil
}

type stripeSubRef struct {
	ID string `json:"id"`
}

// Compile-time proof the adapter satisfies the contract.
var (
	_ adapterkit.PaymentProvider     = (*Adapter)(nil)
	_ adapterkit.UsageReporter       = (*Adapter)(nil)
	_ adapterkit.WebhookParser       = (*Adapter)(nil)
	_ adapterkit.DriftDetector       = (*Adapter)(nil)
	_ adapterkit.SubscriptionCounter = (*Adapter)(nil)
)

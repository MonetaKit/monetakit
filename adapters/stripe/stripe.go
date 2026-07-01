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
	}
}

// --- Layer 1 / catalog stubs (implemented incrementally) ---

func (a *Adapter) Charge(token string, amount adapterkit.Money, opts adapterkit.ChargeOpts) (adapterkit.ChargeResult, error) {
	return adapterkit.ChargeResult{}, errTODO
}
func (a *Adapter) Vault(paymentMethod any) (string, error) { return "", errTODO }
func (a *Adapter) Diff(desired planfile.IR, live adapterkit.CanonicalState) adapterkit.Plan {
	return core.Diff("stripe", desired, live)
}

var errTODO = errors.New("stripe: not implemented")

// Apply executes a plan's create changes: it creates products (for plan keys)
// then prices (for price keys), tagging each with pac.* metadata so subsequent
// plans see them as managed. new_version / update / archive are not yet handled.
func (a *Adapter) Apply(desired planfile.IR, plan adapterkit.Plan) (adapterkit.ApplyResult, error) {
	res := adapterkit.ApplyResult{ProviderIDs: map[string]string{}}
	product := map[string]string{} // plan logical key -> created Stripe product id

	// Pass 1: products.
	for _, c := range plan.Changes {
		if c.Type != "create" || isPriceKey(c.Key) {
			continue
		}
		pl := findPlan(desired, c.Key)
		if pl == nil {
			continue
		}
		id, err := a.createProduct(pl.Key, pl.DisplayName, pl.Hash)
		if err != nil {
			return res, err
		}
		product[pl.Key] = id
		res.ProviderIDs[pl.Key] = id
		res.Applied = append(res.Applied, c)
	}

	// Pass 2: prices (need their product's id from pass 1).
	for _, c := range plan.Changes {
		if c.Type != "create" || !isPriceKey(c.Key) {
			continue
		}
		pl, lp := findPrice(desired, c.Key)
		if pl == nil {
			continue
		}
		prodID := product[pl.Key]
		if prodID == "" {
			// Product already existed (managed) — resolving its live id is a
			// later slice; skip for now.
			continue
		}
		interval, count, ok := recurringOf(*pl)
		if !ok {
			continue
		}
		ver := lp.Versions[len(lp.Versions)-1]
		id, err := a.createPrice(prodID, lp.Key, ver.Amount, lp.Currency, interval, count, ver.Hash)
		if err != nil {
			return res, err
		}
		res.ProviderIDs[lp.Key] = id
		res.Applied = append(res.Applied, c)
	}
	return res, nil
}

func (a *Adapter) createProduct(key, name, hash string) (string, error) {
	form := url.Values{}
	form.Set("name", name)
	form.Set("metadata[pac.key]", key)
	form.Set("metadata[pac.managed]", "true")
	form.Set("metadata[pac.hash]", hash)
	var p stripeProduct
	if err := a.post("/v1/products", form, &p); err != nil {
		return "", err
	}
	return p.ID, nil
}

func (a *Adapter) createPrice(productID, key string, amount int, currency, interval string, count int, hash string) (string, error) {
	form := url.Values{}
	form.Set("product", productID)
	form.Set("currency", currency)
	form.Set("unit_amount", strconv.Itoa(amount))
	form.Set("recurring[interval]", interval)
	if count > 1 {
		form.Set("recurring[interval_count]", strconv.Itoa(count))
	}
	form.Set("metadata[pac.key]", key)
	form.Set("metadata[pac.managed]", "true")
	form.Set("metadata[pac.hash]", hash)
	var pr stripePrice
	if err := a.post("/v1/prices", form, &pr); err != nil {
		return "", err
	}
	return pr.ID, nil
}

func (a *Adapter) post(path string, form url.Values, out any) error {
	req, err := http.NewRequest(http.MethodPost, a.baseURL+path, strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+a.apiKey)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := a.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("stripe POST %s: %d: %s", path, resp.StatusCode, body)
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

func isPriceKey(key string) bool { return strings.Contains(key, ":price:") }

func findPlan(ir planfile.IR, key string) *planfile.Plan {
	for _, p := range ir.Plans {
		if p.Key == key {
			pp := p
			return &pp
		}
	}
	return nil
}

func findPrice(ir planfile.IR, key string) (*planfile.Plan, *planfile.LogicalPrice) {
	for _, p := range ir.Plans {
		for _, lp := range p.Prices {
			if lp.Key == key {
				pp, ll := p, lp
				return &pp, &ll
			}
		}
	}
	return nil, nil
}

// recurringOf returns the interval + count of a plan's recurring billing phase.
func recurringOf(p planfile.Plan) (string, int, bool) {
	for _, ph := range p.Billing.Phases {
		if ph.Kind == "recurring" && ph.Every != nil {
			return ph.Every.Unit, ph.Every.Count, true
		}
	}
	return "", 0, false
}

// --- Read: live Stripe catalog -> CanonicalState (drives `moneta import` / drift) ---

type stripeProduct struct {
	ID       string            `json:"id"`
	Name     string            `json:"name"`
	Active   bool              `json:"active"`
	Metadata map[string]string `json:"metadata"`
}

type stripePrice struct {
	ID         string            `json:"id"`
	Product    string            `json:"product"`
	Currency   string            `json:"currency"`
	UnitAmount int               `json:"unit_amount"`
	Active     bool              `json:"active"`
	Metadata   map[string]string `json:"metadata"`
}

// Read lists Stripe products and prices and maps them into CanonicalState.
// Region is keyed by currency for now (Stripe has no region concept) — import
// will map currency->region via config later.
func (a *Adapter) Read() (adapterkit.CanonicalState, error) {
	state := adapterkit.CanonicalState{
		Plans:    map[string]planfile.Plan{},
		Features: map[string]planfile.Feature{},
		Managed:  map[string]adapterkit.ManagedRef{},
	}

	var products struct {
		Data []stripeProduct `json:"data"`
	}
	if err := a.get("/v1/products?limit=100", &products); err != nil {
		return state, err
	}
	var prices struct {
		Data []stripePrice `json:"data"`
	}
	if err := a.get("/v1/prices?limit=100", &prices); err != nil {
		return state, err
	}

	// Objects tagged pac.managed=true are ours; index them by logical key.
	addManaged := func(meta map[string]string, id string) {
		if meta["pac.managed"] == "true" {
			if k := meta["pac.key"]; k != "" {
				state.Managed[k] = adapterkit.ManagedRef{ID: id, Hash: meta["pac.hash"]}
			}
		}
	}
	for _, p := range products.Data {
		addManaged(p.Metadata, p.ID)
	}
	for _, p := range prices.Data {
		addManaged(p.Metadata, p.ID)
	}

	byProduct := map[string][]stripePrice{}
	for _, p := range prices.Data {
		byProduct[p.Product] = append(byProduct[p.Product], p)
	}

	for _, prod := range products.Data {
		plan := planfile.Plan{
			Key:         "plan:" + prod.ID,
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
			plan.Prices[pr.ID] = planfile.LogicalPrice{
				Key:      fmt.Sprintf("plan:%s:price:%s", prod.ID, pr.ID),
				Currency: pr.Currency,
				Versions: []planfile.PriceVersion{{
					V:      1,
					Amount: pr.UnitAmount,
					Status: "current",
					ProviderIDs: map[string]planfile.ProviderBinding{
						"stripe": {Status: "created", ID: &id},
					},
				}},
			}
		}
		state.Plans[prod.ID] = plan
	}
	return state, nil
}

func statusOf(active bool) string {
	if active {
		return "active"
	}
	return "archived"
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

// Compile-time proof the adapter satisfies the contract.
var _ adapterkit.PaymentProvider = (*Adapter)(nil)

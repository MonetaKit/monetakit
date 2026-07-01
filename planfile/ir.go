package planfile

// IR is the canonical intermediate representation compiled from *.pf.hcl.
// It is the single contract shared with every downstream language (TS/Go/…),
// mirroring schema/ir.schema.json.
type IR struct {
	Version   int                 `json:"version"`
	Features  map[string]Feature  `json:"features"`
	Plans     map[string]Plan     `json:"plans"`
	Routing   map[string]string   `json:"routing"`   // region -> provider name
	Providers map[string]Provider `json:"providers"` // provider name -> config
}

type Feature struct {
	Key         string `json:"key"`
	Hash        string `json:"hash"`
	Type        string `json:"type"`                  // boolean | seat | meter
	Aggregation string `json:"aggregation,omitempty"` // meter only
	Unit        string `json:"unit,omitempty"`        // meter only
}

type Plan struct {
	Key          string                  `json:"key"`
	Hash         string                  `json:"hash"`
	DisplayName  string                  `json:"displayName"`
	Status       string                  `json:"status"`    // active | archived | deprecated
	ManagedBy    string                  `json:"managedBy"` // self | provider
	Entitlements map[string]any          `json:"entitlements"`
	Billing      BillingCycle            `json:"billing"`
	Prices       map[string]LogicalPrice `json:"prices"` // region -> logical price
}

type BillingCycle struct {
	UsageType string  `json:"usageType"` // licensed | metered
	Anchor    string  `json:"anchor"`    // signup | first_of_month
	Proration string  `json:"proration"` // create_prorations | none
	Phases    []Phase `json:"phases"`
}

// Phase is a union of trial | recurring (discriminated by Kind).
type Phase struct {
	Kind     string    `json:"kind"`               // trial | recurring
	Duration *Duration `json:"duration,omitempty"` // trial
	Every    *Duration `json:"every,omitempty"`    // recurring
	Amount   int       `json:"amount"`
	Timing   string    `json:"timing,omitempty"` // advance | arrears (recurring)
	Cycles   any       `json:"cycles,omitempty"` // int | "infinite" (recurring)
}

type Duration struct {
	Count int    `json:"count"`
	Unit  string `json:"unit"` // day | week | month | year
}

type LogicalPrice struct {
	Key          string         `json:"key"`
	Currency     string         `json:"currency"`
	TaxInclusive bool           `json:"taxInclusive"`
	Versions     []PriceVersion `json:"versions"` // immutable version chain (= change history)
}

type PriceVersion struct {
	V           int                        `json:"v"`
	Amount      int                        `json:"amount"`
	Hash        string                     `json:"hash"`
	Status      string                     `json:"status"`      // current | retained | archived
	ProviderIDs map[string]ProviderBinding `json:"providerIds"` // provider name -> binding
}

// ProviderBinding records a price's object on one PSP.
// created=has id; pending=native catalog awaiting apply; unmanaged=PSP has no catalog.
type ProviderBinding struct {
	Status string  `json:"status"` // created | pending | unmanaged
	ID     *string `json:"id"`     // string when created; nil otherwise
}

type Provider struct {
	Mode    string `json:"mode"` // test | live
	Account string `json:"account,omitempty"`
}

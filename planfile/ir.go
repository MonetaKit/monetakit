package planfile

// IR is the canonical intermediate representation compiled from *.pf.hcl.
// It is the single contract shared with every downstream language (TS/Go/…),
// mirroring schema/ir.schema.json.
type IR struct {
	Version   int                 `json:"version"`
	Features  map[string]Feature  `json:"features"`
	Products  map[string]Product  `json:"products"`
	Routing   map[string]string   `json:"routing"` // currency -> provider name
	Providers map[string]Provider `json:"providers"`
}

type Feature struct {
	Key         string `json:"key"`
	Hash        string `json:"hash"`
	Type        string `json:"type"`                  // boolean | seat | meter
	Aggregation string `json:"aggregation,omitempty"` // meter only
	Unit        string `json:"unit,omitempty"`        // meter only
}

type Product struct {
	Key          string                  `json:"key"`
	Hash         string                  `json:"hash"`
	DisplayName  string                  `json:"displayName"`
	Status       string                  `json:"status"`    // active | archived | deprecated
	ManagedBy    string                  `json:"managedBy"` // self | provider
	Entitlements map[string]any          `json:"entitlements"`
	Prices       map[string]LogicalPrice `json:"prices"` // price label -> logical price
}

// LogicalPrice is a product's price for one currency. A nil Recurring means a
// one-time price; otherwise it is a subscription price. Amounts live on the
// immutable version chain.
type LogicalPrice struct {
	Key          string         `json:"key"`
	Currency     string         `json:"currency"`
	TaxInclusive bool           `json:"taxInclusive"`
	Recurring    *Recurring     `json:"recurring,omitempty"`
	Versions     []PriceVersion `json:"versions"`
}

type Recurring struct {
	Interval string `json:"interval"` // day | week | month | year
	Count    int    `json:"count,omitempty"`
}

type PriceVersion struct {
	V           int                        `json:"v"`
	Amount      int                        `json:"amount"`
	Hash        string                     `json:"hash"`
	Status      string                     `json:"status"` // current | retained | archived
	ProviderIDs map[string]ProviderBinding `json:"providerIds"`
}

// ProviderBinding records a price's object on one PSP.
// created=has id; pending=native catalog awaiting apply; unmanaged=PSP has no catalog.
type ProviderBinding struct {
	Status string  `json:"status"`
	ID     *string `json:"id"`
}

type Provider struct {
	Mode    string `json:"mode"`
	Account string `json:"account,omitempty"`
}

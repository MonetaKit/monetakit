package core

import (
	"testing"

	"github.com/monetakit/monetakit/planfile"
)

func TestBindProviderIDs(t *testing.T) {
	ir := planfile.IR{
		Products: map[string]planfile.Product{
			"pro": {Key: "product:pro", Prices: map[string]planfile.LogicalPrice{
				"monthly": {Key: "product:pro:price:monthly", Versions: []planfile.PriceVersion{{
					V: 1, ProviderIDs: map[string]planfile.ProviderBinding{"stripe": {Status: "pending"}},
				}}},
			}},
		},
	}

	BindProviderIDs(ir, "stripe", map[string]string{"product:pro:price:monthly": "price_123"})

	b := ir.Products["pro"].Prices["monthly"].Versions[0].ProviderIDs["stripe"]
	if b.Status != "created" || b.ID == nil || *b.ID != "price_123" {
		t.Errorf("binding not pinned: %+v", b)
	}
}

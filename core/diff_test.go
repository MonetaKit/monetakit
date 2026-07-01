package core

import (
	"testing"

	"github.com/monetakit/monetakit/adapterkit"
	"github.com/monetakit/monetakit/planfile"
)

func TestDiff(t *testing.T) {
	desired := planfile.IR{
		Routing: map[string]string{"usd": "stripe", "brl": "paypal"},
		Products: map[string]planfile.Product{
			"pro": {
				Key: "product:pro", Hash: "h_pro",
				Prices: map[string]planfile.LogicalPrice{
					"monthly": {Key: "product:pro:price:monthly", Currency: "usd", Versions: []planfile.PriceVersion{{V: 1, Hash: "h_us_v1"}}},
					"br":      {Key: "product:pro:price:br", Currency: "brl", Versions: []planfile.PriceVersion{{V: 1, Hash: "h_br_v1"}}}, // paypal
				},
			},
			"free": {
				Key: "product:free", Hash: "h_free",
				Prices: map[string]planfile.LogicalPrice{
					"monthly": {Key: "product:free:price:monthly", Currency: "usd", Versions: []planfile.PriceVersion{{V: 1, Hash: "h_free_us"}}},
				},
			},
		},
	}
	live := adapterkit.CanonicalState{
		Managed: map[string]adapterkit.ManagedRef{
			"product:pro":               {ID: "prod_x", Hash: "h_pro"}, // matches -> noop
			"product:pro:price:monthly": {ID: "price_x", Hash: "OLD"},  // differs -> new_version
			"product:legacy":            {ID: "prod_y", Hash: "x"},     // not desired -> archive
		},
	}

	got := map[string][]string{}
	for _, c := range Diff("stripe", desired, live).Changes {
		got[c.Type] = append(got[c.Type], c.Key)
	}

	// brl routes to paypal, so product:pro:price:br must NOT appear in the stripe diff.
	assertKeys(t, "create", got["create"], "product:free", "product:free:price:monthly")
	assertKeys(t, "new_version", got["new_version"], "product:pro:price:monthly")
	assertKeys(t, "noop", got["noop"], "product:pro")
	assertKeys(t, "archive", got["archive"], "product:legacy")
}

func assertKeys(t *testing.T, typ string, got []string, want ...string) {
	t.Helper()
	set := map[string]bool{}
	for _, g := range got {
		set[g] = true
	}
	if len(got) != len(want) {
		t.Errorf("%s: got %v, want %v", typ, got, want)
		return
	}
	for _, w := range want {
		if !set[w] {
			t.Errorf("%s: missing %q (got %v)", typ, w, got)
		}
	}
}

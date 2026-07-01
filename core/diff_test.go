package core

import (
	"testing"

	"github.com/monetakit/monetakit/adapterkit"
	"github.com/monetakit/monetakit/planfile"
)

func TestDiff(t *testing.T) {
	desired := planfile.IR{
		Routing: map[string]string{"US": "stripe", "BR": "paypal"},
		Plans: map[string]planfile.Plan{
			"pro": {
				Key: "plan:pro", Hash: "h_pro",
				Prices: map[string]planfile.LogicalPrice{
					"US": {Key: "plan:pro:price:US", Versions: []planfile.PriceVersion{{V: 1, Hash: "h_us_v1"}}},
					"BR": {Key: "plan:pro:price:BR", Versions: []planfile.PriceVersion{{V: 1, Hash: "h_br_v1"}}}, // paypal
				},
			},
			"free": {
				Key: "plan:free", Hash: "h_free",
				Prices: map[string]planfile.LogicalPrice{
					"US": {Key: "plan:free:price:US", Versions: []planfile.PriceVersion{{V: 1, Hash: "h_free_us"}}},
				},
			},
		},
	}
	live := adapterkit.CanonicalState{
		Managed: map[string]adapterkit.ManagedRef{
			"plan:pro":          {ID: "prod_x", Hash: "h_pro"}, // matches -> noop
			"plan:pro:price:US": {ID: "price_x", Hash: "OLD"},  // differs -> new_version
			"plan:legacy":       {ID: "prod_y", Hash: "x"},     // not desired -> archive
		},
	}

	got := map[string][]string{}
	for _, c := range Diff("stripe", desired, live).Changes {
		got[c.Type] = append(got[c.Type], c.Key)
	}

	// BR routes to paypal, so plan:pro:price:BR must NOT appear in the stripe diff.
	assertKeys(t, "create", got["create"], "plan:free", "plan:free:price:US")
	assertKeys(t, "new_version", got["new_version"], "plan:pro:price:US")
	assertKeys(t, "noop", got["noop"], "plan:pro")
	assertKeys(t, "archive", got["archive"], "plan:legacy")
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

package rating

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/monetakit/monetakit/planfile"
)

// The Go rater is the reference (live-verified against Stripe's invoices). This
// test asserts it reproduces the shared conformance vectors, so those vectors are
// the correct answers every other language's rater is held to.
func TestRatingConformance(t *testing.T) {
	b, err := os.ReadFile("../conformance/rating/vectors.json")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Vectors []struct {
			Name  string `json:"name"`
			Price struct {
				Amount        int    `json:"amount"`
				AmountDecimal string `json:"amountDecimal"`
				TiersMode     string `json:"tiersMode"`
				Tiers         []struct {
					UpTo          any    `json:"upTo"`
					AmountDecimal string `json:"amountDecimal"`
					FlatAmount    int    `json:"flatAmount"`
				} `json:"tiers"`
			} `json:"price"`
			Quantity *int64 `json:"quantity"`
			Usage    []struct {
				Quantity int64 `json:"quantity"`
				At       int64 `json:"at"`
			} `json:"usage"`
			Formula string `json:"formula"`
			Expect  struct {
				Amount int64 `json:"amount"`
				Error  bool  `json:"error"`
			} `json:"expect"`
		} `json:"vectors"`
	}
	if err := json.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}
	if len(doc.Vectors) == 0 {
		t.Fatal("no vectors")
	}

	for _, v := range doc.Vectors {
		t.Run(v.Name, func(t *testing.T) {
			pv := planfile.PriceVersion{Amount: v.Price.Amount, AmountDecimal: v.Price.AmountDecimal, TiersMode: v.Price.TiersMode}
			for _, tr := range v.Price.Tiers {
				pv.Tiers = append(pv.Tiers, planfile.PriceTier{UpTo: tr.UpTo, AmountDecimal: tr.AmountDecimal, FlatAmount: tr.FlatAmount})
			}

			var (
				c   Charge
				err error
			)
			if v.Usage != nil {
				pts := make([]UsagePoint, len(v.Usage))
				for i, u := range v.Usage {
					pts[i] = UsagePoint{Quantity: u.Quantity, At: u.At}
				}
				c, err = RateUsage(pv, pts, v.Formula)
			} else {
				c, err = RatePrice(pv, *v.Quantity)
			}
			if v.Expect.Error {
				if err == nil {
					t.Errorf("want an error, got amount %d", c.Amount)
				}
				return
			}
			if err != nil {
				t.Fatalf("rate: %v", err)
			}
			if c.Amount != v.Expect.Amount {
				t.Errorf("amount = %d, want %d", c.Amount, v.Expect.Amount)
			}
		})
	}
}

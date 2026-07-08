// Command fuzzgen deterministically generates the rating cross-fuzz corpus:
// random price/quantity cases rated by the Go reference rater, written as JSONL to
// conformance/rating/fuzz-corpus.jsonl. Both raters replay the corpus
// (rating/fuzz_test.go and packages/engine/test/fuzz.test.ts) to catch rounding /
// tier disagreements the hand-written vectors don't reach. All cases stay within
// the shared numeric domain (< 2^53) and use only valid decimals, so the two must
// agree exactly. Regenerate with `make fuzz-corpus`.
package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"math/rand"
	"os"

	"github.com/monetakit/monetakit/planfile"
	"github.com/monetakit/monetakit/rating"
)

const (
	seed  = 1
	cases = 300
	path  = "conformance/rating/fuzz-corpus.jsonl"
)

type tier struct {
	UpTo          any    `json:"upTo"`
	AmountDecimal string `json:"amountDecimal,omitempty"`
	FlatAmount    int64  `json:"flatAmount,omitempty"`
}

type price struct {
	Amount        int64  `json:"amount,omitempty"`
	AmountDecimal string `json:"amountDecimal,omitempty"`
	TiersMode     string `json:"tiersMode,omitempty"`
	Tiers         []tier `json:"tiers,omitempty"`
}

type fuzzCase struct {
	Price    price `json:"price"`
	Quantity int64 `json:"quantity"`
	Expect   struct {
		Amount int64 `json:"amount"`
	} `json:"expect"`
}

func main() {
	r := rand.New(rand.NewSource(seed))
	f, err := os.Create(path)
	if err != nil {
		panic(err)
	}
	defer f.Close()
	w := bufio.NewWriter(f)
	defer w.Flush()

	for i := 0; i < cases; i++ {
		p, q := gen(r)
		c, err := rating.RatePrice(toPV(p), q)
		if err != nil {
			panic(fmt.Sprintf("fuzzgen produced an invalid case #%d: %v (%+v q=%d)", i, err, p, q))
		}
		var fc fuzzCase
		fc.Price, fc.Quantity, fc.Expect.Amount = p, q, c.Amount
		b, _ := json.Marshal(fc)
		w.Write(b)
		w.WriteByte('\n')
	}
	fmt.Printf("wrote %d cases to %s\n", cases, path)
}

func gen(r *rand.Rand) (price, int64) {
	switch r.Intn(4) {
	case 0: // per-unit integer
		return price{Amount: int64(1 + r.Intn(10000))}, quantity(r, nil)
	case 1: // per-unit fractional (amount_decimal)
		return price{AmountDecimal: decimal(r)}, quantity(r, nil)
	default: // graduated or volume tiers
		mode := "graduated"
		if r.Intn(2) == 0 {
			mode = "volume"
		}
		ts, bounds := tiers(r)
		return price{TiersMode: mode, Tiers: ts}, quantity(r, bounds)
	}
}

// tiers builds 2..4 tiers with strictly increasing integer bounds and an "inf"
// last tier, so every quantity falls in some tier (no out-of-range error).
func tiers(r *rand.Rand) ([]tier, []int64) {
	n := 2 + r.Intn(3)
	ts := make([]tier, 0, n)
	var bounds []int64
	prev := int64(0)
	for i := 0; i < n; i++ {
		t := tier{AmountDecimal: decimal(r)}
		if r.Intn(2) == 0 {
			t.FlatAmount = int64(r.Intn(2000))
		}
		if i == n-1 {
			t.UpTo = "inf"
		} else {
			prev += int64(1 + r.Intn(500))
			t.UpTo = prev
			bounds = append(bounds, prev)
		}
		ts = append(ts, t)
	}
	return ts, bounds
}

// quantity is a random count, biased sometimes onto a tier boundary (and ±1) to
// stress the band math where graduated/volume raters are most likely to disagree.
func quantity(r *rand.Rand, bounds []int64) int64 {
	if len(bounds) > 0 && r.Intn(3) == 0 {
		return bounds[r.Intn(len(bounds))] + int64(r.Intn(3)) - 1 // b-1, b, b+1
	}
	return int64(r.Intn(200000))
}

// decimal returns a valid amount_decimal string (^\d+(\.\d+)?$) with 0..4 fraction
// digits — the domain both raters parse identically.
func decimal(r *rand.Rand) string {
	whole := r.Intn(500)
	d := r.Intn(5)
	if d == 0 {
		return fmt.Sprintf("%d", whole)
	}
	return fmt.Sprintf("%d.%0*d", whole, d, r.Intn(pow10(d)))
}

func pow10(n int) int {
	p := 1
	for i := 0; i < n; i++ {
		p *= 10
	}
	return p
}

func toPV(p price) planfile.PriceVersion {
	pv := planfile.PriceVersion{Amount: int(p.Amount), AmountDecimal: p.AmountDecimal, TiersMode: p.TiersMode}
	for _, t := range p.Tiers {
		pv.Tiers = append(pv.Tiers, planfile.PriceTier{UpTo: t.UpTo, AmountDecimal: t.AmountDecimal, FlatAmount: int(t.FlatAmount)})
	}
	return pv
}

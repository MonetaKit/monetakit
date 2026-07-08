package engine

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/monetakit/monetakit/adapterkit"
)

// The shared engine vectors pin period processing across languages: per-line
// amounts, the total, zero-total skip, and the exact idempotency key and
// description strings sent to the gateway. The TS twin
// (packages/engine/test/engine_conformance.test.ts) replays the same file.
func TestEngineConformance(t *testing.T) {
	b, err := os.ReadFile("../conformance/engine/vectors.json")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Vectors []struct {
			Name   string          `json:"name"`
			Period json.RawMessage `json:"period"`
			Expect struct {
				Amount int64 `json:"amount"`
				Lines  []struct {
					Key    string `json:"key"`
					Amount int64  `json:"amount"`
				} `json:"lines"`
				Skipped           bool   `json:"skipped"`
				NoChargeCall      bool   `json:"noChargeCall"`
				IdempotencyKey    string `json:"idempotencyKey"`
				ChargeDescription string `json:"chargeDescription"`
			} `json:"expect"`
		} `json:"vectors"`
	}
	if err := json.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}

	for _, v := range doc.Vectors {
		t.Run(v.Name, func(t *testing.T) {
			var p Period
			if err := json.Unmarshal(v.Period, &p); err != nil {
				t.Fatal(err)
			}
			gw := &recordingGW{}
			res, err := ProcessPeriod(gw, p)
			if err != nil {
				t.Fatal(err)
			}
			if res.Amount != v.Expect.Amount || res.Skipped != v.Expect.Skipped {
				t.Errorf("amount/skipped: got %d/%v, want %d/%v", res.Amount, res.Skipped, v.Expect.Amount, v.Expect.Skipped)
			}
			if len(res.Lines) != len(v.Expect.Lines) {
				t.Fatalf("lines: got %d, want %d", len(res.Lines), len(v.Expect.Lines))
			}
			for i, want := range v.Expect.Lines {
				if res.Lines[i].Key != want.Key || res.Lines[i].Amount != want.Amount {
					t.Errorf("line %d: got %s=%d, want %s=%d", i, res.Lines[i].Key, res.Lines[i].Amount, want.Key, want.Amount)
				}
			}
			if v.Expect.NoChargeCall {
				if gw.called {
					t.Error("a charge was made, want none")
				}
				return
			}
			if !gw.called {
				t.Fatal("no charge was made")
			}
			if gw.opts.IdempotencyKey != v.Expect.IdempotencyKey {
				t.Errorf("idempotency key: got %q, want %q", gw.opts.IdempotencyKey, v.Expect.IdempotencyKey)
			}
			if gw.opts.Description != v.Expect.ChargeDescription {
				t.Errorf("description: got %q, want %q", gw.opts.Description, v.Expect.ChargeDescription)
			}
			if int64(gw.money.Amount) != v.Expect.Amount || gw.money.Currency != p.Currency {
				t.Errorf("charged: got %d %s, want %d %s", gw.money.Amount, gw.money.Currency, v.Expect.Amount, p.Currency)
			}
		})
	}
}

type recordingGW struct {
	called bool
	money  adapterkit.Money
	opts   adapterkit.ChargeOpts
}

func (g *recordingGW) Charge(token string, m adapterkit.Money, o adapterkit.ChargeOpts) (adapterkit.ChargeResult, error) {
	g.called, g.money, g.opts = true, m, o
	return adapterkit.ChargeResult{Status: "succeeded", ProviderRef: "pi_x"}, nil
}

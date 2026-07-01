package adapterkit

import (
	"testing"

	"github.com/monetakit/monetakit/planfile"
)

// fakeProvider lets us drive Negotiate with arbitrary capabilities.
type fakeProvider struct{ caps Capabilities }

func (f fakeProvider) Name() string               { return "fake" }
func (f fakeProvider) Capabilities() Capabilities { return f.caps }
func (fakeProvider) Charge(string, Money, ChargeOpts) (ChargeResult, error) {
	return ChargeResult{}, nil
}
func (fakeProvider) Vault(any) (string, error)                    { return "", nil }
func (fakeProvider) Read() (CanonicalState, error)                { return CanonicalState{}, nil }
func (fakeProvider) Diff(planfile.IR, CanonicalState) Plan        { return Plan{} }
func (fakeProvider) Apply(planfile.IR, Plan) (ApplyResult, error) { return ApplyResult{}, nil }

func meteredPlan() planfile.Plan {
	return planfile.Plan{
		Billing: planfile.BillingCycle{UsageType: "metered", Phases: []planfile.Phase{{Kind: "recurring"}}},
	}
}

func multiPhasePlan() planfile.Plan {
	return planfile.Plan{
		Billing: planfile.BillingCycle{UsageType: "licensed", Phases: []planfile.Phase{{Kind: "trial"}, {Kind: "recurring"}}},
	}
}

func TestNegotiate(t *testing.T) {
	tests := []struct {
		name    string
		plan    planfile.Plan
		caps    Capabilities
		wantLen int
	}{
		{"metered unsupported", meteredPlan(), Capabilities{UsageMetering: false, MultiPhase: true}, 1},
		{"metered supported", meteredPlan(), Capabilities{UsageMetering: true, MultiPhase: true}, 0},
		{"multiphase unsupported", multiPhasePlan(), Capabilities{UsageMetering: true, MultiPhase: false}, 1},
		{"delegated on pure gateway", func() planfile.Plan {
			p := multiPhasePlan()
			p.ManagedBy = "provider"
			return p
		}(), Capabilities{UsageMetering: true, MultiPhase: true, RecurringEngine: "none"}, 1},
		{"all supported", multiPhasePlan(), Capabilities{UsageMetering: true, MultiPhase: true, RecurringEngine: "native"}, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ir := planfile.IR{Plans: map[string]planfile.Plan{"p": tt.plan}}
			got := Negotiate(ir, fakeProvider{caps: tt.caps})
			if len(got) != tt.wantLen {
				t.Errorf("problems = %d %v, want %d", len(got), got, tt.wantLen)
			}
		})
	}
}

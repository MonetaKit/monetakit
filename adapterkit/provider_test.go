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
func (fakeProvider) Vault(any) (string, error)             { return "", nil }
func (fakeProvider) Read() (CanonicalState, error)         { return CanonicalState{}, nil }
func (fakeProvider) Diff(planfile.IR, CanonicalState) Plan { return Plan{} }
func (fakeProvider) Apply(planfile.IR, CanonicalState, Plan) (ApplyResult, error) {
	return ApplyResult{}, nil
}

func product(managedBy string) planfile.Product {
	return planfile.Product{ManagedBy: managedBy}
}

func TestNegotiate(t *testing.T) {
	tests := []struct {
		name    string
		product planfile.Product
		caps    Capabilities
		wantLen int
	}{
		{"self-managed ok", product("self"), Capabilities{RecurringEngine: "native"}, 0},
		{"provider with a native engine ok", product("provider"), Capabilities{RecurringEngine: "native"}, 0},
		{"provider on a pure gateway", product("provider"), Capabilities{RecurringEngine: "none"}, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ir := planfile.IR{Products: map[string]planfile.Product{"p": tt.product}}
			got := Negotiate(ir, fakeProvider{caps: tt.caps})
			if len(got) != tt.wantLen {
				t.Errorf("problems = %d %v, want %d", len(got), got, tt.wantLen)
			}
		})
	}
}

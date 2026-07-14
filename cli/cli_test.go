package cli_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/monetakit/monetakit/adapterkit"
	"github.com/monetakit/monetakit/cli"
	"github.com/monetakit/monetakit/planfile"
)

// fakeProvider records usage reports — enough to prove the injection seam
// wires a registered adapter through to a command.
type fakeProvider struct{ reported []adapterkit.UsageEvent }

func (f *fakeProvider) Name() string                          { return "fake" }
func (f *fakeProvider) Capabilities() adapterkit.Capabilities { return adapterkit.Capabilities{} }
func (f *fakeProvider) Charge(string, adapterkit.Money, adapterkit.ChargeOpts) (adapterkit.ChargeResult, error) {
	return adapterkit.ChargeResult{}, errors.New("no")
}
func (f *fakeProvider) Vault(any) (string, error) { return "", errors.New("no") }
func (f *fakeProvider) Read() (adapterkit.CanonicalState, error) {
	return adapterkit.CanonicalState{}, nil
}
func (f *fakeProvider) Diff(planfile.IR, adapterkit.CanonicalState) adapterkit.Plan {
	return adapterkit.Plan{}
}
func (f *fakeProvider) Apply(planfile.IR, adapterkit.CanonicalState, adapterkit.Plan) (adapterkit.ApplyResult, error) {
	return adapterkit.ApplyResult{}, nil
}
func (f *fakeProvider) ReportUsage(events []adapterkit.UsageEvent) error {
	f.reported = append(f.reported, events...)
	return nil
}

func TestWithProviderWiresThroughToCommands(t *testing.T) {
	fake := &fakeProvider{}
	var gotCfg cli.ProviderConfig
	err := cli.Run(context.Background(),
		[]string{"usage", "--provider", "fake", "--customer", "cus_1", "--feature", "apiCalls", "--qty", "3"},
		cli.WithProvider("fake", func(ctx context.Context, cfg cli.ProviderConfig) (adapterkit.PaymentProvider, error) {
			gotCfg = cfg
			return fake, nil
		}),
	)
	if err != nil {
		t.Fatal(err)
	}
	if len(fake.reported) != 1 || fake.reported[0].Quantity != 3 || fake.reported[0].Customer != "cus_1" {
		t.Errorf("reported = %+v", fake.reported)
	}
	if gotCfg != (cli.ProviderConfig{}) {
		t.Errorf("usage has no Planfile context; cfg = %+v, want zero", gotCfg)
	}
}

func TestFactoryErrorSurfaces(t *testing.T) {
	err := cli.Run(context.Background(),
		[]string{"usage", "--provider", "broken", "--customer", "c", "--feature", "f", "--qty", "1"},
		cli.WithProvider("broken", func(context.Context, cli.ProviderConfig) (adapterkit.PaymentProvider, error) {
			return nil, errors.New("bad credentials")
		}),
	)
	if err == nil || !strings.Contains(err.Error(), "bad credentials") {
		t.Errorf("err = %v, want factory failure surfaced", err)
	}
}

// A loadout without the routed adapter points at moneta-full — the
// self-healing path from docs/DISTRIBUTION.md.
func TestUnregisteredAdapterSelfHeals(t *testing.T) {
	err := cli.Run(context.Background(),
		[]string{"import", "--from", "paypay"})
	if err == nil || !strings.Contains(err.Error(), "moneta-full") {
		t.Errorf("err = %v, want a pointer to moneta-full", err)
	}
}

func TestUnknownCommandIsUsageError(t *testing.T) {
	err := cli.Run(context.Background(), []string{"frobnicate"})
	if !errors.Is(err, cli.ErrUsage) {
		t.Errorf("err = %v, want ErrUsage", err)
	}
}

func TestNoArgsPrintsUsageWithoutError(t *testing.T) {
	if err := cli.Run(context.Background(), nil); err != nil {
		t.Errorf("bare invocation should not error, got %v", err)
	}
}

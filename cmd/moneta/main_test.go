package main

import (
	"os"
	"testing"

	"github.com/rogpeppe/go-internal/testscript"
)

// TestMain lets testscript invoke this binary as `moneta` inside scripts.
func TestMain(m *testing.M) {
	os.Exit(testscript.RunMain(m, map[string]func() int{
		"moneta": func() int { main(); return 0 },
	}))
}

// TestScripts runs the CLI end-to-end via testdata/script/*.txtar.
func TestScripts(t *testing.T) {
	testscript.Run(t, testscript.Params{Dir: "testdata/script"})
}

func TestProviderForPromptPay(t *testing.T) {
	p := providerFor("promptpay")
	if p == nil {
		t.Fatal("providerFor(\"promptpay\") returned nil")
	}
	if p.Name() != "promptpay" {
		t.Errorf("Name() = %q, want promptpay", p.Name())
	}
	if got := p.Capabilities().RecurringEngine; got != "none" {
		t.Errorf("RecurringEngine = %q, want none", got)
	}
}

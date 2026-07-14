// Package cli is the public seam every moneta distribution loadout builds on
// (docs/DISTRIBUTION.md): one CLI, composed at compile time by a thin main
// that registers its adapter set. The exported surface is deliberately
// minimal — Run, an opaque Option, and WithProvider — so the command tree,
// flags, and output formats (which live in internal/cli) never freeze into
// public API.
//
//	func main() {
//		err := cli.Run(context.Background(), os.Args[1:],
//			cli.WithProvider("stripe", func(ctx context.Context, cfg cli.ProviderConfig) (adapterkit.PaymentProvider, error) {
//				return stripe.New(), nil
//			}),
//		)
//		// translate err to an exit code (see cmd/moneta)
//	}
package cli

import (
	"context"

	"github.com/monetakit/monetakit/adapterkit"
	icli "github.com/monetakit/monetakit/internal/cli"
)

// ErrUsage marks a command-line usage error; mains conventionally translate
// it to exit code 2. Test with errors.Is.
var ErrUsage = icli.ErrUsage

// ProviderConfig is what the Planfile's provider block declares about the
// targeted account. Zero-valued for commands with no Planfile context.
type ProviderConfig struct {
	Mode    string // "test" | "live" (Planfile `provider "x" { mode = ... }`)
	Account string // optional account identifier
}

// ProviderFactory constructs a PSP adapter for one invocation. Construction
// must not perform network I/O; it may fail (bad configuration).
type ProviderFactory func(ctx context.Context, cfg ProviderConfig) (adapterkit.PaymentProvider, error)

// Option configures a Run invocation. Opaque by design.
type Option func(*options)

type options struct {
	providers map[string]icli.ProviderFactory
}

// WithProvider registers an adapter under the name Planfiles route to.
// Registration is explicit — a reviewable line in a loadout's main — never an
// import side effect.
func WithProvider(name string, f ProviderFactory) Option {
	return func(o *options) {
		o.providers[name] = func(ctx context.Context, cfg icli.ProviderConfig) (adapterkit.PaymentProvider, error) {
			return f(ctx, ProviderConfig(cfg))
		}
	}
}

// Run executes one CLI invocation. args excludes the program name. The error
// is nil on success, ErrUsage-wrapped for usage errors; exit-code translation
// belongs to the caller's main.
func Run(ctx context.Context, args []string, opts ...Option) error {
	o := &options{providers: map[string]icli.ProviderFactory{}}
	for _, opt := range opts {
		opt(o)
	}
	return icli.Run(ctx, args, icli.Config{Providers: o.providers})
}

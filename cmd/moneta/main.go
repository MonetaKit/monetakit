// Command moneta is the MonetaKit CLI's core loadout: the shared CLI (cli
// package) plus the core-tier adapters. Other loadouts (moneta-full,
// build-your-own) are thin mains like this one with a different registration
// list — see docs/DISTRIBUTION.md.
package main

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/monetakit/monetakit/adapterkit"
	"github.com/monetakit/monetakit/adapters/stripe"
	"github.com/monetakit/monetakit/cli"
)

func main() {
	os.Exit(run())
}

func run() int {
	err := cli.Run(context.Background(), os.Args[1:],
		cli.WithProvider("stripe", func(ctx context.Context, cfg cli.ProviderConfig) (adapterkit.PaymentProvider, error) {
			return stripe.New(), nil
		}),
	)
	switch {
	case err == nil:
		return 0
	case errors.Is(err, cli.ErrUsage):
		return 2
	default:
		fmt.Fprintln(os.Stderr, "moneta:", err)
		return 1
	}
}

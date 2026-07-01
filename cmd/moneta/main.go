// Command moneta is the MonetaKit CLI: author pricing in the Planfile format,
// plan/apply it to any PSP. Single static binary (brew / curl | sh); also shipped
// via the `monetakit` npm package as a thin binary installer.
package main

import (
	"fmt"
	"os"

	"github.com/monetakit/monetakit/adapters/stripe" // bundled first-class adapter
	"github.com/monetakit/monetakit/core"
)

func main() {
	_ = stripe.New() // bundled; other adapters installed on demand
	_ = core.Version

	if len(os.Args) < 2 {
		usage()
		return
	}
	switch os.Args[1] {
	case "plan":
		fmt.Println("moneta plan: TODO — compile *.pf.hcl -> IR, diff each PSP (fan-out)")
	case "apply":
		fmt.Println("moneta apply: TODO — apply plan incl. immutable-price migrations")
	case "import":
		fmt.Println("moneta import: TODO — read a PSP catalog, decompile to a Planfile")
	case "-h", "--help", "help":
		usage()
	default:
		fmt.Fprintf(os.Stderr, "unknown command: %s\n", os.Args[1])
		usage()
		os.Exit(2)
	}
}

func usage() {
	fmt.Println(`moneta — MonetaKit CLI (pricing & subscriptions as code, PSP-agnostic)

usage:
  moneta plan      diff your Planfile against each PSP's live state
  moneta apply     apply changes (with existing-subscriber migration semantics)
  moneta import    import an existing PSP catalog into a Planfile`)
}

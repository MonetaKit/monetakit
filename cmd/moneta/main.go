// Command moneta is the MonetaKit CLI: author pricing in the Planfile format,
// plan/apply it to any PSP. Single static binary (brew / curl | sh); also shipped
// via the `monetakit` npm package as a thin binary installer.
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	_ "github.com/monetakit/monetakit/adapters/stripe" // bundled first-class adapter
	"github.com/monetakit/monetakit/planfile"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		return
	}
	switch os.Args[1] {
	case "compile":
		cmdCompile(os.Args[2:])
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

// cmdCompile: *.pf.hcl -> IR (schema-validated) -> planfile.lock.json.
func cmdCompile(args []string) {
	path := "examples/Planfile"
	if len(args) > 0 {
		path = args[0]
	}
	ir, err := planfile.Compile([]string{path})
	if err != nil {
		die(err)
	}
	if err := planfile.ValidateIR(ir); err != nil {
		die(err)
	}
	out, err := json.MarshalIndent(ir, "", "  ")
	if err != nil {
		die(err)
	}
	lock := filepath.Join(filepath.Dir(path), "planfile.lock.json")
	if err := os.WriteFile(lock, append(out, '\n'), 0o644); err != nil {
		die(err)
	}
	fmt.Printf("compiled %s -> %s  (%d features, %d plans, schema-valid)\n",
		path, lock, len(ir.Features), len(ir.Plans))
}

func die(err error) {
	fmt.Fprintln(os.Stderr, "moneta:", err)
	os.Exit(1)
}

func usage() {
	fmt.Println(`moneta — MonetaKit CLI (pricing & subscriptions as code, PSP-agnostic)

usage:
  moneta compile   compile a Planfile to planfile.lock.json (schema-validated)
  moneta plan      diff your Planfile against each PSP's live state
  moneta apply     apply changes (with existing-subscriber migration semantics)
  moneta import    import an existing PSP catalog into a Planfile`)
}

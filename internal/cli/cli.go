// Package cli is the moneta CLI's implementation: one subcommand tree shared
// by every distribution loadout (see docs/DISTRIBUTION.md). The public seam
// is the tiny cli package at the repo root; everything here is internal so
// the command tree, flags, and output formats never become frozen API.
package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/monetakit/monetakit/adapterkit"
	"github.com/monetakit/monetakit/core"
	"github.com/monetakit/monetakit/entitlements"
	"github.com/monetakit/monetakit/planfile"
)

// ErrUsage marks a command-line usage error (unknown command); mains translate
// it to exit code 2, keeping the historical behavior.
var ErrUsage = errors.New("usage error")

// ProviderConfig is what a Planfile's provider block declares about the
// account being targeted. Zero-valued when a command has no Planfile context
// (import, usage).
type ProviderConfig struct {
	Mode    string
	Account string
}

// ProviderFactory constructs a PSP adapter. Registered per loadout by the
// binary's main via the public seam.
type ProviderFactory func(ctx context.Context, cfg ProviderConfig) (adapterkit.PaymentProvider, error)

// Config is the per-loadout wiring Run receives from the public seam.
type Config struct {
	Providers map[string]ProviderFactory
}

// Run dispatches one CLI invocation. args excludes the program name.
func Run(ctx context.Context, args []string, cfg Config) error {
	r := &runner{ctx: ctx, providers: cfg.Providers}
	if len(args) < 1 {
		usage()
		return nil
	}
	switch args[0] {
	case "compile":
		return cmdCompile(args[1:])
	case "plan":
		return r.cmdPlan(args[1:])
	case "apply":
		return r.cmdApply(args[1:])
	case "import":
		return r.cmdImport(args[1:])
	case "usage":
		return r.cmdUsage(args[1:])
	case "check":
		return cmdCheck(args[1:])
	case "drift":
		return cmdDrift(args[1:])
	case "codegen":
		return cmdCodegen(args[1:])
	case "-h", "--help", "help":
		usage()
		return nil
	default:
		fmt.Fprintf(os.Stderr, "unknown command: %s\n", args[0])
		usage()
		return fmt.Errorf("%w: unknown command %q", ErrUsage, args[0])
	}
}

// runner carries the per-invocation wiring the provider-touching commands need.
type runner struct {
	ctx       context.Context
	providers map[string]ProviderFactory
}

// providerFor resolves a registered adapter. (nil, nil) means "not in this
// loadout" — callers print notBundled and skip; a non-nil error means the
// factory itself failed to construct.
func (r *runner) providerFor(name string, cfg ProviderConfig) (adapterkit.PaymentProvider, error) {
	f, ok := r.providers[name]
	if !ok {
		return nil, nil
	}
	p, err := f(r.ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("provider %s: %w", name, err)
	}
	return p, nil
}

// providerConfig extracts the Planfile's provider block for name.
func providerConfig(ir planfile.IR, name string) ProviderConfig {
	p := ir.Providers[name]
	return ProviderConfig{Mode: p.Mode, Account: p.Account}
}

// notBundled is the self-healing pointer shown when a Planfile routes to an
// adapter this loadout wasn't compiled with (docs/DISTRIBUTION.md).
func notBundled(name string) string {
	return fmt.Sprintf("adapter %q is not compiled into this binary — community-certified adapters ship in moneta-full (github.com/MonetaKit/contrib); to compose your own loadout see docs/DISTRIBUTION.md", name)
}

// cmdCompile: *.pf.hcl -> IR (schema-validated) -> planfile.lock.json.
func cmdCompile(args []string) error {
	path := planfilePath(args)
	ir, err := planfile.Compile([]string{path})
	if err != nil {
		return err
	}
	if err := planfile.ValidateIR(ir); err != nil {
		return err
	}
	out, err := json.MarshalIndent(ir, "", "  ")
	if err != nil {
		return err
	}
	lock := filepath.Join(filepath.Dir(path), "planfile.lock.json")
	if err := os.WriteFile(lock, append(out, '\n'), 0o644); err != nil {
		return err
	}
	fmt.Printf("compiled %s -> %s  (%d features, %d products, schema-valid)\n",
		path, lock, len(ir.Features), len(ir.Products))
	printCatalog(ir)
	return nil
}

// printCatalog lists products/prices with human-readable amounts, so a mistake
// (e.g. twd 100 = NT$1.00 when you meant NT$100) is visible before apply.
func printCatalog(ir planfile.IR) {
	pks := make([]string, 0, len(ir.Products))
	for k := range ir.Products {
		pks = append(pks, k)
	}
	sort.Strings(pks)
	for _, pk := range pks {
		p := ir.Products[pk]
		fmt.Printf("  %s\n", p.Key)
		labels := make([]string, 0, len(p.Prices))
		for l := range p.Prices {
			labels = append(labels, l)
		}
		sort.Strings(labels)
		for _, l := range labels {
			lp := p.Prices[l]
			fmt.Printf("    %-18s %s\n", l, describePrice(lp))
		}
	}
}

// priceDesc returns the human-readable amount for a price key (empty for
// product/meter keys), used to annotate `moneta plan` diff lines.
func priceDesc(ir planfile.IR, key string) string {
	for _, p := range ir.Products {
		for _, lp := range p.Prices {
			if lp.Key == key {
				return describePrice(lp)
			}
		}
	}
	return ""
}

func describePrice(lp planfile.LogicalPrice) string {
	ver := lp.Versions[len(lp.Versions)-1]
	cadence, meter := "one-time", ""
	if lp.Recurring != nil {
		cadence = "/" + string(lp.Recurring.Interval)
		if lp.Recurring.UsageType == "metered" {
			meter = "  (metered: " + lp.Recurring.Meter + ")"
		}
	}
	switch {
	case len(ver.Tiers) > 0:
		return fmt.Sprintf("tiered x%d  %s%s", len(ver.Tiers), cadence, meter)
	case ver.AmountDecimal != "":
		return fmt.Sprintf("%s %s per unit  %s%s", ver.AmountDecimal, strings.ToUpper(lp.Currency), cadence, meter)
	default:
		return fmt.Sprintf("%s  %s%s", planfile.FormatAmount(int64(ver.Amount), lp.Currency), cadence, meter)
	}
}

// cmdPlan: compile the Planfile, then diff it against each provider's live state.
func (r *runner) cmdPlan(args []string) error {
	jsonOut := false
	var rest []string
	for _, a := range args {
		if a == "--json" {
			jsonOut = true
		} else {
			rest = append(rest, a)
		}
	}
	path := planfilePath(rest)
	ir, err := planfile.Compile([]string{path})
	if err != nil {
		return err
	}
	if err := planfile.ValidateIR(ir); err != nil {
		return err
	}

	names := make([]string, 0, len(ir.Providers))
	for n := range ir.Providers {
		names = append(names, n)
	}
	sort.Strings(names)

	// --json keeps stdout pure: human notes go to stderr, the plan array to stdout.
	info := os.Stdout
	if jsonOut {
		info = os.Stderr
	} else {
		fmt.Printf("planning %s across %d provider(s): %v\n\n", path, len(names), names)
	}

	var outputs []core.PlanOutput
	for _, name := range names {
		prov, err := r.providerFor(name, providerConfig(ir, name))
		if err != nil {
			fmt.Fprintf(info, "%s: %v\n\n", name, err)
			continue
		}
		if prov == nil {
			fmt.Fprintf(info, "%s: %s\n\n", name, notBundled(name))
			continue
		}
		if problems := adapterkit.Negotiate(ir, prov); len(problems) > 0 {
			fmt.Fprintf(info, "%s: %d compatibility problem(s):\n", name, len(problems))
			for _, p := range problems {
				fmt.Fprintf(info, "  ! %s\n", p)
			}
			fmt.Fprintln(info)
		}
		live, err := prov.Read()
		if err != nil {
			fmt.Fprintf(info, "%s: read failed: %v\n\n", name, err)
			continue
		}
		plan := core.Diff(name, ir, live)
		enrichAffected(prov, live, &plan)
		if jsonOut {
			outputs = append(outputs, core.PlanJSON(plan, ir))
		} else {
			fmt.Println(core.FormatWith(plan, func(key string) string { return priceDesc(ir, key) }))
		}
	}

	if jsonOut {
		out, _ := json.MarshalIndent(outputs, "", "  ")
		fmt.Println(string(out))
	}
	return nil
}

// cmdApply: compile, then reconcile each provider (create/update/new_version;
// archive only with --prune, per prevent-destroy).
func (r *runner) cmdApply(args []string) error {
	prune := false
	var rest []string
	for _, a := range args {
		if a == "--prune" {
			prune = true
			continue
		}
		rest = append(rest, a)
	}

	path := planfilePath(rest)
	ir, err := planfile.Compile([]string{path})
	if err != nil {
		return err
	}
	if err := planfile.ValidateIR(ir); err != nil {
		return err
	}

	names := make([]string, 0, len(ir.Providers))
	for n := range ir.Providers {
		names = append(names, n)
	}
	sort.Strings(names)

	for _, name := range names {
		prov, err := r.providerFor(name, providerConfig(ir, name))
		if err != nil {
			fmt.Printf("%s: %v\n", name, err)
			continue
		}
		if prov == nil {
			fmt.Printf("%s: %s\n", name, notBundled(name))
			continue
		}
		if problems := adapterkit.Negotiate(ir, prov); len(problems) > 0 {
			fmt.Printf("%s: refusing to apply — %d compatibility problem(s):\n", name, len(problems))
			for _, p := range problems {
				fmt.Printf("  ! %s\n", p)
			}
			continue
		}
		live, err := prov.Read()
		if err != nil {
			fmt.Printf("%s: read failed: %v\n", name, err)
			continue
		}
		plan := prov.Diff(ir, live)
		if !prune {
			plan.Changes = dropArchives(name, plan.Changes)
		}
		res, err := prov.Apply(ir, live, plan)
		if err != nil {
			fmt.Printf("%s: apply failed: %v\n", name, err)
			continue
		}
		fmt.Printf("%s: applied %d change(s)\n", name, len(res.Applied))
		for _, c := range res.Applied {
			fmt.Printf("  %s %-30s %s\n", symbolFor(c.Type), c.Key, res.ProviderIDs[c.Key])
		}
		for _, m := range res.Migrations {
			fmt.Printf("  migrated %s: %s -> %s (%s)\n", m.Key, m.FromID, m.ToID, m.Policy)
		}
		writeMigrations(filepath.Dir(path), name, res.Migrations)

		// Pin resolved price ids (created this run ∪ already-managed) into the IR
		// so the lock records them for the runtime SDK to resolve slug -> price id.
		ids := map[string]string{}
		for k, ref := range live.Managed {
			ids[k] = ref.ID
		}
		for k, id := range res.ProviderIDs {
			ids[k] = id
		}
		core.BindProviderIDs(ir, name, ids)
	}

	// Rewrite the lock with the resolved provider ids.
	if out, err := json.MarshalIndent(ir, "", "  "); err == nil {
		lock := filepath.Join(filepath.Dir(path), "planfile.lock.json")
		_ = os.WriteFile(lock, append(out, '\n'), 0o644)
	}
	return nil
}

type migrationRecord struct {
	Index     int    `json:"index"`
	Provider  string `json:"provider"`
	Key       string `json:"key"`
	FromID    string `json:"fromId"`
	ToID      string `json:"toId"`
	Policy    string `json:"policy"`
	AppliedAt string `json:"appliedAt"`
}

// writeMigrations appends grandfather migrations to the committed ledger under
// <baseDir>/migrations/NNNN_<slug>.json (like DB migrations).
func writeMigrations(baseDir, provider string, migs []adapterkit.Migration) {
	if len(migs) == 0 {
		return
	}
	dir := filepath.Join(baseDir, "migrations")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		fmt.Fprintln(os.Stderr, "moneta:", err)
		return
	}
	idx := nextMigrationIndex(dir)
	for _, m := range migs {
		idx++
		rec := migrationRecord{idx, provider, m.Key, m.FromID, m.ToID, m.Policy, time.Now().UTC().Format(time.RFC3339)}
		data, _ := json.MarshalIndent(rec, "", "  ")
		fn := fmt.Sprintf("%04d_%s.json", idx, slug(m.Key))
		if err := os.WriteFile(filepath.Join(dir, fn), append(data, '\n'), 0o644); err != nil {
			fmt.Fprintln(os.Stderr, "moneta:", err)
			continue
		}
		fmt.Printf("  ledger: migrations/%s\n", fn)
	}
}

func nextMigrationIndex(dir string) int {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0
	}
	max := 0
	for _, e := range entries {
		name := e.Name()
		if i := strings.IndexByte(name, '_'); i > 0 {
			if n, err := strconv.Atoi(name[:i]); err == nil && n > max {
				max = n
			}
		}
	}
	return max
}

func slug(key string) string {
	var b strings.Builder
	for _, r := range key {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	return b.String()
}

// dropArchives removes archive changes and warns (prevent-destroy: omission is
// not deletion). Use --prune to archive.
func dropArchives(provider string, changes []adapterkit.PlanChange) []adapterkit.PlanChange {
	kept := changes[:0:0]
	n := 0
	for _, c := range changes {
		if c.Type == "archive" {
			n++
			continue
		}
		kept = append(kept, c)
	}
	if n > 0 {
		fmt.Printf("%s: %d managed object(s) no longer in the Planfile — NOT archived (prevent-destroy). Re-run with --prune to archive.\n", provider, n)
	}
	return kept
}

// cmdImport: read a PSP catalog and decompile it into a Planfile.
func (r *runner) cmdImport(args []string) error {
	from, out := "stripe", "Planfile.imported"
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--from":
			if i+1 < len(args) {
				from = args[i+1]
				i++
			}
		case "--out":
			if i+1 < len(args) {
				out = args[i+1]
				i++
			}
		}
	}
	prov, err := r.providerFor(from, ProviderConfig{})
	if err != nil {
		return err
	}
	if prov == nil {
		return errors.New(notBundled(from))
	}
	live, err := prov.Read()
	if err != nil {
		return err
	}
	hcl, err := planfile.Decompile(core.ImportIR(live, from))
	if err != nil {
		return err
	}
	if err := os.WriteFile(out, []byte(hcl), 0o644); err != nil {
		return err
	}
	fmt.Printf("imported from %s -> %s\n", from, out)
	return nil
}

// enrichAffected fills PlanChange.AffectedSubscriptions for impactful changes
// (new_version / archive on an existing price) when the provider can count active
// subscriptions — the major-impact indicator shown in plan / plan --json.
func enrichAffected(prov adapterkit.PaymentProvider, live adapterkit.CanonicalState, plan *adapterkit.Plan) {
	sc, ok := prov.(adapterkit.SubscriptionCounter)
	if !ok {
		return
	}
	for i := range plan.Changes {
		c := &plan.Changes[i]
		if c.Type != "new_version" && c.Type != "archive" {
			continue
		}
		id := live.Managed[c.Key].ID
		if id == "" {
			continue
		}
		if n, err := sc.CountActiveSubscriptions(id); err == nil {
			c.AffectedSubscriptions = n
		}
	}
}

// cmdCodegen: generate TS feature/product name types from the Planfile.
//
//	moneta codegen [--out monetakit.gen.ts] [Planfile]
func cmdCodegen(args []string) error {
	out := ""
	var rest []string
	for i := 0; i < len(args); i++ {
		if args[i] == "--out" && i+1 < len(args) {
			out, i = args[i+1], i+1
		} else {
			rest = append(rest, args[i])
		}
	}
	ir, err := planfile.Compile([]string{planfilePath(rest)})
	if err != nil {
		return err
	}
	code := planfile.GenerateTypeScript(ir)
	if out == "" {
		fmt.Print(code)
		return nil
	}
	if err := os.WriteFile(out, []byte(code), 0o644); err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "wrote %s (%d features, %d products)\n", out, len(ir.Features), len(ir.Products))
	return nil
}

// cmdDrift: show the out-of-band catalog drift timeline (webhookd's --drift-ledger).
//
//	moneta drift [--ledger drift.jsonl] [--json]
func cmdDrift(args []string) error {
	jsonOut := false
	ledger := "drift.jsonl"
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--json":
			jsonOut = true
		case "--ledger":
			if i+1 < len(args) {
				ledger = args[i+1]
				i++
			}
		}
	}
	entries, err := core.ReadDrift(ledger)
	if err != nil {
		return err
	}
	if jsonOut {
		out, _ := json.MarshalIndent(entries, "", "  ")
		fmt.Println(string(out))
		return nil
	}

	display, structural := 0, 0
	for _, e := range entries {
		if e.Kind == "structural" {
			structural++
		} else {
			display++
		}
	}
	fmt.Printf("drift ledger (%s): %d entries — %d display, %d structural\n", ledger, len(entries), display, structural)
	for _, e := range entries {
		kind, warn := e.Kind, ""
		if e.Kind == "structural" {
			kind, warn = "STRUCTURAL", "  ⚠ major impact"
			if e.Impact != nil && e.Impact.AffectedSubscriptions > 0 {
				warn = fmt.Sprintf("  ⚠ %d subscription(s) affected", e.Impact.AffectedSubscriptions)
			}
		}
		fmt.Printf("  #%d  %s  %-10s  %-28s  %s: %q → %q  — %s%s\n",
			e.Index, e.DetectedAt, kind, e.Key, e.Field, e.Before, e.After, e.Reason, warn)
	}
	return nil
}

// cmdUsage: report a metered-usage event to a PSP.
//
//	moneta usage --customer cus_x --feature apiCalls --qty 5 [--id key] [--provider stripe]
func (r *runner) cmdUsage(args []string) error {
	from, customer, feature, id := "stripe", "", "", ""
	qty := 0
	for i := 0; i < len(args); i++ {
		next := func() string {
			if i+1 < len(args) {
				i++
				return args[i]
			}
			return ""
		}
		switch args[i] {
		case "--provider":
			from = next()
		case "--customer":
			customer = next()
		case "--feature":
			feature = next()
		case "--qty":
			qty, _ = strconv.Atoi(next())
		case "--id":
			id = next()
		}
	}
	if customer == "" || feature == "" {
		return fmt.Errorf("usage: --customer and --feature are required")
	}
	prov, err := r.providerFor(from, ProviderConfig{})
	if err != nil {
		return err
	}
	if prov == nil {
		return errors.New(notBundled(from))
	}
	reporter, ok := prov.(adapterkit.UsageReporter)
	if !ok {
		return fmt.Errorf("provider %q does not support usage reporting", from)
	}
	if err := reporter.ReportUsage([]adapterkit.UsageEvent{
		{Feature: feature, Customer: customer, Quantity: qty, Identifier: id},
	}); err != nil {
		return err
	}
	fmt.Printf("reported %d %s for %s via %s\n", qty, feature, customer, from)
	return nil
}

// cmdCheck: evaluate an entitlement against a compiled Planfile lock — the Go
// twin of the SDK's check(), reading the same planfile.lock.json an app ships.
//
//	moneta check --product pro --feature apiCalls [--usage apiCalls=120000,seats=3] [--lock planfile.lock.json] [--json]
func cmdCheck(args []string) error {
	lock, product, feature, usageStr := "planfile.lock.json", "", "", ""
	jsonOut := false
	for i := 0; i < len(args); i++ {
		next := func() string {
			if i+1 < len(args) {
				i++
				return args[i]
			}
			return ""
		}
		switch args[i] {
		case "--lock":
			lock = next()
		case "--product":
			product = next()
		case "--feature":
			feature = next()
		case "--usage":
			usageStr = next()
		case "--json":
			jsonOut = true
		}
	}
	if product == "" || feature == "" {
		return fmt.Errorf("check: --product and --feature are required")
	}

	b, err := os.ReadFile(lock)
	if err != nil {
		return err
	}
	var ir planfile.IR
	if err := json.Unmarshal(b, &ir); err != nil {
		return fmt.Errorf("parse lock %s: %w", lock, err)
	}
	usage, err := parseUsage(usageStr)
	if err != nil {
		return err
	}

	res := entitlements.Check(ir, entitlements.Customer{Product: product, Usage: usage}, feature)

	if jsonOut {
		out, _ := json.MarshalIndent(res, "", "  ")
		fmt.Println(string(out))
		return nil
	}
	verdict := "denied"
	if res.Allowed {
		verdict = "allowed"
	}
	line := fmt.Sprintf("%s / %s: %s", product, feature, verdict)
	if res.Remaining != nil {
		line += fmt.Sprintf("  (remaining %d)", *res.Remaining)
	}
	if res.Reason != "" {
		line += "  — " + res.Reason
	}
	fmt.Println(line)
	return nil
}

// parseUsage parses "feature=qty,feature=qty" into a usage map.
func parseUsage(s string) (map[string]int64, error) {
	usage := map[string]int64{}
	if strings.TrimSpace(s) == "" {
		return usage, nil
	}
	for _, pair := range strings.Split(s, ",") {
		kv := strings.SplitN(pair, "=", 2)
		if len(kv) != 2 {
			return nil, fmt.Errorf("bad --usage %q (want feature=qty)", pair)
		}
		q, err := strconv.ParseInt(strings.TrimSpace(kv[1]), 10, 64)
		if err != nil {
			return nil, fmt.Errorf("bad --usage qty in %q: %w", pair, err)
		}
		usage[strings.TrimSpace(kv[0])] = q
	}
	return usage, nil
}

func symbolFor(t string) string {
	switch t {
	case "create":
		return "+"
	case "new_version", "update":
		return "~"
	case "archive":
		return "-"
	default:
		return " "
	}
}

func planfilePath(args []string) string {
	if len(args) > 0 {
		return args[0]
	}
	return "examples/Planfile"
}

func usage() {
	fmt.Println(`moneta — MonetaKit CLI (pricing & subscriptions as code, PSP-agnostic)

usage:
  moneta compile   compile a Planfile to planfile.lock.json (schema-validated)
  moneta plan      diff your Planfile against each PSP's live state (--json for machine-readable)
  moneta apply     apply changes (with existing-subscriber migration semantics)
  moneta import    import an existing PSP catalog into a Planfile
  moneta usage     report a metered-usage event (--customer --feature --qty [--id])
  moneta check     evaluate an entitlement against a lock (--product --feature [--usage] [--json])
  moneta drift     show the out-of-band catalog drift timeline (--ledger [--json])
  moneta codegen   generate TS feature/product name types (--out) for @monetakit/react`)
}

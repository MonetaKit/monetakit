# Distribution: one CLI, multiple loadouts

**Status:** accepted 2026-07-14 · supersedes the "compile contrib into the
official binary via mutual module requires" plan · informed by two
independent five-perspective design panels (2026-07-08/10)

## Decision

There is exactly **one CLI** — the `cli` package: one subcommand tree, one
set of flags, one behavior. It ships in multiple **loadouts** that differ
only in which PSP adapters were compiled in:

| Loadout | Built from | Adapters | Support | Trust |
|---|---|---|---|---|
| `moneta` | core `cmd/moneta` | core tier (Stripe, PayPal) | core team | org CI build, checksums, cosign |
| `moneta-full` | contrib `cmd/moneta-full` | + contrib tier (certified community) | community-maintained, org-reviewed | same, plus the certification battery |
| build-your-own | user-generated main | any subset / external adapters | self-supported | `moneta build` warns for modules absent from the org registry |

The binary boundary is the support boundary. Docs, tutorials, and answers
apply to every loadout identically — the only divergence is whether a
Planfile's PSP is present in your binary, and that failure self-heals:

```
error: adapter "paypay" is not in this binary (community-certified adapters
ship in moneta-full — install: <one-line command>)
```

## Architecture

```
core (github.com/monetakit/monetakit)      ← depends on nothing of ours
├── internal/cli/     all CLI logic: subcommands, flags, daemon wiring
├── cli/              minimal public seam (the ONLY exported surface):
│                       Run(ctx, args, opts...) error
│                       type Option (opaque)
│                       WithProvider(name, func(ctx, cfg) (PaymentProvider, error))
├── cmd/moneta/       ~15-line main: exit-code translation + core providers
└── adapterkit/       the adapter contract (unchanged; stays dependency-clean)

contrib (github.com/monetakit/contrib)     ← requires core (pinned tag), one-way
└── cmd/moneta-full/  ~20-line main: cli.Run + one registration line per adapter
```

Rules the seam must keep:

- **Dependency graph stays acyclic.** Core never requires contrib. (The
  rejected mutual-require plan deadlocks emergency releases: re-tagging
  each side needs the other's tag first, and `adapterkit` consumers would
  transitively pull every adapter.)
- **Explicit injection, never init()-self-registration.** Registration is
  a reviewable line in a main, not an import side effect — this is the
  same no-init()-side-effects policy adapters are held to.
- **Minimal export.** Flag parsing, the command tree, output formats, and
  daemon lifecycle live in `internal/` — Hyrum's law freezes whatever is
  public, and the defensible public API is "one function and one option".
- **Signatures carry `ctx` and `error` from day one** (`Run` returns
  `error`, factories return `(PaymentProvider, error)`) — retrofitting them
  after v1 is impossible, and they are what makes the injection seam
  swappable for a subprocess stub later.

## Release mechanics

Two independent lines, one hard automation requirement:

- **core → `moneta`**: releases anytime; never waits on contrib. Emergency
  patches ship the moment core CI is green.
- **contrib → `moneta-full`**: a core tag MUST trigger an automated
  pin-bump (bot PR → tests → auto-merge → tag → goreleaser). If the bump
  fails to build, `moneta-full` is publicly flagged as behind the security
  baseline until fixed. This pipeline is a launch requirement, not an
  optimization — a manual bump makes the most-downloaded binary the last
  to receive security patches.
- Every binary stamps `--version` with loadout name + core version +
  (for moneta-full) contrib version.
- Rollout order: extract `internal/cli` + seam for `moneta` first; the
  daemons (`planfiled`, `webhookd`) adopt the seam one release later — the
  component that charges cards on a schedule is not the guinea pig for a
  fresh public API.

## Build-your-own

Works from day one without tooling: copy `cmd/moneta-full/main.go`, edit
the registration list, `go build`. Both directions are supported —
**additive** (external community adapters) and **subtractive** (a minimal
binary containing only the adapters you use, for a smaller supply-chain
surface; Go's dead-code elimination does the rest).

A `moneta build --with <module> / --only <names>` subcommand (xcaddy-style:
generate the main, compile) automates this recipe. Build it when the first
serious external adapter or the first subsetting request appears, not
before. It should check the org's adapter registry and warn loudly for
uncertified modules.

## Compiled-in adapter policies

- **stdlib-only** for adapters compiled into official binaries — enforced
  by a `go list -deps` CI gate, not prose. An adapter needing a heavy or
  proprietary SDK is excluded from official loadouts (build-your-own still
  works for it).
- No `init()` side effects; no network before construction (certify's
  NET-QUIET law).
- Roadmap (from panel review, not yet built): a core-owned transport for
  adapters — pre-authenticated, host-allowlisted, retry/idempotency
  handled centrally — so adapters map fields instead of hand-rolling the
  hardest parts of a PSP client, and never see raw credentials.

## Tripwires

Reevaluate this document when any of these fire:

| Trigger | Action |
|---|---|
| An adapter must touch raw PAN / expands PCI scope | hard exclusion from official loadouts, no judgment call |
| An adapter's maintainer unresponsive past the SLA | deprecation path → removed from `moneta-full` at the next minor; certification expires |
| Contrib CI red when a core security release ships | core ships anyway; `moneta-full` flagged behind baseline (see pipeline above) |
| Download share of one loadout exceeds ~80% | collapse to a single binary + per-adapter support-tier metadata (the split loses its meaning) |
| >10 adapters, or review load exceeds core team | ship the `moneta build` tool; consider trimming `moneta-full` |
| Security incident, or demand for closed-source adapters | endgame options below |

## Endgame options (not scheduled)

- **A. Out-of-process plugins** (Terraform model): adapters as separate
  binaries over IPC; per-process credential isolation; registry + signing
  infra. The injection seam's `ctx`/`error` signatures are the
  precondition for swapping factories for subprocess stubs.
- **B. WASM sandbox** (wazero, pure Go): runtime-loadable adapters with
  capability-level isolation — the module only gets host functions we
  export, so credential mediation is structural, not policy. Polyglot: a
  TS adapter compiled to wasm could replace the Go/TS twin pattern.

## Rejected alternatives

- **Mutual require (core ⇄ contrib)** — release deadlock; pollutes
  `adapterkit` consumers' module graphs.
- **Day-one split with no shared seam** (contrib forks the mains) —
  forked wiring drifts; a stale forked billing daemon is a financial
  incident.
- **Single fat binary only** — viable (and remains the ~80% tripwire's
  landing spot), but gives up independent core security releases and the
  support-boundary-by-artifact signal while adapters are few.

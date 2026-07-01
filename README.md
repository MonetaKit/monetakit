<h1 align="center">MonetaKit</h1>

<p align="center">
  <b>Pricing &amp; subscriptions as code, PSP-agnostic.</b><br>
  Author your pricing in the <a href="https://planfile.dev">Planfile</a> format, plan/apply it to any
  payment service provider, and self-manage the recurring engine.
</p>

```bash
# install the moneta CLI (single static binary)
curl -fsSL monetakit.sh/install | sh
# or
npm i -g monetakit
```

```hcl
# Planfile  (examples/Planfile)
product "pro" {
  name       = "Professional"
  managed_by = "self"            # our engine runs the recurring charge → skips Stripe Billing's %
  entitlements = {
    sso   = true
    seats = { included = 5, overage = 800 }
  }
  # a price with a `recurring` block is a subscription; without one it is one-time
  price "monthly" { amount = 2000, currency = "usd", recurring = { interval = "month" } }
  price "monthly-br" { amount = 9900, currency = "brl", recurring = { interval = "month" } }
}

routing { usd = "stripe", brl = "paypal" }   # one catalog, fanned out by currency → PSP
```

```bash
moneta plan      # diff your Planfile against each PSP's live state
moneta apply     # apply changes (with existing-subscriber migration semantics)
moneta import    # import an existing PSP catalog into a Planfile
```

Docs: **[monetakit.dev](https://monetakit.dev)** · Format: **[planfile.dev](https://planfile.dev)**

---

## What it is

A self-hostable, open-source billing layer that sits on top of any PSP (Stripe, PayPal, …). You declare
your products, features, prices and billing modes in a `Planfile`, and MonetaKit:

1. **Syncs it to your PSPs** — `plan` / `apply`, with immutable-price version chains and existing-subscriber
   migration semantics; one set of products fanned out across currencies/PSPs.
2. **Self-manages the recurring engine** — state machine, durable scheduler, dunning, invoicing — so you can
   run subscriptions on a pure gateway, and skip Stripe Billing's ~0.5–0.8% fee by charging saved payment
   methods on a schedule you control.
3. **Gives one runtime entitlement check** — `check(user, "sso")` — consistent across regions and PSPs.

## Architecture: Go spine, TS downstream

The authoring format is **HCL** (declarative → parsed, not evaluated), so the toolchain spine is **Go**
(native HCL, single static binary, Terraform-style). Everything downstream of the IR is TypeScript,
generated from one neutral contract.

```
Planfile (*.pf.hcl) ──(Go, the only HCL parser)──▶ IR (JSON) ──▶ everything else is downstream
```

| Layer | Language |
|---|---|
| `moneta` CLI, `planfiled` engine, `planfile` compiler, adapter-kit, adapters | **Go** |
| entitlement SDK (`check()`), codegen, frontend pricing UIs | **TypeScript** (+ generated per language) |
| `schema/` (IR + capabilities JSON Schema) | neutral, single source of truth |

## Monorepo layout

```
go.mod                        module github.com/monetakit/monetakit
cmd/moneta/                    CLI (bundles the Stripe adapter)
cmd/planfiled/                 self-managed recurring engine (stateless over Postgres)
planfile/                      the Planfile format: IR structs, HCL compile/decompile, validate
adapterkit/                    stable PaymentProvider interface + capability + conformance
adapters/
  stripe/                      tier: core   (native + self-managed/gateway modes)
  paypal/                      tier: official
core/                          engine: plan/diff/apply, state, migration ledger
schema/                        ir.schema.json, capabilities.schema.json  (neutral contract)
conformance/                   language-neutral test vectors
packages/                      TypeScript downstream: planfile (IR types), sdk, codegen
examples/                      Planfile → planfile.lock.json (compiled by `moneta compile`)
```

## Adapter tiers

- **core** — bundled in the CLI, maintained to the highest bar, the reference. Today: **Stripe**.
- **official** — first-party, installed on demand. Today: **PayPal**.
- **community** — third-party, published as `monetakit-adapter-*`, built against `@monetakit/adapter-kit`
  and validated by the conformance suite. The long tail of regional PSPs lives here.

New PSPs are installed on demand (Terraform-provider model), so `packages/` stays small.

## Status

Early scaffold — the Go spine compiles and both binaries run; core logic is stubbed. First milestone:
`planfile.Compile` (`*.pf.hcl` → IR, validated against `schema/ir.schema.json`), then `moneta plan`
against a Stripe test account.

Planning notes (bilingual) live in `../internal-docs/`.

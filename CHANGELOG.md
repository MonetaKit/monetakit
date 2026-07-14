# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).
Until 1.0.0, minor versions may contain breaking changes; `adapterkit` is the
compatibility anchor external adapter modules (MonetaKit/contrib) pin.

## [Unreleased]

### Added

- `cli`: the public distribution seam — `Run(ctx, args, opts...) error` with
  explicit `WithProvider(name, factory)` injection; the full command tree
  moves to `internal/cli` so loadout mains stay ~20 lines and CLI internals
  never freeze into public API. A Planfile routing to an adapter absent from
  the running loadout now points at moneta-full (self-healing error).
- `docs/DISTRIBUTION.md`: the distribution decision record — one CLI in
  multiple loadouts (`moneta` / `moneta-full` / build-your-own), the minimal
  `cli` injection seam, release automation requirements, compiled-in adapter
  policies, tripwires, and endgame options.

## [0.0.2] - 2026-07-08

### Added

- `adapterkit`: quantitative currency capabilities — `Capabilities.Currencies`
  (per-currency single-charge bounds) and `Capabilities.ChargeModes`;
  `Negotiate` enforces currency support and amount bounds at plan-time for
  prices routed to the provider ([#3](https://github.com/MonetaKit/monetakit/pull/3)).
- `adapterkit/certify`: capability-driven adapter certification harness —
  laws + a named scenario catalog (SCENARIOS.md) derived from the declared
  capabilities; Stripe adopts it and declares `chargeModes: ["pull"]`
  ([#4](https://github.com/MonetaKit/monetakit/pull/4)).

### Changed

- CI runs on current action majors (checkout v7, setup-go v6, setup-node v6).

## [0.0.1] - 2026-07-08

First tagged release — the first `adapterkit` compatibility anchor.

### Added

- Planfile authoring and `moneta plan` / `apply` / `import` / `usage` / `drift`
  against Stripe: products; subscription, one-time and metered prices
  (per-unit, fractional, graduated/volume tiers); features and entitlements
  with auto-compiled overage prices; currency → PSP routing; immutable price
  version chains with grandfather migrations; archive-never-delete.
- Money rigor: the 139 Stripe-supported currencies × ISO 4217 decimals,
  compile-time amount validation, human-readable amounts in plan output.
- `adapterkit` push-rail contract: `ChargeResult.Action` (a push PSP's payer
  next-step, e.g. a QR payload) and the one-time `paid` webhook event —
  `paymentRef`, `amount` (int64 smallest unit) and `currency` travel together
  ([#2](https://github.com/MonetaKit/monetakit/pull/2)).
- Runtime TypeScript SDK `@monetakit/sdk` (zero-dependency, edge-native):
  `check`, `createCheckout`, `parseWebhook`, `resolvePriceId`; React bindings
  `@monetakit/react` with Planfile-typed feature names via `moneta codegen`.
- Self-managed recurring engine (`planfiled`): durable queue, rating
  (per-unit / graduated / volume / metered), off-session charging with an
  idempotent ledger; SQLite, Postgres and Cloudflare D1 backends behind one
  conformance suite.
- Language-neutral conformance vectors (entitlements, gateway, webhooks,
  rating, engine, scheduler) pinning the Go and TS implementations to
  identical behavior, enforced in CI by a vector-first guard.

[Unreleased]: https://github.com/MonetaKit/monetakit/compare/v0.0.2...HEAD
[0.0.2]: https://github.com/MonetaKit/monetakit/compare/v0.0.1...v0.0.2
[0.0.1]: https://github.com/MonetaKit/monetakit/releases/tag/v0.0.1

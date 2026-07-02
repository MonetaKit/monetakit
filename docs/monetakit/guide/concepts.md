---
title: Concepts
description: The catalog, plan/apply, entitlements, and drift — the mental model.
---

# Concepts

## Catalog & the lock

Your Planfile compiles to a **lock** (`planfile.lock.json`) — a neutral JSON
contract describing your products, prices, features, and entitlements, plus the
resolved PSP ids after `apply`. Everything downstream (the runtime SDK, other
tooling) reads the lock, not the PSP directly.

## Plan & apply

Like Terraform: `plan` diffs your Planfile against each PSP's live state; `apply`
reconciles it. MonetaKit treats revenue-bearing objects carefully:

- **Immutable price chains** — changing a price creates a new version; it never
  mutates the old one.
- **Grandfather migrations** — existing subscribers stay on their price unless you
  migrate them.
- **Archive, never delete** — managed objects are deactivated, not destroyed.

`moneta plan --json` emits a [versioned, machine-readable](../reference/json-format)
document for CI and dashboards.

## Features & entitlements

A **feature** is a capability (`boolean`, `seat`, or metered `meter`). An
**entitlement** wires a feature to a product — a flag (`sso = true`), a quota
(`seats = { included = 5 }`), or a quota with metered **overage**
(`{ included = 5, overage = 800 }`), which compiles to a metered overage price
automatically. At runtime, `check(catalog, customer, feature)` answers consistently
across regions and PSPs.

## Drift

Someone edits a product or price directly in the Stripe dashboard — that's
**drift**. Terraform can only detect drift by polling at plan time; MonetaKit
detects it **in real time from webhooks**, classifies it, and records it:

- **display** drift (e.g. a dashboard rename) — tolerable.
- **structural** drift (archive/delete out of band) — major impact, flagged.

Detected drift is appended to a ledger; `moneta drift` shows the timeline. See
[Runtime](deployment#drift-monitoring) to wire up the monitor.

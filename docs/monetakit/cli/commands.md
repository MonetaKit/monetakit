---
title: moneta commands
description: compile, plan, apply, import, usage, drift.
---

# `moneta` commands

## `moneta compile`

Compile a Planfile to `planfile.lock.json`, validated against the IR schema. Prints
human-readable amounts so a unit mistake is obvious at review.

```bash
moneta compile Planfile
# compiled Planfile -> planfile.lock.json  (2 features, 1 products, schema-valid)
#   product:pro
#     monthly   20.00 USD  /month
```

## `moneta plan`

Diff the Planfile against each PSP's live state. `--json` emits the
[versioned output format](../reference/json-format) for tooling (human notes go to
stderr, so stdout stays pure JSON).

```bash
moneta plan
moneta plan --json | jq '.[0].summary'
```

## `moneta apply`

Reconcile the PSP to the Planfile: create/update products & prices & meters, with
immutable price version chains, grandfather migrations, and archive-never-delete.
Resolved provider ids are written back to the lock.

```bash
moneta apply
```

## `moneta import`

Decompile an existing PSP catalog into a Planfile — adopt MonetaKit without
starting over.

```bash
moneta import > Planfile
```

## `moneta usage`

Report a metered-usage event to the PSP.

```bash
moneta usage --customer cus_x --feature apiCalls --qty 5
```

## `moneta drift`

Show the out-of-band catalog-drift timeline recorded by the webhook
[drift monitor](../guide/deployment#drift-monitoring). `--json` emits schema-
conforming entries; structural drift is flagged as major impact.

```bash
moneta drift --ledger drift.jsonl
# drift ledger (drift.jsonl): 2 entries — 1 display, 1 structural
#   #2  …  STRUCTURAL  product:pro:price:monthly  active: "active" → "archived"  ⚠ major impact
```

---
title: Format reference
description: Every Planfile block, attribute, and gotcha — the complete HCL format.
---

# Planfile reference

Pricing as code. HCL syntax. Blocks use `key = value` (no commas); object/array
literals use commas. Unknown attributes are rejected — a typo fails loudly, it is
never silently dropped. A complete annotated example: [`examples/reference/Planfile`](../../../examples/reference/Planfile).

## Blocks

```hcl
feature "<name>" { type = "boolean" | "seat" | "meter"
                   aggregation = "sum" | "count" | "last"   # meter only
                   unit = "<unit>" }                       # meter only

product "<slug>" {
  name       = "<display name>"
  managed_by = "self" | "provider"          # self = our engine bills; provider = the PSP bills
  entitlements = { <feature> = <value> ... } # see Entitlements
  price "<label>" { ... }                     # one or more; see Prices
}

routing { <currency> = "<provider>" ... }     # e.g. usd = "stripe"
provider "<name>" { mode = "test" | "live" }
```

## Entitlements (`<feature> = <value>`)

| Feature type | Value |
| --- | --- |
| boolean | `true` / `false` |
| seat | `5` (included) or `{ included = 5, overage = 800 }` (800 = per extra seat, minor units) |
| meter | `1000` (included) or `{ included = 100000, overage = { tiers = [...] } }` |

Overage tiers: `{ up_to = <int> \| "inf", amount = <number> }` — `amount` is in the
currency's minor unit and may be fractional (`0.5`). A meter's included+overage
auto-generates a metered overage price at apply time.

## Prices

`amount` is always the currency's smallest unit (cents). A price is:

```hcl
# subscription (recurring)
price "monthly" { amount = 2000, currency = "usd", recurring = { interval = "month" } }

# one-time  — NO recurring block
price "once" { amount = 49900, currency = "usd" }

# metered per-unit, fractional rate  — use amount_decimal (string), not amount
price "per_call" {
  currency       = "usd"
  amount_decimal = "0.1"                                  # 0.1 cent per unit
  recurring      = { interval = "month", usage_type = "metered", meter = "<feature>" }
}

# metered graduated/volume tiers
price "tiered" {
  currency   = "usd"
  recurring  = { interval = "month", usage_type = "metered", meter = "<feature>" }
  tiers_mode = "graduated"                                # graduated | volume
  tiers = [
    { up_to = 1000,  amount_decimal = "0" },              # up_to: an integer...
    { up_to = "inf", amount_decimal = "0.2" },            # ...or the string "inf" (last tier)
  ]
}
```

`recurring`: `interval` = `day|week|month|year`; `count` optional (biweekly =
`{ interval = "week", count = 2 }`); `usage_type = "metered"` + `meter` for usage
pricing. Optional price attrs: `tax_inclusive = true`; tier attr `flat_amount`.

## Amounts & currency (validated at compile time)

`amount` is **always the currency's smallest unit** — and the smallest unit
differs by currency:

- Two-decimal (default): `amount = 2000, currency = "usd"` → **$20.00**.
- **Zero-decimal** (jpy, krw, vnd, clp, …): `amount = 2000, currency = "jpy"` →
  **¥2000** (there is no "cents" — do NOT multiply by 100).
- **Looks zero-decimal but isn't** (twd, isk, huf): written without cents in daily
  use, but Stripe charges them as **two-decimal** — `amount = 10000, currency = "twd"`
  → **NT$100.00**. `amount = 100` is only NT$1.00.

The compiler rejects (fails loud): an unsupported currency; `amount` **and**
`amount_decimal` both set; `amount` outside `[0, 99999999]`; `amount_decimal`
that isn't a non-negative decimal with ≤ 12 places. Supported currencies and
their decimal places come from Stripe's set × ISO 4217.

## Gotchas

- Fractional rates → `amount_decimal` (a **string**), never a fractional `amount`.
- The last tier's `up_to` is the string `"inf"`.
- One-time = **omit** `recurring` (there is no `type = "one_time"`).
- Metered needs both `usage_type = "metered"` and `meter = "<feature>"`, and the
  feature must be `type = "meter"`.
- Interval × count ≤ 1 year on Stripe (e.g. `year` count must be 1).

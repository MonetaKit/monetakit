---
title: Your first Planfile
description: Author, compile, and read a Planfile from scratch.
---

# Your first Planfile

## 1. Declare features

Features are the capabilities you gate on. A `boolean` feature is on/off; a
`seat` feature is a per-unit count; a `meter` feature is usage you rate.

```hcl
feature "sso"   { type = "boolean" }
feature "seats" { type = "seat" }
```

## 2. Add a product with prices

A price with a `recurring` block is a subscription; drop `recurring` for a
one-time charge. Amounts are integers in the currency's **smallest unit**
(`2000` = `20.00 USD`).

```hcl
product "pro" {
  name       = "Professional"
  managed_by = "self"

  entitlements = {
    sso   = true
    seats = { included = 5, overage = 800 } # 800 = per extra seat
  }

  price "monthly" {
    amount    = 2000
    currency  = "usd"
    recurring = { interval = "month" }
  }
  price "annual" {
    amount    = 20000
    currency  = "usd"
    recurring = { interval = "year" }
  }
}
```

## 3. Route currencies to PSPs

```hcl
routing { usd = "stripe" }
provider "stripe" { mode = "test" }
```

## 4. Compile it

```bash
moneta compile Planfile
# compiled Planfile -> planfile.lock.json  (2 features, 1 products, schema-valid)
#   product:pro
#     annual   200.00 USD  /year
#     monthly   20.00 USD  /month
```

`compile` prints **human-readable amounts** so a unit mistake is obvious at
review — `amount = 100, currency = "twd"` shows as `1.00 TWD`, not `NT$100`. See
[Amounts & currency](../reference/format#amounts--currency) for the zero-decimal
traps.

The compiled `planfile.lock.json` is the neutral contract. Next: `moneta plan`
to diff it against your PSP, or read it from `@monetakit/sdk` to check
entitlements at runtime.

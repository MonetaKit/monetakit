---
title: What is a Planfile?
description: Pricing and subscriptions as code — one declarative file, applied to any PSP.
---

# What is a Planfile?

A **Planfile** is your pricing — products, prices, features, and entitlements —
written as code. You author it once in HCL, then `plan` and `apply` it to any
payment service provider (Stripe today), the same way Terraform applies
infrastructure.

```hcl
feature "sso" { type = "boolean" }

product "pro" {
  name = "Professional"

  entitlements = { sso = true }

  price "monthly" {
    amount    = 2000
    currency  = "usd"
    recurring = { interval = "month" }
  }
}

routing { usd = "stripe" }
provider "stripe" { mode = "test" }
```

## Why a file instead of a dashboard

- **Reviewable.** Pricing changes go through code review and version control, not a
  dashboard click nobody sees.
- **Reproducible.** The same Planfile produces the same catalog in every
  environment and every PSP.
- **Safe.** Prices are immutable version chains; existing subscribers are
  grandfathered; managed objects are archived, never deleted.

## The model

A Planfile declares **products** that hold **prices**. A price with a `recurring`
block is a subscription; without one, it is one-time. **Features** are what a
customer can do; **entitlements** wire a feature to a product (a boolean flag, a
quota, or a quota with metered overage).

```
product ──has──▶ price   (recurring = subscription, else one-time)
        └─wires─▶ entitlement ──▶ feature
```

Compiling a Planfile produces a JSON **lock** — the neutral contract your runtime
SDK reads to check entitlements. See [Your first Planfile](first-planfile) to
build one end to end, or the [Format reference](../reference/format) for every
block.

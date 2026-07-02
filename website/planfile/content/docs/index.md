---
title: Planfile
description: Pricing & subscriptions as code — author your pricing in one declarative file.
---

# Planfile

**Pricing & subscriptions as code.** Author your products, prices, features, and
entitlements in one declarative HCL file, then `plan` / `apply` it to any payment
service provider.

```hcl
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

- **[What is a Planfile?](guide/introduction)** — the model in two minutes.
- **[Your first Planfile](guide/first-planfile)** — author, compile, and read one.
- **[Format reference](reference/format)** — every block, attribute, and gotcha.

Planfile is the authoring format for [MonetaKit](https://monetakit.dev).

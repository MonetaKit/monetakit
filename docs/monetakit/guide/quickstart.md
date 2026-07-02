---
title: Quickstart
description: Author a Planfile, apply it to Stripe, and check entitlements at runtime.
---

# Quickstart

MonetaKit is pricing & subscriptions as code: author a [Planfile](https://planfile.dev),
`apply` it to any PSP, then check entitlements and handle webhooks at runtime.

## 1. Install

```bash
npm i -g monetakit          # or: curl -fsSL monetakit.dev/install | sh
npm i @monetakit/sdk
```

## 2. Author a Planfile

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

See the [Planfile format](https://planfile.dev) for the full authoring reference.

## 3. Plan & apply to Stripe

```bash
export STRIPE_API_KEY=sk_test_...
moneta plan     # diff the Planfile against Stripe's live state
moneta apply    # create/update products & prices; write resolved ids to planfile.lock.json
```

`apply` uses immutable price version chains and grandfathers existing subscribers;
managed objects are archived, never deleted.

## 4. Check entitlements at runtime

```ts
import { check } from "@monetakit/sdk";
import catalog from "./planfile.lock.json";

if (!check(catalog, { product: "pro" }, "sso").allowed) {
  return new Response("Upgrade required", { status: 402 });
}
```

Next: [Concepts](concepts) for the mental model, or the [CLI](../cli/commands) and
[SDK](../sdk/overview) references.

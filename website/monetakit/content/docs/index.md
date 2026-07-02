---
title: MonetaKit
description: Pricing & subscriptions as code, PSP-agnostic. Author a Planfile, apply to any PSP, check entitlements at runtime.
---

# MonetaKit

**Pricing & subscriptions as code, PSP-agnostic.** Author your pricing in a
[Planfile](https://planfile.dev), `plan`/`apply` it to any payment service
provider, then check entitlements, take usage, and handle webhooks at runtime.

```bash
npm i -g monetakit
npm i @monetakit/sdk
```

- **[Quickstart](guide/quickstart)** — Planfile → Stripe → entitlement check.
- **[Concepts](guide/concepts)** — catalog, plan/apply, entitlements, drift.
- **[CLI](cli/commands)** — compile / plan / apply / import / usage / drift.
- **[SDK](sdk/overview)** — `check` / `createCheckout` / `parseWebhook`.
- **[Deployment](guide/deployment)** — run at the edge (Workers / Next / Hono).

The authoring format lives at [planfile.dev](https://planfile.dev).

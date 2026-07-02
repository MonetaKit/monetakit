---
title: JSON output format
description: The versioned machine-readable contract for moneta plan --json and the drift ledger.
---

# JSON output format

MonetaKit's machine-readable outputs are a **versioned contract** — like
Terraform's plan JSON. Tooling (CI, dashboards, other-language SDKs) can parse
them and rely on `formatVersion` for compatibility: within a version, fields are
only ever **added**, never removed or repurposed.

Two documents, each with its JSON Schema:

| Output | Schema | Produced by |
| --- | --- | --- |
| Plan | [`schema/plan.schema.json`](../../../schema/plan.schema.json) | `moneta plan --json` |
| Drift entry | [`schema/drift.schema.json`](../../../schema/drift.schema.json) | the drift ledger (webhook-detected) |

## Plan (`moneta plan --json`)

The changes to reconcile one provider from its live state to the Planfile —
MonetaKit's analog of Terraform's `resource_changes`.

```json
{
  "formatVersion": "1.0",
  "provider": "stripe",
  "summary": { "create": 1, "newVersion": 0, "update": 0, "archive": 0, "noop": 5 },
  "changes": [
    {
      "key": "product:pro:price:monthly",
      "type": "new_version",
      "detail": "content changed",
      "amountHuman": "25.00 USD",
      "requiresMigration": true,
      "affectedSubscriptions": 3
    }
  ]
}
```

- `type`: `create | update | new_version | archive | noop`.
- `amountHuman`: the decoded amount (surfaces unit mistakes — `1.00 TWD` vs `NT$100`).
- `affectedSubscriptions`: active subscriptions on the object — the major-impact
  indicator, analogous to Terraform's `# forces replacement`.
- `before` / `after`: value snapshots when known (like Terraform's `change.before`/`after`).

## Drift entry (ledger)

One out-of-band change to a managed object, detected in real time from a PSP
webhook — MonetaKit's analog of Terraform's `resource_drift`, but push-driven
(webhook) instead of poll-driven (`terraform plan`), so the ledger is a
continuous timeline.

```json
{
  "formatVersion": "1.0",
  "index": 7,
  "detectedAt": "2026-07-01T12:00:00Z",
  "provider": "stripe",
  "kind": "display",
  "key": "product:pro",
  "object": "prod_…",
  "field": "name",
  "before": "Pro",
  "after": "Pro (renamed)",
  "reason": "product renamed in Stripe",
  "impact": { "affectedSubscriptions": 0 }
}
```

- `kind`: `display` (cosmetic, e.g. a dashboard rename — tolerable) or
  `structural` (archive/delete out of band — major impact, warn).
- `reason`: why it is drift, like Terraform's `action_reason`.

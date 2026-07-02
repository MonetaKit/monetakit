# MonetaKit × React (Vite)

A React frontend using [`@monetakit/react`](../../packages/react) — `<Gate>`,
`useEntitlement`, `<PricingTable>` — with feature names typed to the Planfile via
`moneta codegen`.

Latest stack: **Vite 8, React 19, TypeScript 6**.

## Run

```bash
npm install
npm run codegen   # regenerate src/monetakit.gen.ts from the Planfile
npm run dev       # http://localhost:5173
npm run build     # tsc --noEmit && vite build
```

## What it shows

- `<Gate feature="csvExport">` renders the export button only on **Pro**; **Free**
  sees an upgrade CTA.
- `useEntitlement("seats")` shows the remaining seat quota (1 on Free, 10 on Pro).
- `<PricingTable>` renders the catalog's prices via a render-prop.
- Flip the **Plan** dropdown to watch gating update live.

Feature names are **typed**: `moneta codegen` augments `FeatureRegistry`, so
`<Gate feature="csvExprt">` is a compile error (with a "did you mean" hint). The
client only renders UX — enforce entitlements on the server with `check()` from
`@monetakit/sdk`.

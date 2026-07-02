# @monetakit/react

React bindings for [MonetaKit](https://monetakit.dev) — entitlement gating,
hooks, and pricing, over [`@monetakit/sdk`](../sdk).

```bash
npm i @monetakit/react @monetakit/sdk
```

## Provide the catalog + customer

Wrap your app once. The catalog is your compiled `planfile.lock.json`; the
customer is which product they're on (plus optional usage).

```tsx
import { MonetaProvider } from "@monetakit/react";
import catalog from "./planfile.lock.json";

<MonetaProvider catalog={catalog} customer={{ product: "pro", usage: { apiCalls: 1200 } }}>
  <App />
</MonetaProvider>;
```

## Gate UI on a feature

```tsx
import { Gate } from "@monetakit/react";

<Gate feature="sso" fallback={<UpgradePrompt />}>
  <SsoSettings />
</Gate>;
```

## Read an entitlement

```tsx
import { useEntitlement } from "@monetakit/react";

const { allowed, remaining } = useEntitlement("seats");
```

## Render pricing

```tsx
import { PricingTable } from "@monetakit/react";

// headless — full control via a render-prop
<PricingTable>
  {(prices) => prices.map((p) => <PriceCard key={p.key} price={p} />)}
</PricingTable>;
```

## Typed feature names

Generate types from your Planfile so `feature="…"` is checked at compile time —
a typo is an error, and you get autocomplete:

```bash
moneta codegen --out monetakit.gen.ts Planfile
```

Import the generated file once (e.g. in your entry). It augments
`FeatureRegistry`, so `<Gate feature="sso">` and `useEntitlement("sso")` are typed
to your Planfile's features. It also exports standalone `Feature` / `ProductName`
unions for non-React use.

The components are authored with `React.createElement` (no JSX in the library
source), so the package is dependency-light and runs anywhere React does.

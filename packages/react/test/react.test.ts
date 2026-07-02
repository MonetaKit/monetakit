import { test } from "node:test";
import assert from "node:assert/strict";
import { createElement as h } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { MonetaProvider, Gate, useEntitlement, PricingTable } from "../src/index.ts";

const catalog = {
  products: {
    pro: {
      entitlements: { sso: true, seats: { included: 5 } },
      prices: {
        monthly: { key: "product:pro:price:monthly", currency: "usd", versions: [{ amount: 2000 }] },
      },
    },
  },
};
const customer = { product: "pro" };

const render = (node: any) => renderToStaticMarkup(h(MonetaProvider, { catalog, customer } as any, node));

test("Gate renders children when the feature is allowed", () => {
  assert.match(render(h(Gate, { feature: "sso" }, "SECRET")), /SECRET/);
});

test("Gate renders fallback when the feature is denied", () => {
  const html = render(h(Gate, { feature: "nope", fallback: "UPGRADE" }, "SECRET"));
  assert.match(html, /UPGRADE/);
  assert.doesNotMatch(html, /SECRET/);
});

function Remaining() {
  const r = useEntitlement("seats");
  return h("span", null, `remaining:${r.remaining}`);
}
test("useEntitlement exposes the check result", () => {
  assert.match(render(h(Remaining)), /remaining:5/);
});

test("PricingTable lists prices via a render-prop", () => {
  const html = render(
    h(PricingTable, {
      children: (prices) => h("div", null, prices.map((p) => h("span", { key: p.key }, p.label))),
    }),
  );
  assert.match(html, /monthly/);
});

test("PricingTable renders a default list without children", () => {
  assert.match(render(h(PricingTable, {})), /pro \/ monthly/);
});

test("useMoneta throws outside a provider", () => {
  function Bare() {
    return h(Gate, { feature: "sso" }, "x");
  }
  assert.throws(() => renderToStaticMarkup(h(Bare)), /within <MonetaProvider>/);
});

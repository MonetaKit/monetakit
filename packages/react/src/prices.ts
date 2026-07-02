import { createElement } from "react";
import type { ReactNode } from "react";
import { listPrices, type PriceRef } from "@monetakit/sdk";
import { useMoneta } from "./context.ts";

/** usePrices lists the catalog's prices (with resolved PSP ids) for rendering. */
export function usePrices(provider = "stripe"): PriceRef[] {
  const { catalog } = useMoneta();
  return listPrices(catalog, provider);
}

export interface PricingTableProps {
  provider?: string;
  /** headless render-prop for full control; omit for a minimal default <ul>. */
  children?: (prices: PriceRef[]) => ReactNode;
}

/** PricingTable renders the catalog's prices — headless via a render-prop, or a
 * minimal default list when no children are given. */
export function PricingTable(props: PricingTableProps): ReactNode {
  const prices = usePrices(props.provider);
  if (props.children) return props.children(prices);
  return createElement(
    "ul",
    null,
    prices.map((p) => createElement("li", { key: p.key }, `${p.product} / ${p.label}`)),
  );
}

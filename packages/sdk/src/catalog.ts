// Resolve / enumerate PSP price ids from the compiled catalog (planfile.lock.json).
// `moneta apply` pins the ids into the lock, so this needs no live API call — the
// buy button's slug maps to a Stripe price id straight from the bundled catalog.

export interface PriceRef {
  product: string; // product slug, e.g. "pro"
  label: string; // price label, e.g. "monthly"
  key: string; // logical key, e.g. "product:pro:price:monthly"
  currency: string;
  amount: number;
  metered: boolean;
  providerId?: string; // resolved PSP id, once `moneta apply` has run
}

function currentBinding(catalog: any, product: string, label: string, provider: string) {
  const price = catalog?.products?.[product]?.prices?.[label];
  if (!price) return undefined;
  const ver = price.versions?.[price.versions.length - 1];
  return { price, ver, binding: ver?.providerIds?.[provider] };
}

/** resolvePriceId returns the PSP price id for a product/label, or undefined if
 * the price is unknown or not yet applied (binding still pending). */
export function resolvePriceId(catalog: any, product: string, label: string, provider = "stripe"): string | undefined {
  const found = currentBinding(catalog, product, label, provider);
  if (found?.binding?.status === "created") return found.binding.id ?? undefined;
  return undefined;
}

/** listPrices enumerates every price in the catalog with its resolved PSP id. */
export function listPrices(catalog: any, provider = "stripe"): PriceRef[] {
  const out: PriceRef[] = [];
  for (const [product, p] of Object.entries<any>(catalog?.products ?? {})) {
    for (const [label, price] of Object.entries<any>(p.prices ?? {})) {
      const ver = price.versions?.[price.versions.length - 1];
      const binding = ver?.providerIds?.[provider];
      out.push({
        product,
        label,
        key: price.key,
        currency: price.currency,
        amount: ver?.amount ?? 0,
        metered: price.recurring?.usageType === "metered",
        providerId: binding?.status === "created" ? (binding.id ?? undefined) : undefined,
      });
    }
  }
  return out;
}

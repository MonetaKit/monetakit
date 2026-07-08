// Webhook verification + normalization — zero-dependency and edge-native.
//
// Signature verification uses Web Crypto (SubtleCrypto), so it runs unchanged on
// Cloudflare Workers, Node, Bun and Deno. The normalized event mirrors the Go
// adapter's (conformance-checked), so every language SDK agrees.

export interface WebhookEvent {
  type: "subscribed" | "updated" | "canceled" | "payment_failed" | "paid" | "ignored";
  raw: string; // original PSP event type
  customer?: string;
  subscriptionId?: string;
  priceKey?: string; // our logical key, from the price's pac.key metadata
  // One-time inbound payment — set only when type is "paid" (push rails
  // like PromptPay). Adapters MUST set paymentRef, amount and currency
  // together; consumers treat a paid event missing any of them as invalid.
  // The Go side is int64; JS numbers are exact only up to 2^53-1
  // (Number.MAX_SAFE_INTEGER ≈ 9e15 smallest units — far beyond any real
  // payment), so adapters must never emit a paid amount above that.
  paymentRef?: string;
  amount?: number;
  currency?: string;
}

export interface ParseOptions {
  toleranceSec?: number; // replay window; default 300
  now?: () => number; // injectable clock (tests)
}

const enc = new TextEncoder();

function hex(buf: ArrayBuffer): string {
  return [...new Uint8Array(buf)].map((b) => b.toString(16).padStart(2, "0")).join("");
}

function timingSafeEqual(a: string, b: string): boolean {
  if (a.length !== b.length) return false;
  let r = 0;
  for (let i = 0; i < a.length; i++) r |= a.charCodeAt(i) ^ b.charCodeAt(i);
  return r === 0;
}

/** verifyStripeSignature checks a Stripe-Signature header (HMAC-SHA256 + replay tolerance). */
export async function verifyStripeSignature(
  rawBody: string,
  header: string,
  secret: string,
  opts: ParseOptions = {},
): Promise<void> {
  const tolerance = opts.toleranceSec ?? 300;
  const now = (opts.now ?? (() => Math.floor(Date.now() / 1000)))();

  let t = "";
  const sigs: string[] = [];
  for (const part of header.split(",")) {
    const [k, v] = part.split("=");
    if (k === "t") t = v;
    if (k === "v1") sigs.push(v);
  }
  if (!t || sigs.length === 0) throw new Error("stripe webhook: malformed signature header");
  if (Math.abs(now - Number(t)) > tolerance) throw new Error("stripe webhook: timestamp outside tolerance");

  const key = await crypto.subtle.importKey("raw", enc.encode(secret), { name: "HMAC", hash: "SHA-256" }, false, ["sign"]);
  const expected = hex(await crypto.subtle.sign("HMAC", key, enc.encode(`${t}.${rawBody}`)));
  if (!sigs.some((s) => timingSafeEqual(expected, s))) throw new Error("stripe webhook: signature mismatch");
}

function strId(v: unknown): string | undefined {
  if (typeof v === "string") return v;
  if (v && typeof v === "object" && "id" in v) return (v as { id: string }).id;
  return undefined;
}

/** normalizeStripeEvent maps a verified Stripe event to a MonetaKit WebhookEvent. */
export function normalizeStripeEvent(event: any): WebhookEvent {
  const out: WebhookEvent = { type: "ignored", raw: String(event?.type ?? "") };
  const o = event?.data?.object ?? {};
  switch (event?.type) {
    case "checkout.session.completed":
      out.type = "subscribed";
      out.customer = strId(o.customer);
      out.subscriptionId = strId(o.subscription);
      break;
    case "customer.subscription.created":
    case "customer.subscription.updated":
    case "customer.subscription.deleted":
      out.type = event.type.endsWith("created") ? "subscribed" : event.type.endsWith("deleted") ? "canceled" : "updated";
      out.customer = strId(o.customer);
      out.subscriptionId = o.id;
      // first item carrying pac.key, like the Go adapter — not just item 0
      out.priceKey = (o.items?.data ?? []).map((it: any) => it?.price?.metadata?.["pac.key"]).find(Boolean);
      break;
    case "invoice.payment_failed":
      out.type = "payment_failed";
      out.customer = strId(o.customer);
      break;
  }
  return out;
}

/** parseWebhook verifies the signature then normalizes the event. */
export async function parseWebhook(
  rawBody: string,
  signature: string,
  secret: string,
  opts?: ParseOptions,
): Promise<WebhookEvent> {
  await verifyStripeSignature(rawBody, signature, secret, opts);
  return normalizeStripeEvent(JSON.parse(rawBody));
}

/** parseWebhookRequest is the edge convenience wrapper over a Web Request. */
export async function parseWebhookRequest(request: Request, secret: string, opts?: ParseOptions): Promise<WebhookEvent> {
  const sig = request.headers.get("stripe-signature");
  if (!sig) throw new Error("stripe webhook: missing stripe-signature header");
  return parseWebhook(await request.text(), sig, secret, opts);
}

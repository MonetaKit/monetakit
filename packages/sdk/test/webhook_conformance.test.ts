// Replays the shared webhook vectors against the TS parseWebhook — the same file
// Go's TestWebhookConformance runs. They pin event normalization (type mapping,
// customer/subscription extraction, the pac.key priceKey scan); signature
// verification is per-language machinery, so each consumer signs for itself.

import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";

import { parseWebhook } from "../src/webhook.ts";

const dir = new URL("../../../conformance/webhooks/", import.meta.url);
const { vectors } = JSON.parse(readFileSync(fileURLToPath(new URL("vectors.json", dir)), "utf8"));

const enc = new TextEncoder();
const secret = "whsec_test";

async function sign(rawBody: string): Promise<string> {
  const t = Math.floor(Date.now() / 1000);
  const key = await crypto.subtle.importKey("raw", enc.encode(secret), { name: "HMAC", hash: "SHA-256" }, false, ["sign"]);
  const sig = await crypto.subtle.sign("HMAC", key, enc.encode(`${t}.${rawBody}`));
  const hex = [...new Uint8Array(sig)].map((b) => b.toString(16).padStart(2, "0")).join("");
  return `t=${t},v1=${hex}`;
}

for (const v of vectors) {
  test(`webhook: ${v.name}`, async () => {
    const payload = v.eventFile
      ? readFileSync(fileURLToPath(new URL(v.eventFile, dir)), "utf8")
      : JSON.stringify(v.event);
    const ev = await parseWebhook(payload, await sign(payload), secret);
    assert.equal(ev.type, v.expect.type);
    assert.equal(ev.raw, v.expect.raw);
    assert.equal(ev.customer ?? "", v.expect.customer ?? "");
    assert.equal(ev.subscriptionId ?? "", v.expect.subscriptionId ?? "");
    assert.equal(ev.priceKey ?? "", v.expect.priceKey ?? "");
  });
}

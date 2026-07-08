// promptpay.ts — PromptPay one-time QR generation, edge-native and zero-dependency.
// Mirrors the Go adapters/promptpay generator; the shared conformance vectors
// (conformance/adapters/promptpay/vectors.json) keep the two bit-for-bit identical.

export type ProxyType = "mobile" | "nationalId" | "ewallet";

const APPLICATION_ID = "A000000677010111"; // PromptPay AID (EMVCo tag 29 sub-tag 00)

function tlv(tag: string, value: string): string {
  const len = value.length.toString().padStart(2, "0");
  return `${tag}${len}${value}`;
}

function onlyDigits(s: string): string {
  return s.replace(/\D/g, "");
}

function proxyField(type: ProxyType, v: string): { subTag: string; value: string } {
  const d = onlyDigits(v);
  switch (type) {
    case "mobile":
      if (d.length !== 10) throw new Error(`promptpay: mobile must be 10 digits, got "${v}"`);
      if (d[0] !== "0") throw new Error(`promptpay: mobile must start with 0, got "${v}"`);
      return { subTag: "01", value: "0066" + d.slice(1) }; // 0066 + last 9 digits = 13 chars
    case "nationalId":
      if (d.length !== 13) throw new Error(`promptpay: national id must be 13 digits, got "${v}"`);
      return { subTag: "02", value: d };
    case "ewallet":
      if (d.length !== 15) throw new Error(`promptpay: e-wallet id must be 15 digits, got "${v}"`);
      return { subTag: "03", value: d };
  }
}

// crc16 is CRC-16/CCITT-FALSE (poly 0x1021, init 0xFFFF) — the PromptPay/EMVCo checksum.
function crc16(s: string): number {
  let crc = 0xffff;
  for (let i = 0; i < s.length; i++) {
    crc ^= s.charCodeAt(i) << 8;
    for (let j = 0; j < 8; j++) {
      crc = (crc & 0x8000) !== 0 ? (crc << 1) ^ 0x1021 : crc << 1;
      crc &= 0xffff;
    }
  }
  return crc & 0xffff;
}

/**
 * promptPayQR builds an EMVCo Merchant-Presented PromptPay payload. `amount` is
 * in satang (THB smallest unit); 0 yields a static (no-amount) QR, >0 dynamic.
 */
export function promptPayQR(type: ProxyType, proxy: string, amount: number): string {
  if (!Number.isInteger(amount) || amount < 0) {
    throw new Error(`promptpay: amount must be a non-negative integer (satang), got ${amount}`);
  }
  const { subTag, value } = proxyField(type, proxy);
  const mai = tlv("00", APPLICATION_ID) + tlv(subTag, value);
  const poi = amount > 0 ? "12" : "11";
  // Field order (58 before 53/54) matches dtinth/promptpay-qr, the de-facto
  // generator validated against real Thai bank apps; kept identical to the Go
  // adapter and pinned by the shared conformance vectors.
  let s = tlv("00", "01") + tlv("01", poi) + tlv("29", mai) + tlv("58", "TH") + tlv("53", "764");
  if (amount > 0) {
    const baht = Math.floor(amount / 100);
    const satang = (amount % 100).toString().padStart(2, "0");
    s += tlv("54", `${baht}.${satang}`);
  }
  s += "6304"; // CRC tag(63)+len(04)
  const sum = crc16(s).toString(16).toUpperCase().padStart(4, "0");
  return s + sum;
}

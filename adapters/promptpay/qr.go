// Package promptpay is an official-tier MonetaKit adapter (installed on demand)
// for one-time PromptPay payments. PromptPay is a push rail: the payer scans a
// QR and pushes money, so there is no vaulted instrument to pull off-session.
package promptpay

import (
	"fmt"
	"strings"
)

// ProxyType identifies the PromptPay account proxy encoded in the QR.
type ProxyType int

const (
	ProxyMobile     ProxyType = iota // 10-digit mobile, e.g. 0812345678
	ProxyNationalID                  // 13-digit national/tax id
	ProxyEWallet                     // 15-digit e-wallet id
)

const applicationID = "A000000677010111" // PromptPay AID (EMVCo tag 29 sub-tag 00)

// tlv encodes one EMVCo tag-length-value field (length is 2 zero-padded digits).
func tlv(tag, value string) string {
	return fmt.Sprintf("%s%02d%s", tag, len(value), value)
}

// onlyDigits strips any non-digit rune.
func onlyDigits(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, s)
}

// proxyField returns the EMVCo sub-tag and formatted value for a proxy.
func proxyField(t ProxyType, v string) (subTag, value string, err error) {
	d := onlyDigits(v)
	switch t {
	case ProxyMobile:
		if len(d) != 10 {
			return "", "", fmt.Errorf("promptpay: mobile must be 10 digits, got %q", v)
		}
		if d[0] != '0' {
			return "", "", fmt.Errorf("promptpay: mobile must start with 0, got %q", v)
		}
		return "01", "0066" + d[1:], nil // 0066 + last 9 digits = 13 chars
	case ProxyNationalID:
		if len(d) != 13 {
			return "", "", fmt.Errorf("promptpay: national id must be 13 digits, got %q", v)
		}
		return "02", d, nil
	case ProxyEWallet:
		if len(d) != 15 {
			return "", "", fmt.Errorf("promptpay: e-wallet id must be 15 digits, got %q", v)
		}
		return "03", d, nil
	default:
		return "", "", fmt.Errorf("promptpay: unknown proxy type %d", t)
	}
}

// QR builds an EMVCo Merchant-Presented PromptPay payload. amount is satang;
// amount 0 yields a static (no-amount) QR, amount > 0 a dynamic one.
func QR(t ProxyType, proxy string, amount int) (string, error) {
	if amount < 0 {
		return "", fmt.Errorf("promptpay: negative amount %d", amount)
	}
	subTag, val, err := proxyField(t, proxy)
	if err != nil {
		return "", err
	}
	mai := tlv("00", applicationID) + tlv(subTag, val)
	poi := "11"
	if amount > 0 {
		poi = "12"
	}
	var b strings.Builder
	b.WriteString(tlv("00", "01")) // payload format indicator
	b.WriteString(tlv("01", poi))  // point of initiation: 11 static / 12 dynamic
	b.WriteString(tlv("29", mai))  // merchant account info (PromptPay)
	// Field order (58 before 53/54) matches the de-facto PromptPay generator
	// (dtinth/promptpay-qr) that is validated against real Thai bank apps. EMVCo
	// TLV is order-independent for parsing, but matching it byte-for-byte removes
	// any risk with a strict reader — see conformance/adapters/promptpay.
	b.WriteString(tlv("58", "TH"))  // country code
	b.WriteString(tlv("53", "764")) // transaction currency THB
	if amount > 0 {
		b.WriteString(tlv("54", fmt.Sprintf("%d.%02d", amount/100, amount%100)))
	}
	b.WriteString("6304") // CRC tag(63)+len(04); value computed over this prefix
	return b.String() + fmt.Sprintf("%04X", crc16(b.String())), nil
}

// crc16 is CRC-16/CCITT-FALSE (poly 0x1021, init 0xFFFF) — the PromptPay/EMVCo checksum.
func crc16(s string) uint16 {
	crc := uint16(0xFFFF)
	for i := 0; i < len(s); i++ {
		crc ^= uint16(s[i]) << 8
		for j := 0; j < 8; j++ {
			if crc&0x8000 != 0 {
				crc = (crc << 1) ^ 0x1021
			} else {
				crc <<= 1
			}
		}
	}
	return crc
}

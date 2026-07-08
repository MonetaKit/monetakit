package promptpay

import (
	"fmt"
	"strings"
	"testing"
)

// CRC-16/CCITT-FALSE standard check value: CRC("123456789") == 0x29B1.
func TestCRC16CheckValue(t *testing.T) {
	if got := crc16("123456789"); got != 0x29B1 {
		t.Fatalf("crc16 check value = %04X, want 29B1", got)
	}
}

func TestDynamicQRMobile(t *testing.T) {
	got, err := QR(ProxyMobile, "0812345678", 10000) // 100.00 THB
	if err != nil {
		t.Fatal(err)
	}
	// Fully-specified EMVCo prefix (everything up to and including the CRC tag+len).
	prefix := "000201" + "010212" + "2937" + "0016A000000677010111" +
		"01130066812345678" + "5303764" + "5406100.00" + "5802TH" + "6304"
	if !strings.HasPrefix(got, prefix) {
		t.Fatalf("prefix mismatch:\n got %s\nwant %s...", got, prefix)
	}
	crc := got[len(prefix):]
	if len(crc) != 4 {
		t.Fatalf("crc length = %d, want 4", len(crc))
	}
	// The trailing CRC must validate against the payload it covers.
	if want := fmt.Sprintf("%04X", crc16(prefix)); crc != want {
		t.Fatalf("crc = %s, want %s", crc, want)
	}
}

func TestStaticQRHasNoAmount(t *testing.T) {
	got, err := QR(ProxyMobile, "0812345678", 0)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "010211") { // point-of-initiation = static
		t.Errorf("expected static POI 010211 in %s", got)
	}
	if strings.Contains(got, "5406") { // no amount tag (54) in a static QR
		t.Errorf("static QR should have no amount tag: %s", got)
	}
}

func TestProxyValidation(t *testing.T) {
	if _, err := QR(ProxyMobile, "12345", 100); err == nil {
		t.Error("expected error for short mobile")
	}
	if _, err := QR(ProxyNationalID, "1234567890123", 100); err != nil {
		t.Errorf("valid 13-digit national id rejected: %v", err)
	}
	if _, err := QR(ProxyMobile, "0812345678", -1); err == nil {
		t.Error("expected error for negative amount")
	}
	if _, err := QR(ProxyMobile, "1234567890", 100); err == nil {
		t.Error("expected error for 10-digit mobile not starting with 0")
	}
}

package promptpay

import (
	"encoding/json"
	"os"
	"testing"
)

func TestQRConformanceVectors(t *testing.T) {
	raw, err := os.ReadFile("../../conformance/adapters/promptpay/vectors.json")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		QR []struct {
			ProxyType string `json:"proxyType"`
			Proxy     string `json:"proxy"`
			Amount    int    `json:"amount"`
			Expected  string `json:"expected"`
		} `json:"qr"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	if len(doc.QR) == 0 {
		t.Fatal("no qr vectors")
	}
	types := map[string]ProxyType{"mobile": ProxyMobile, "nationalId": ProxyNationalID, "ewallet": ProxyEWallet}
	for _, v := range doc.QR {
		got, err := QR(types[v.ProxyType], v.Proxy, v.Amount)
		if err != nil {
			t.Fatalf("%s/%s: %v", v.ProxyType, v.Proxy, err)
		}
		if got != v.Expected {
			t.Errorf("%s/%s/%d:\n got %s\nwant %s", v.ProxyType, v.Proxy, v.Amount, got, v.Expected)
		}
	}
}

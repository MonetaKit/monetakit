package promptpay

import (
	"strings"
	"testing"

	"github.com/monetakit/monetakit/adapterkit"
	"github.com/monetakit/monetakit/planfile"
)

func TestChargeReturnsPendingWithQR(t *testing.T) {
	a := New(WithProxy(ProxyMobile, "0812345678"))
	res, err := a.Charge("cus_1",
		adapterkit.Money{Amount: 10000, Currency: "thb"},
		adapterkit.ChargeOpts{IdempotencyKey: "order_1"})
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != "pending" {
		t.Errorf("status = %q, want pending", res.Status)
	}
	if res.Action == nil || res.Action.Type != "promptpay_qr" || !strings.HasPrefix(res.Action.Value, "0002") {
		t.Errorf("action = %+v", res.Action)
	}
	if !strings.HasPrefix(res.ProviderRef, "pp_") {
		t.Errorf("providerRef = %q", res.ProviderRef)
	}
	// Deterministic: same idempotency key -> same ref.
	res2, _ := a.Charge("cus_1", adapterkit.Money{Amount: 10000, Currency: "thb"}, adapterkit.ChargeOpts{IdempotencyKey: "order_1"})
	if res.ProviderRef != res2.ProviderRef {
		t.Errorf("non-deterministic ref: %s vs %s", res.ProviderRef, res2.ProviderRef)
	}
}

func TestChargeRejectsNonTHB(t *testing.T) {
	a := New(WithProxy(ProxyMobile, "0812345678"))
	if _, err := a.Charge("cus_1", adapterkit.Money{Amount: 100, Currency: "usd"}, adapterkit.ChargeOpts{}); err == nil {
		t.Error("expected error for non-THB currency")
	}
}

func TestVaultUnsupportedAndCatalogNoops(t *testing.T) {
	a := New(WithProxy(ProxyMobile, "0812345678"))
	if _, err := a.Vault(nil); err == nil {
		t.Error("expected Vault to be unsupported")
	}
	st, err := a.Read()
	if err != nil || len(st.Products) != 0 {
		t.Errorf("Read should be an empty no-op: %+v %v", st, err)
	}
	if p := a.Diff(planfile.IR{}, st); p.Provider != "promptpay" || len(p.Changes) != 0 {
		t.Errorf("Diff should be empty: %+v", p)
	}
}

func TestCapabilitiesDeclarePushOnly(t *testing.T) {
	c := New().Capabilities()
	if c.RecurringEngine != "none" || c.HasCatalog {
		t.Errorf("caps = %+v; want recurringEngine none, hasCatalog false", c)
	}
}

func TestImplementsPaymentProvider(t *testing.T) {
	var _ adapterkit.PaymentProvider = New()
}

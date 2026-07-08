package stripe

import (
	"fmt"
	"os"
	"testing"

	"github.com/monetakit/monetakit/adapterkit"
	"github.com/monetakit/monetakit/planfile"
)

func TestDetectDrift(t *testing.T) {
	const secret = "whsec_test"
	a := New(WithAPIKey("x"))

	lock := planfile.IR{
		Products: map[string]planfile.Product{
			"pro": {
				Key: "product:pro", DisplayName: "Pro", Status: "active",
				Prices: map[string]planfile.LogicalPrice{
					"monthly": {Key: "product:pro:price:monthly"},
				},
			},
		},
	}
	detect := func(body string) adapterkit.Drift {
		d, err := a.DetectDrift([]byte(body), signStripe(t, []byte(body), secret), secret, lock)
		if err != nil {
			t.Fatalf("DetectDrift: %v", err)
		}
		return d
	}
	prodEvent := func(name string, active, managed bool) string {
		meta := `"foo":"bar"`
		if managed {
			meta = `"pac.key":"product:pro","pac.managed":"true"`
		}
		return fmt.Sprintf(`{"type":"product.updated","data":{"object":{"id":"prod_x","name":%q,"active":%t,"metadata":{%s}}}}`, name, active, meta)
	}
	priceEvent := func(active bool) string {
		return fmt.Sprintf(`{"type":"price.updated","data":{"object":{"id":"price_x","active":%t,"metadata":{"pac.key":"product:pro:price:monthly","pac.managed":"true"}}}}`, active)
	}

	// A REAL product.updated (no pac.* metadata) is not ours -> unmanaged.
	body, err := os.ReadFile("../../conformance/webhooks/events/product.updated.json")
	if err != nil {
		t.Fatal(err)
	}
	if d, _ := a.DetectDrift(body, signStripe(t, body, secret), secret, lock); d.Kind != "unmanaged" {
		t.Errorf("real (unmanaged) product.updated: kind=%q, want unmanaged", d.Kind)
	}

	// managed product renamed in Stripe -> display drift (tolerable)
	if d := detect(prodEvent("Renamed In Stripe", true, true)); d.Kind != "display" || d.Field != "name" || d.Expected != "Pro" {
		t.Errorf("rename should be display drift: %+v", d)
	}
	// managed, unchanged -> none
	if d := detect(prodEvent("Pro", true, true)); d.Kind != "none" {
		t.Errorf("unchanged product: %+v", d)
	}
	// managed product archived out of band -> structural
	if d := detect(prodEvent("Pro", false, true)); d.Kind != "structural" || d.Field != "active" {
		t.Errorf("archived product should be structural: %+v", d)
	}
	// managed price archived out of band -> structural (prices are immutable)
	if d := detect(priceEvent(false)); d.Kind != "structural" {
		t.Errorf("archived price should be structural: %+v", d)
	}
	// managed price still active -> none
	if d := detect(priceEvent(true)); d.Kind != "none" {
		t.Errorf("active price: %+v", d)
	}
}

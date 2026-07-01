package core

import (
	"strings"
	"testing"

	"github.com/monetakit/monetakit/adapterkit"
)

func TestFormat(t *testing.T) {
	p := adapterkit.Plan{Provider: "stripe", Changes: []adapterkit.PlanChange{
		{Key: "product:free", Type: "create", Detail: "create on stripe"},
		{Key: "product:pro:price:US", Type: "new_version", Detail: "content changed"},
		{Key: "product:old", Type: "archive", Detail: "not in Planfile"},
		{Key: "product:same", Type: "noop"},
	}}
	out := Format(p)

	for _, want := range []string{"stripe:", "+ product:free", "~ product:pro:price:US", "- product:old"} {
		if !strings.Contains(out, want) {
			t.Errorf("Format output missing %q\n%s", want, out)
		}
	}
	if strings.Contains(out, "product:same") {
		t.Errorf("noop should be hidden from output\n%s", out)
	}
}

func TestFormatWith_annotation(t *testing.T) {
	p := adapterkit.Plan{Provider: "stripe", Changes: []adapterkit.PlanChange{
		{Key: "product:pro:price:monthly", Type: "create", Detail: "create on stripe"},
		{Key: "product:pro", Type: "create", Detail: "create on stripe"},
	}}
	out := FormatWith(p, func(key string) string {
		if key == "product:pro:price:monthly" {
			return "20.00 USD /month"
		}
		return "" // products get no amount
	})
	if !strings.Contains(out, "20.00 USD /month  create on stripe") {
		t.Errorf("price line should carry the decoded amount before the detail:\n%s", out)
	}
}

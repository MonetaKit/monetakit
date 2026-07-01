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

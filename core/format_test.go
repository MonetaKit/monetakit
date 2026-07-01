package core

import (
	"strings"
	"testing"

	"github.com/monetakit/monetakit/adapterkit"
)

func TestFormat(t *testing.T) {
	p := adapterkit.Plan{Provider: "stripe", Changes: []adapterkit.PlanChange{
		{Key: "plan:free", Type: "create", Detail: "create on stripe"},
		{Key: "plan:pro:price:US", Type: "new_version", Detail: "content changed"},
		{Key: "plan:old", Type: "archive", Detail: "not in Planfile"},
		{Key: "plan:same", Type: "noop"},
	}}
	out := Format(p)

	for _, want := range []string{"stripe:", "+ plan:free", "~ plan:pro:price:US", "- plan:old"} {
		if !strings.Contains(out, want) {
			t.Errorf("Format output missing %q\n%s", want, out)
		}
	}
	if strings.Contains(out, "plan:same") {
		t.Errorf("noop should be hidden from output\n%s", out)
	}
}

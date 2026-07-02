package planfile

import (
	"strings"
	"testing"
)

func TestGenerateTypeScript(t *testing.T) {
	ir := IR{
		Features: map[string]Feature{"sso": {Key: "feature:sso"}, "seats": {Key: "feature:seats"}},
		Products: map[string]Product{"pro": {Key: "product:pro"}, "free": {Key: "product:free"}},
	}
	out := GenerateTypeScript(ir)

	for _, want := range []string{
		`declare module "@monetakit/react"`,
		`interface FeatureRegistry`,
		`"seats": true;`,
		`"sso": true;`,
		`export type Feature = "seats" | "sso";`,    // sorted
		`export type ProductName = "free" | "pro";`, // sorted
	} {
		if !strings.Contains(out, want) {
			t.Errorf("generated TS missing %q\n---\n%s", want, out)
		}
	}
	// deterministic ordering (sorted): seats before sso
	if strings.Index(out, `"seats": true;`) > strings.Index(out, `"sso": true;`) {
		t.Error("feature keys should be sorted")
	}
}

func TestGenerateTypeScript_empty(t *testing.T) {
	out := GenerateTypeScript(IR{})
	if !strings.Contains(out, "export type Feature = never;") {
		t.Errorf("empty IR should yield never unions:\n%s", out)
	}
}

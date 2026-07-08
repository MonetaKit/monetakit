package entitlements

import (
	"encoding/json"
	"os"
	"testing"
)

// The shared entitlement vectors are the reference answers (the TS SDK's check()
// is the reference implementation); this test holds the Go port to them, so the
// spine agrees bit-for-bit with the SDK on what a plan grants.
func TestEntitlementsConformance(t *testing.T) {
	b, err := os.ReadFile("../conformance/entitlements/vectors.json")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Vectors []struct {
			Name         string           `json:"name"`
			Entitlements map[string]any   `json:"entitlements"`
			Usage        map[string]int64 `json:"usage"`
			Feature      string           `json:"feature"`
			Expect       struct {
				Allowed   bool   `json:"allowed"`
				Remaining *int64 `json:"remaining"`
				Reason    string `json:"reason"`
			} `json:"expect"`
		} `json:"vectors"`
	}
	if err := json.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}
	if len(doc.Vectors) == 0 {
		t.Fatal("no vectors")
	}

	for _, v := range doc.Vectors {
		t.Run(v.Name, func(t *testing.T) {
			got := CheckFeature(v.Entitlements, v.Usage, v.Feature)
			if got.Allowed != v.Expect.Allowed {
				t.Errorf("allowed = %v, want %v", got.Allowed, v.Expect.Allowed)
			}
			if v.Expect.Remaining != nil {
				if got.Remaining == nil || *got.Remaining != *v.Expect.Remaining {
					t.Errorf("remaining = %v, want %d", got.Remaining, *v.Expect.Remaining)
				}
			}
			if v.Expect.Reason != "" && got.Reason != v.Expect.Reason {
				t.Errorf("reason = %q, want %q", got.Reason, v.Expect.Reason)
			}
		})
	}
}

package stripe

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/monetakit/monetakit/adapterkit"
	"github.com/monetakit/monetakit/core"
	"github.com/monetakit/monetakit/planfile"
)

func TestRead_httpError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"error":{"message":"boom"}}`, http.StatusInternalServerError)
	}))
	defer srv.Close()

	if _, err := New(WithBaseURL(srv.URL), WithAPIKey("x")).Read(); err == nil {
		t.Error("expected an error when Stripe returns 500")
	}
}

func TestApply_httpError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"error":{"message":"bad request"}}`, http.StatusBadRequest)
	}))
	defer srv.Close()

	ir, err := planfile.Compile([]string{"../../examples/Planfile"})
	if err != nil {
		t.Fatal(err)
	}
	plan := core.Diff("stripe", ir, adapterkit.CanonicalState{})
	if _, err := New(WithBaseURL(srv.URL), WithAPIKey("x")).Apply(ir, adapterkit.CanonicalState{}, plan); err == nil {
		t.Error("expected an error when Stripe returns 400 during Apply")
	}
}

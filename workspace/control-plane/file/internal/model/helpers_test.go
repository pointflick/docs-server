package model_test

import (
	"testing"

	"github.com/pointflick/control-plane/internal/model"
)

func TestKindHelpers(t *testing.T) {
	for _, k := range []string{model.KindRing, model.KindRx, model.KindEdge, model.KindDevice} {
		if !model.IsValidKind(k) {
			t.Fatalf("%q should be valid", k)
		}
	}
	if model.IsValidKind("nope") {
		t.Fatal("unknown kind must be rejected")
	}
	if !model.KindsValid([]string{model.KindRing, model.KindDevice}) {
		t.Fatal("valid kinds list rejected")
	}
	if model.KindsValid([]string{model.KindRing, "nope"}) {
		t.Fatal("invalid kinds list accepted")
	}
	if !model.KindAllowed(nil, model.KindRx) {
		t.Fatal("nil device kinds should allow every kind")
	}
	if model.KindAllowed([]string{}, model.KindRx) {
		t.Fatal("empty non-nil device kinds should allow none")
	}
	if !model.KindAllowed([]string{model.KindRx, model.KindDevice}, model.KindDevice) {
		t.Fatal("listed kind should be allowed")
	}
	if model.KindAllowed([]string{model.KindRx}, model.KindDevice) {
		t.Fatal("unlisted kind should be denied")
	}
}

func TestScopeActionAndKeys(t *testing.T) {
	mask := model.ScopeMask([]string{model.ScopeSignChallenge, model.ScopeIRReport})
	if !model.HasScope(mask, model.ScopeSignChallenge) ||
		!model.HasScope(mask, model.ScopeIRReport) ||
		model.HasScope(mask, model.ScopeAdmin) {
		t.Fatalf("scope mask mismatch: %b", mask)
	}
	if !model.IsValidAction(model.ActionOn) || model.IsValidAction(0x55) {
		t.Fatal("action validation mismatch")
	}
	if got, want := model.WorkloadKey(model.KindRing, 7), "ring/7"; got != want {
		t.Fatalf("WorkloadKey=%q want %q", got, want)
	}
	if got, want := model.CommandKey("ses_abc", 3), "ses_abc|3"; got != want {
		t.Fatalf("CommandKey=%q want %q", got, want)
	}
}

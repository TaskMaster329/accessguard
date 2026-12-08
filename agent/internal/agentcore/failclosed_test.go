package agentcore

import "testing"

func TestOnlyApprovedAllows(t *testing.T) {
	allow := func(status string) bool { return status == "APPROVED" }
	for _, st := range []string{"DENIED", "EXPIRED", "CANCELLED", "TIMEOUT", "ERROR", "PENDING"} {
		if allow(st) {
			t.Fatalf("%s must not allow", st)
		}
	}
	if !allow("APPROVED") {
		t.Fatal("APPROVED must allow")
	}
}

func TestEqualFold(t *testing.T) {
	if !equalFold("BreakGlass", "breakglass") {
		t.Fatal("expected fold match")
	}
	if equalFold("a", "ab") {
		t.Fatal("length mismatch")
	}
}

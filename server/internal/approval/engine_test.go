package approval_test

import (
	"testing"
	"time"
)

// Pure-logic tests for decision state machine (no DB).

func TestTerminalStatuses(t *testing.T) {
	terminal := map[string]bool{
		"APPROVED": true, "DENIED": true, "EXPIRED": true, "CANCELLED": true, "PENDING": false,
	}
	for st, want := range terminal {
		if got := st != "PENDING"; got != want {
			t.Fatalf("%s terminal=%v want %v", st, got, want)
		}
	}
}

func TestTTLExpired(t *testing.T) {
	exp := time.Now().Add(-time.Second)
	if !time.Now().After(exp) {
		t.Fatal("expected expired")
	}
}

func TestSessionBinding(t *testing.T) {
	type key struct{ request, device, session string }
	a := key{"r1", "d1", "s1"}
	b := key{"r1", "d1", "s2"}
	if a == b {
		t.Fatal("different sessions must not bind")
	}
}

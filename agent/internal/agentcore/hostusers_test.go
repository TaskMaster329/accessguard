package agentcore

import (
	"runtime"
	"testing"
)

func TestEnsureRoot(t *testing.T) {
	out := ensureRoot(nil)
	if len(out) == 0 {
		t.Fatal("expected root/Administrator")
	}
	want := "root"
	if runtime.GOOS == "windows" {
		want = "Administrator"
	}
	if out[0].Username != want {
		t.Fatalf("got %s want %s", out[0].Username, want)
	}
}

func TestListLocalLoginsNonEmpty(t *testing.T) {
	users := ListLocalLogins()
	if len(users) == 0 {
		t.Fatal("expected at least root/Administrator")
	}
}

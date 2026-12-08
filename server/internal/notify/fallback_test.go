package notify_test

import "testing"

// ADR-001: fallback only when primary unavailable or unset.

func shouldFallback(primaryConfigured bool, primaryStatus string) bool {
	if !primaryConfigured {
		return true
	}
	return primaryStatus == "ProviderUnavailable"
}

func TestFallbackRules(t *testing.T) {
	cases := []struct {
		primaryConfigured bool
		status            string
		want              bool
	}{
		{false, "", true},
		{true, "Delivered", false},
		{true, "UserNotResponding", false},
		{true, "DeliveryFailed", false},
		{true, "DeliveryUnknown", false},
		{true, "ProviderUnavailable", true},
	}
	for _, c := range cases {
		if got := shouldFallback(c.primaryConfigured, c.status); got != c.want {
			t.Fatalf("cfg=%v status=%s got=%v want=%v", c.primaryConfigured, c.status, got, c.want)
		}
	}
}

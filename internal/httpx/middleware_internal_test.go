package httpx

import (
	"errors"
	"testing"
)

// TestGenerateIdFallback exercises the "unknown" fallback path, which can only
// be reached when the entropy source fails. randRead is swapped out so the test
// does not depend on crypto/rand actually failing.
func TestGenerateIdFallback(t *testing.T) {
	original := randRead
	t.Cleanup(func() { randRead = original })

	randRead = func([]byte) (int, error) {
		return 0, errors.New("entropy source unavailable")
	}

	if got := generateId(); got != "unknown" {
		t.Fatalf("generateId() = %q, want %q", got, "unknown")
	}
}

// TestGenerateIdFormat guards the happy path: 16 random bytes encoded as 32
// lowercase hex characters.
func TestGenerateIdFormat(t *testing.T) {
	id := generateId()
	if len(id) != 32 {
		t.Fatalf("generateId() = %q, want 32 characters", id)
	}
	for _, c := range id {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			t.Fatalf("generateId() = %q, want lowercase hex only", id)
		}
	}
}

package version

import (
	"strings"
	"testing"
)

func TestString(t *testing.T) {
	got := String("waygated")
	for _, want := range []string{"waygated", Version, Commit, BuildDate} {
		if !strings.Contains(got, want) {
			t.Fatalf("String() = %q, expected substring %q", got, want)
		}
	}

	fallback := String("")
	if !strings.HasPrefix(fallback, "waygate ") {
		t.Fatalf("String(\"\") = %q, expected fallback prefix", fallback)
	}
}

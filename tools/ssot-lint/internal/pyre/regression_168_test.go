package pyre

import (
	"regexp"
	"testing"
)

func TestBoundaryRetryKeepsAlternationPriority(t *testing.T) {
	re := regexp.MustCompile(`ab|abc-d|abc`)
	got, _, ok := FindFirstString(re, "abc-d ", true, true)
	if !ok || got != "abc-d" {
		t.Fatalf("FindFirstString = %q, %v; want abc-d, true", got, ok)
	}
}

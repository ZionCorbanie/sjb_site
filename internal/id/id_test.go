package id

import (
	"strings"
	"testing"
)

func TestNewUUIDFormatAndUniqueness(t *testing.T) {
	first := NewUUID()
	second := NewUUID()
	if !IsUUID(first) || !IsUUID(second) {
		t.Fatalf("NewUUID returned invalid UUIDs: %q %q", first, second)
	}
	if first == second {
		t.Fatalf("NewUUID returned duplicate values: %q", first)
	}
	if first[14] != '4' {
		t.Fatalf("NewUUID version nibble = %q, want 4 (%q)", first[14], first)
	}
}

func TestIsUUID(t *testing.T) {
	valid := NewUUID()
	invalid := []string{
		"",
		strings.ReplaceAll(valid, "-", ""),
		strings.ToUpper(valid) + "x",
		"zzzzzzzz-zzzz-zzzz-zzzz-zzzzzzzzzzzz",
		"12345678-1234-1234-1234-12345678901",
	}
	for _, value := range invalid {
		if IsUUID(value) {
			t.Fatalf("IsUUID(%q) = true, want false", value)
		}
	}
}

func TestNewShort(t *testing.T) {
	first := NewShort()
	if len(first) != 16 {
		t.Fatalf("NewShort length = %d, want 16 (%q)", len(first), first)
	}
	for _, c := range first {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			t.Fatalf("NewShort returned non-hex character %q in %q", c, first)
		}
	}
	if first == NewShort() {
		t.Fatalf("NewShort returned duplicate value")
	}
}

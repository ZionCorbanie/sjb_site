package format

import (
	"testing"

	"sjb_site/internal/store"
)

func TestPersonName(t *testing.T) {
	if got := PersonName("Daan", "Visser"); got != "Daan Visser" {
		t.Fatalf("unexpected name %q", got)
	}
	if got := PersonName(" Daan ", " Visser "); got != "Daan Visser" {
		t.Fatalf("expected trimmed name, got %q", got)
	}
	if got := PersonName("", "Visser"); got != "Visser" {
		t.Fatalf("unexpected name %q", got)
	}
	if got := PersonName("", ""); got != "" {
		t.Fatalf("expected empty name, got %q", got)
	}
}

func TestPersonNameOr(t *testing.T) {
	if got := PersonNameOr("", "", "daan.visser"); got != "daan.visser" {
		t.Fatalf("expected fallback, got %q", got)
	}
	if got := PersonNameOr("Daan", "Visser", "daan.visser"); got != "Daan Visser" {
		t.Fatalf("expected full name, got %q", got)
	}
}

func TestGroupName(t *testing.T) {
	if got := GroupName(nil); got != "" {
		t.Fatalf("expected empty group name, got %q", got)
	}
	if got := GroupName(&store.Group{Name: "De Jonge Honden", Prefix: "J.C."}); got != "J.C. De Jonge Honden" {
		t.Fatalf("unexpected group name %q", got)
	}
	if got := GroupName(&store.Group{Name: "Feestcommissie"}); got != "Feestcommissie" {
		t.Fatalf("unexpected group name %q", got)
	}
}

func TestTruncate(t *testing.T) {
	if got := Truncate("kort", 10); got != "kort" {
		t.Fatalf("unexpected truncation %q", got)
	}
	if got := Truncate("abcdef", 5); got != "ab..." {
		t.Fatalf("unexpected truncation %q", got)
	}
	if got := Truncate("abcdef", 3); got != "abc" {
		t.Fatalf("unexpected truncation %q", got)
	}
	if got := Truncate("áéíóú", 4); got != "á..." {
		t.Fatalf("expected rune-safe truncation, got %q", got)
	}
}

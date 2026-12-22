package store

import "testing"

func TestDefaultGroupPrefix(t *testing.T) {
	defaults := map[string]string{
		"jaarclub":        "J.C.",
		"gilde":           "Gilde",
		"commissie":       "Com",
		"dispuut":         "Dispuut",
		"bestuur":         "Bestuur",
		"ondervereniging": "Ondervereniging",
		"huis":            "Huize",
		"werkgroep":       "WG",
		"barploeg":        "Barploeg",
		"overkoepelend":   "",
		"onbekend":        "",
	}
	for groupType, want := range defaults {
		if got := DefaultGroupPrefix(groupType); got != want {
			t.Fatalf("DefaultGroupPrefix(%q) = %q, want %q", groupType, got, want)
		}
	}
}

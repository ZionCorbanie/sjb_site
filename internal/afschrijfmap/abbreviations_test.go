package afschrijfmap

import (
	"testing"
	"unicode/utf8"
)

func TestAbbreviateNamesResolvesSeededResourceCollisions(t *testing.T) {
	names := []string{
		"Achterzaal",
		"Benedenzaal",
		"Vergaderruimte",
		"Keuken",
		"Eetzaal",
		"Achterzaaltap",
		"Tapinstallatie benedenzaal",
		"Beamer 1",
		"Beamer 2",
		"Beamer",
		"Busje",
		"Speakers",
	}
	short := AbbreviateNames(names)
	seen := map[string]string{}
	for index, label := range short {
		if label == "" || utf8.RuneCountInString(label) > 3 {
			t.Fatalf("abbreviation %q for %q should contain 1-3 characters", label, names[index])
		}
		if previous, exists := seen[label]; exists {
			t.Fatalf("duplicate abbreviation %q for %q and %q", label, previous, names[index])
		}
		seen[label] = names[index]
	}
	if short[0] == short[5] {
		t.Fatalf("Achterzaal and Achterzaaltap must differ: %q", short[0])
	}
	if short[7] == short[8] || short[7] == short[9] || short[8] == short[9] {
		t.Fatalf("Beamer variants must differ: %q %q %q", short[7], short[8], short[9])
	}
	if short[5] != "ACT" {
		t.Fatalf("Achterzaaltap abbreviation = %q, want ACT", short[5])
	}
}

func TestAbbreviateNamesHandlesEmptyAndPunctuation(t *testing.T) {
	short := AbbreviateNames([]string{"  ", "Beamer-1", "beamer 1"})
	if len(short) != 3 {
		t.Fatalf("unexpected result %v", short)
	}
	if short[0] == "" || short[1] == short[2] {
		t.Fatalf("unexpected abbreviations %v", short)
	}
}

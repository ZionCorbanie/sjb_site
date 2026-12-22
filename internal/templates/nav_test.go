package templates

import "testing"

func TestWebalmanakNavIncludesBarploegenAndOnderverenigingen(t *testing.T) {
	expected := map[string]string{
		"Barploegen":        "/webalmanak/barploeg",
		"Onderverenigingen": "/webalmanak/ondervereniging",
		"Disputen":          "/webalmanak/dispuut",
	}
	for _, item := range webalmanakDrop {
		if link, ok := expected[item.name]; ok {
			if item.link != link {
				t.Fatalf("expected %q to link to %q, got %q", item.name, link, item.link)
			}
			delete(expected, item.name)
		}
	}
	if len(expected) != 0 {
		t.Fatalf("expected Webalmanak navigation to include %+v", expected)
	}
}

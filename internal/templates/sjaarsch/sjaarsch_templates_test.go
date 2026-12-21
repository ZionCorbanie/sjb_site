package sjaarsch

import (
	"strings"
	"testing"

	"sjb_site/internal/store"
	"sjb_site/internal/templates/templatetest"
)

func TestSjaarschRendersUserAndJaarclub(t *testing.T) {
	daily := &store.DailySjaarsch{
		User: &store.User{
			ID:        8,
			Username:  "daan.visser",
			FirstName: "Daan",
			LastName:  "Visser",
			Image:     "/static/uploads/user/daan.jpg",
		},
		Jaarclub: &store.Group{ID: 20, Name: "De Jonge Honden", Prefix: "J.C.", GroupType: "jaarclub"},
	}

	body := templatetest.Render(t, Sjaarsch(daily))
	for _, want := range []string{
		`id="sjaarsch"`,
		"Sjaarsch van de dag",
		"Daan Visser",
		"J.C. De Jonge Honden",
		`href="/webalmanak/leden/8"`,
		"/static/uploads/user/daan.jpg",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in rendered sjaarsch", want)
		}
	}
	if strings.Contains(body, "JC incest") {
		t.Fatalf("did not expect JC incest placeholder in rendered sjaarsch")
	}
}

func TestSjaarschFallsBackToUsernameAndPlaceholderImage(t *testing.T) {
	daily := &store.DailySjaarsch{
		User: &store.User{ID: 9, Username: "alleen.username"},
	}

	body := templatetest.Render(t, Sjaarsch(daily))
	if !strings.Contains(body, "alleen.username") || !strings.Contains(body, "/static/img/placeholder-150x150.png") {
		t.Fatalf("expected username and placeholder image fallback in rendered sjaarsch")
	}
	if strings.Contains(body, "Jaarclub:") {
		t.Fatalf("did not expect jaarclub label when member has no jaarclub")
	}
}

func TestSjaarschRendersEmptyState(t *testing.T) {
	for _, daily := range []*store.DailySjaarsch{nil, {}, {User: nil}} {
		body := templatetest.Render(t, Sjaarsch(daily))
		if !strings.Contains(body, "Geen sjaarsch van de dag gevonden") {
			t.Fatalf("expected empty state in rendered sjaarsch")
		}
		if strings.Contains(body, `/webalmanak/leden/`) {
			t.Fatalf("did not expect profile link for empty daily sjaarsch")
		}
	}
}

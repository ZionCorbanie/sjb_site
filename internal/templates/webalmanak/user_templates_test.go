package webalmanak

import (
	"strings"
	"testing"
	"time"

	"sjb_site/internal/store"
	"sjb_site/internal/templates/templatetest"
)

func TestUserProfileGroupsAreSortedAndRenderedOncePerType(t *testing.T) {
	start := time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)
	user := &store.User{
		ID:          7,
		FirstName:   "Emma",
		LastName:    "Smit",
		Username:    "emma.smit",
		Email:       "emma@sjb.local",
		PhoneNumber: "0612345678",
		StartDate:   start,
		Image:       "/static/img/placeholder-150x150.png",
	}
	groups := []store.GroupUser{
		{GroupID: 5, UserID: 7, Group: store.Group{ID: 5, Name: "Zeta Commissie", GroupType: "commissie", StartDate: start}},
		{GroupID: 2, UserID: 7, Group: store.Group{ID: 2, Name: "Oude Garde", GroupType: "jaarclub", StartDate: start}},
		{GroupID: 4, UserID: 7, Group: store.Group{ID: 4, Name: "Kroegtijgers", GroupType: "gilde", StartDate: start}},
		{GroupID: 1, UserID: 7, Group: store.Group{ID: 1, Name: "Alpha Commissie", GroupType: "commissie", StartDate: start}},
		{GroupID: 3, UserID: 7, Group: store.Group{ID: 3, Name: "Nieuwe Gilde", GroupType: "gilde", StartDate: start}},
		{GroupID: 6, UserID: 7, Group: store.Group{ID: 6, Name: "Bestuur 2026", GroupType: "bestuur", StartDate: start}},
		{GroupID: 7, UserID: 7, Group: store.Group{ID: 7, Name: "Huis aan de Delft", GroupType: "huis", StartDate: start}},
		{GroupID: 8, UserID: 7, Group: store.Group{ID: 8, Name: "Barploeg Vrijdag", GroupType: "barploeg", StartDate: start}},
		{GroupID: 9, UserID: 7, Group: store.Group{ID: 9, Name: "Leukotheia", GroupType: "ondervereniging", StartDate: start}},
		{GroupID: 10, UserID: 7, Group: store.Group{ID: 10, Name: "Werkgroep Website", GroupType: "werkgroep", StartDate: start}},
		{GroupID: 11, UserID: 7, Group: store.Group{ID: 11, Name: "Dispuut der Oude Wijzen", GroupType: "dispuut", StartDate: start}},
	}

	body := templatetest.Render(t, User(user, &groups))
	for _, label := range []string{"Jaarclubs", "Gilden", "Besturen", "Commissies", "Huizen", "Barploegen", "Onderverenigingen", "Werkgroepen", "Disputen"} {
		if count := strings.Count(body, label); count != 1 {
			t.Fatalf("expected one %q heading, got %d in %s", label, count, body)
		}
	}

	sequence := []string{
		"Jaarclubs", "Oude Garde",
		"Gilden", "Kroegtijgers", "Nieuwe Gilde",
		"Besturen", "Bestuur 2026",
		"Commissies", "Alpha Commissie", "Zeta Commissie",
		"Huizen", "Huis aan de Delft",
		"Barploegen", "Barploeg Vrijdag",
		"Onderverenigingen", "Leukotheia",
		"Werkgroepen", "Werkgroep Website",
		"Disputen", "Dispuut der Oude Wijzen",
	}
	previous := -1
	for _, item := range sequence {
		index := strings.Index(body, item)
		if index < 0 {
			t.Fatalf("expected %q in profile output", item)
		}
		if index <= previous {
			t.Fatalf("expected %q after previous item, got order in %s", item, body)
		}
		previous = index
	}
}

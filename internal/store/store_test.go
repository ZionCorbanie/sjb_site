package store

import "testing"

func TestDefaultGroupPrefix(t *testing.T) {
	defaults := map[string]string{
		"jaarclub":        "J.C.",
		"gilde":           "Gilde",
		"commissie":       "Com",
		"dispuut":         "Dispuut",
		"extra":           "Extra",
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

func TestGroupIsPubliclyVisible(t *testing.T) {
	cases := []struct {
		name  string
		group Group
		want  bool
	}{
		{name: "regular group", group: Group{GroupType: "commissie"}, want: true},
		{name: "hidden group", group: Group{GroupType: "commissie", Hidden: true}, want: false},
		{name: "extra group", group: Group{GroupType: "extra"}, want: false},
		{name: "extra hidden group", group: Group{GroupType: "extra", Hidden: true}, want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.group.IsPubliclyVisible(); got != tc.want {
				t.Fatalf("IsPubliclyVisible() = %v, want %v", got, tc.want)
			}
		})
	}

	visible := FilterPublicGroups([]Group{
		{ID: 1, Name: "Commissie", GroupType: "commissie"},
		{ID: 2, Name: "Verborgen", GroupType: "commissie", Hidden: true},
		{ID: 3, Name: "Persoonlijk", GroupType: "extra"},
	})
	if len(visible) != 1 || visible[0].ID != 1 {
		t.Fatalf("unexpected filtered groups: %+v", visible)
	}
}

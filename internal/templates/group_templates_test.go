package templates

import (
	"strings"
	"testing"
	"time"

	"sjb_site/internal/store"
)

func TestAdminGroupListViewCoversAllGroupTypesAndFilters(t *testing.T) {
	start := time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)
	groups := []store.Group{
		{ID: 1, Name: "Feestcommissie", GroupType: "overkoepelend", StartDate: start},
		{ID: 2, Name: "Activiteitencommissie", GroupType: "commissie", StartDate: start},
		{ID: 3, Name: "Bestuur 2026", GroupType: "bestuur", StartDate: start},
		{ID: 4, Name: "Barploeg Vrijdag", GroupType: "barploeg", StartDate: start},
		{ID: 5, Name: "Gilde der Kroegtijgers", GroupType: "gilde", StartDate: start},
		{ID: 6, Name: "Huis aan de Oude Delft", GroupType: "huis", StartDate: start},
		{ID: 7, Name: "De Vroege Vogels", GroupType: "jaarclub", StartDate: start},
		{ID: 8, Name: "Werkgroep Website", GroupType: "werkgroep", StartDate: start},
	}
	parents := []store.ParentGroup{{ParentID: 1, ChildID: 2}}

	view := NewAdminGroupListView(&groups, &parents, "", "")
	if view.Total != 8 || len(view.Sections) != 8 {
		t.Fatalf("expected all 8 group types, got total=%d sections=%d", view.Total, len(view.Sections))
	}
	if len(view.TypeOptions) != 8 {
		t.Fatalf("expected 8 type filter options, got %d", len(view.TypeOptions))
	}

	labels := make(map[string]bool)
	for _, section := range view.Sections {
		labels[section.Label] = true
	}
	for _, label := range []string{"Barploegen", "Besturen", "Commissies", "Gilden", "Huizen", "Jaarclubs", "Overkoepelende groepen", "Werkgroepen"} {
		if !labels[label] {
			t.Fatalf("expected section label %q in %+v", label, labels)
		}
	}

	var childParent string
	for _, section := range view.Sections {
		for _, item := range section.Groups {
			if item.Group.ID == 2 {
				childParent = item.ParentName
			}
		}
	}
	if childParent != "Feestcommissie" {
		t.Fatalf("expected parent name for child group, got %q", childParent)
	}

	filtered := NewAdminGroupListView(&groups, &parents, "activiteiten", "")
	if filtered.Total != 1 || !filtered.HasFilters() {
		t.Fatalf("expected query to match one group, got %+v", filtered)
	}
	if len(filtered.Sections) != 1 || filtered.Sections[0].Groups[0].Group.ID != 2 {
		t.Fatalf("unexpected filtered sections %+v", filtered.Sections)
	}

	byType := NewAdminGroupListView(&groups, &parents, "", "commissie")
	if byType.Total != 1 || byType.Type != "commissie" || len(byType.Sections) != 1 || byType.Sections[0].Label != "Commissies" {
		t.Fatalf("unexpected type filter result %+v", byType)
	}

	invalidType := NewAdminGroupListView(&groups, &parents, "", "onbekend")
	if invalidType.Type != "" || invalidType.Total != 8 {
		t.Fatalf("expected invalid type filter to be ignored, got %+v", invalidType)
	}
}

func TestAdminGroupViewsRenderAllControlsAndRoles(t *testing.T) {
	start := time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)
	groups := []store.Group{
		{ID: 1, Name: "Feestcommissie", GroupType: "overkoepelend", StartDate: start},
		{ID: 5, Name: "Activiteitencommissie", GroupType: "commissie", StartDate: start, Description: "Borrels en activiteiten"},
	}
	group := groups[1]
	members := []store.GroupUser{{
		GroupID:  5,
		UserID:   7,
		Status:   "lid",
		Title:    "Voorzitter",
		Function: "voorzitter",
		User:     store.User{ID: 7, FirstName: "Emma", LastName: "Smit", Username: "emma.smit"},
	}}
	listView := NewAdminGroupListView(&groups, nil, "", "")
	editorView := NewAdminGroupEditorView(&group, 1, &members, &groups)

	body := renderTemplateComponent(t, AdminGroups(listView, editorView))
	for _, want := range []string{
		`id="groups"`,
		`hx-ext="response-targets"`,
		"Groepen beheren",
		"Groep zoeken",
		"Alle types",
		"Overkoepelende groepen",
		"Barploegen",
		"Commissies",
		"Feestcommissie",
		`hx-get="/admin/groepen/5"`,
		`hx-delete="/admin/groepen/5"`,
		`hx-put="/admin/groepen/5"`,
		"Groep opslaan",
		`id="group-members"`,
		"Leden en rollen",
		"Emma Smit",
		"Status",
		"Rol",
		"Voorzitter",
		`hx-patch="/admin/groepen/5/leden/7"`,
		`hx-delete="/admin/groepen/5/leden/7"`,
		`hx-get="/admin/groepen/5/leden/zoeken"`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in rendered admin groups", want)
		}
	}
	if strings.Contains(body, `hx-delete="/admin/groepen/5"`) == false {
		t.Fatalf("expected delete action")
	}

	newEditor := NewAdminGroupEditorView(nil, 0, nil, &groups)
	newBody := renderTemplateComponent(t, AdminGroups(listView, newEditor))
	if !strings.Contains(newBody, `hx-post="/admin/groepen"`) || !strings.Contains(newBody, "Groep aanmaken") {
		t.Fatalf("expected create form in new group editor")
	}
	if strings.Contains(newBody, `id="group-members"`) {
		t.Fatalf("did not expect members section in new group editor")
	}
}

func TestAdminGroupEditorExcludesSelfFromParentOptions(t *testing.T) {
	groups := []store.Group{
		{ID: 1, Name: "Feestcommissie", GroupType: "overkoepelend"},
		{ID: 2, Name: "Activiteitencommissie", GroupType: "commissie"},
		{ID: 3, Name: "Bestuur 2026", GroupType: "bestuur"},
	}
	view := NewAdminGroupEditorView(&groups[0], 0, nil, &groups)
	if len(view.ParentOptions) != 0 {
		t.Fatalf("expected umbrella group to exclude itself from parent options, got %+v", view.ParentOptions)
	}
	members := []store.GroupUser{}
	editorView := NewAdminGroupEditorView(&groups[1], 1, &members, &groups)
	if len(editorView.ParentOptions) != 1 || editorView.ParentOptions[0].ID != 1 {
		t.Fatalf("unexpected parent options %+v", editorView.ParentOptions)
	}
}

func TestAdminGroupUserResultsAndChairGroupEditRenderForms(t *testing.T) {
	users := []store.User{{ID: 8, FirstName: "Daan", LastName: "Visser", Username: "daan.visser", Email: "daan@sjb.local"}}
	body := renderTemplateComponent(t, AdminGroupUserResults(users, 5, "daan"))
	for _, want := range []string{"Daan Visser", "Toevoegen", `hx-post="/admin/groepen/5/leden"`, "daan.visser"} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in user search results, got %s", want, body)
		}
	}
	empty := renderTemplateComponent(t, AdminGroupUserResults(nil, 5, ""))
	if !strings.Contains(empty, "Typ om een lid te zoeken.") {
		t.Fatalf("expected empty search hint")
	}

	group := &store.Group{ID: 5, Name: "Activiteitencommissie", GroupType: "commissie", StartDate: time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)}
	editBody := renderTemplateComponent(t, GroupEdit(group))
	for _, want := range []string{
		"Groep bewerken",
		"Terug naar groep",
		`hx-patch="/webalmanak/groep/5/edit"`,
		`id="group-edit-error"`,
		"Wijzigingen opslaan",
	} {
		if !strings.Contains(editBody, want) {
			t.Fatalf("expected %q in group edit page", want)
		}
	}
}

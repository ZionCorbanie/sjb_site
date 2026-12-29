package webalmanak

import (
	"strings"
	"testing"
	"time"

	"sjb_site/internal/store"
	"sjb_site/internal/templates/templatetest"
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
		{ID: 9, Name: "Leukotheia", GroupType: "ondervereniging", StartDate: start},
		{ID: 10, Name: "Dispuut der Oude Wijzen", GroupType: "dispuut", StartDate: start},
		{ID: 11, Name: "Persoonlijke BEER", GroupType: "extra", Hidden: true, StartDate: start},
	}
	parents := []store.ParentGroup{{ParentID: 1, ChildID: 2}}

	view := NewAdminGroupListView(&groups, &parents, "", "")
	if view.Total != 11 || len(view.Sections) != 11 {
		t.Fatalf("expected all 11 group types, got total=%d sections=%d", view.Total, len(view.Sections))
	}
	if len(view.TypeOptions) != 11 {
		t.Fatalf("expected 11 type filter options, got %d", len(view.TypeOptions))
	}

	labels := make(map[string]bool)
	for _, section := range view.Sections {
		labels[section.Label] = true
	}
	for _, label := range []string{"Barploegen", "Besturen", "Commissies", "Disputen", "Extra groepen", "Gilden", "Huizen", "Jaarclubs", "Onderverenigingen", "Overkoepelende groepen", "Werkgroepen"} {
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
	disputen := NewAdminGroupListView(&groups, &parents, "", "dispuut")
	if disputen.Total != 1 || disputen.Type != "dispuut" || len(disputen.Sections) != 1 || disputen.Sections[0].Label != "Disputen" {
		t.Fatalf("unexpected dispute filter result %+v", disputen)
	}
	extra := NewAdminGroupListView(&groups, &parents, "", "extra")
	if extra.Total != 1 || extra.Type != "extra" || len(extra.Sections) != 1 || extra.Sections[0].Label != "Extra groepen" {
		t.Fatalf("unexpected extra filter result %+v", extra)
	}

	invalidType := NewAdminGroupListView(&groups, &parents, "", "onbekend")
	if invalidType.Type != "" || invalidType.Total != 11 {
		t.Fatalf("expected invalid type filter to be ignored, got %+v", invalidType)
	}
}

func TestAdminGroupViewsRenderAllControlsAndRoles(t *testing.T) {
	start := time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)
	groups := []store.Group{
		{ID: 1, Name: "Feestcommissie", GroupType: "overkoepelend", StartDate: start},
		{ID: 5, Name: "Activiteitencommissie", Prefix: "Com", GroupType: "commissie", StartDate: start, Description: "Borrels en activiteiten"},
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

	body := templatetest.Render(t, AdminGroups(listView, editorView))
	for _, want := range []string{
		`id="groups"`,
		`hx-ext="response-targets"`,
		"Groepen beheren",
		"Groep zoeken",
		"Alle types",
		"Overkoepelende groepen",
		"Onderverenigingen",
		"Barploegen",
		"Commissies",
		"Feestcommissie",
		`name="prefix"`,
		`id="group-prefix"`,
		`value="Com"`,
		`maxlength="20"`,
		`name="hidden"`,
		`id="group-hidden"`,
		"Verborgen in webalmanak",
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
		"size-8",
		`aria-label="Status van Emma Smit"`,
		`aria-label="Rol van Emma Smit"`,
		`aria-label="Titel van Emma Smit"`,
		`hx-patch="/admin/groepen/5/leden"`,
		`hx-delete="/admin/groepen/5/leden/7"`,
		`hx-get="/admin/groepen/5/leden/zoeken"`,
		`id="group-members-form"`,
		`form="group-members-form"`,
		"Leden opslaan",
		`name="user_id" value="7"`,
		`name="status_7"`,
		`name="function_7"`,
		`name="title_7"`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in rendered admin groups", want)
		}
	}
	if strings.Contains(body, ">Opslaan</button>") {
		t.Fatalf("did not expect per-member save buttons")
	}
	if strings.Contains(body, `hx-delete="/admin/groepen/5"`) == false {
		t.Fatalf("expected delete action")
	}

	newEditor := NewAdminGroupEditorView(nil, 0, nil, &groups)
	newBody := templatetest.Render(t, AdminGroups(listView, newEditor))
	if !strings.Contains(newBody, `hx-post="/admin/groepen"`) || !strings.Contains(newBody, "Groep aanmaken") {
		t.Fatalf("expected create form in new group editor")
	}
	if strings.Contains(newBody, `id="group-members"`) {
		t.Fatalf("did not expect members section in new group editor")
	}
}

func TestPublicGroupListRendersDisputen(t *testing.T) {
	start := time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)
	groups := []store.Group{
		{ID: 10, Name: "Dispuut der Oude Wijzen", GroupType: "dispuut", StartDate: start},
	}
	body := templatetest.Render(t, Groups(&groups))
	for _, want := range []string{"Disputen", "Dispuut der Oude Wijzen", `/webalmanak/groep/10`} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in public group list, got %s", want, body)
		}
	}
}

func TestAdminGroupEditorRendersDebtorNumberField(t *testing.T) {
	start := time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)
	debtor := uint(601)
	group := store.Group{
		ID:           5,
		Name:         "Activiteitencommissie",
		Prefix:       "Com",
		GroupType:    "commissie",
		StartDate:    start,
		DebtorNumber: &debtor,
	}
	groups := []store.Group{group}
	editorView := NewAdminGroupEditorView(&group, 0, nil, &groups)
	body := templatetest.Render(t, AdminGroups(NewAdminGroupListView(&groups, nil, "", ""), editorView))
	for _, want := range []string{
		`name="debtor_number"`,
		`id="group-debtor-number"`,
		`value="601"`,
		`type="number"`,
		`min="1"`,
		`step="1"`,
		`inputmode="numeric"`,
		"Debiteurnummer",
		"Vul het debiteurnummer uit de kassa in. Laat leeg om de koppeling te verwijderen.",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in admin group editor, got %s", want, body)
		}
	}

	group.DebtorNumber = nil
	groups[0].DebtorNumber = nil
	editorView = NewAdminGroupEditorView(&group, 0, nil, &groups)
	emptyBody := templatetest.Render(t, AdminGroups(NewAdminGroupListView(&groups, nil, "", ""), editorView))
	if !strings.Contains(emptyBody, `name="debtor_number"`) || strings.Contains(emptyBody, `value="601"`) {
		t.Fatalf("expected empty debtor number input when no debtor is linked")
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
	users := []store.User{{ID: 8, FirstName: "Daan", LastName: "Visser", Username: "daan.visser", Email: "daan@sjb.local", Image: "/static/uploads/user/daan.jpg"}}
	body := templatetest.Render(t, AdminGroupUserResults(users, 5, "daan"))
	for _, want := range []string{"Daan Visser", "Toevoegen", `hx-post="/admin/groepen/5/leden"`, "daan.visser", "size-8", "/static/uploads/user/daan.jpg"} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in user search results, got %s", want, body)
		}
	}
	empty := templatetest.Render(t, AdminGroupUserResults(nil, 5, ""))
	if !strings.Contains(empty, "Typ om een lid te zoeken.") {
		t.Fatalf("expected empty search hint")
	}

	group := &store.Group{ID: 5, Name: "Activiteitencommissie", Prefix: "Com", GroupType: "commissie", StartDate: time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)}
	members := []store.GroupUser{{
		GroupID:  5,
		UserID:   7,
		Status:   "lid",
		Title:    "Voorzitter",
		Function: "voorzitter",
		User:     store.User{ID: 7, FirstName: "Emma", LastName: "Smit", Username: "emma.smit", Image: "/static/uploads/user/emma.jpg"},
	}}
	editBody := templatetest.Render(t, GroupEdit(group, members))
	for _, want := range []string{
		"Groep bewerken",
		"Groepgegevens",
		"Commissies · Com Activiteitencommissie",
		"Leden en rollen",
		"Terug naar groep",
		`hx-patch="/webalmanak/groep/5/edit"`,
		`id="group-edit-error"`,
		`name="image"`,
		`name="email"`,
		`name="website"`,
		`name="description"`,
		"Wijzigingen opslaan",
		`id="group-members"`,
		`hx-get="/webalmanak/groep/5/leden/zoeken"`,
		`hx-patch="/webalmanak/groep/5/leden"`,
		`hx-delete="/webalmanak/groep/5/leden/7"`,
		`id="group-members-form"`,
		`form="group-members-form"`,
		"Leden opslaan",
		`name="user_id" value="7"`,
		`name="status_7"`,
		`name="function_7"`,
		`name="title_7"`,
		"Emma Smit",
		"size-8",
		"/static/uploads/user/emma.jpg",
	} {
		if !strings.Contains(editBody, want) {
			t.Fatalf("expected %q in group edit page", want)
		}
	}
	if strings.Contains(editBody, ">Opslaan</button>") {
		t.Fatalf("did not expect per-member save buttons in chair edit page")
	}
	publicResults := templatetest.Render(t, GroupMemberUserResults(users, "/webalmanak/groep/5", "daan"))
	for _, want := range []string{"Daan Visser", "Toevoegen", `hx-post="/webalmanak/groep/5/leden"`, "size-8", "/static/uploads/user/daan.jpg"} {
		if !strings.Contains(publicResults, want) {
			t.Fatalf("expected %q in public user search results, got %s", want, publicResults)
		}
	}
	for _, forbidden := range []string{`name="name"`, `name="prefix"`, `name="start_date"`, `name="end_date"`, `name="debtor_number"`, `select name="group_type"`, `select name="parent_id"`} {
		if strings.Contains(editBody, forbidden) {
			t.Fatalf("expected chair group edit to hide %q", forbidden)
		}
	}
}

func TestGroupMemberRoleLabel(t *testing.T) {
	cases := []struct {
		member store.GroupUser
		want   string
	}{
		{store.GroupUser{Function: "voorzitter"}, "voorzitter"},
		{store.GroupUser{Function: "voorzitter", Title: "Voorzitter"}, "voorzitter, Voorzitter"},
		{store.GroupUser{Title: "Commissaris"}, "Commissaris"},
		{store.GroupUser{Status: "oud_lid"}, "oudlid"},
		{store.GroupUser{Status: "oud_lid", Function: "voorzitter", Title: "Voorzitter"}, "voorzitter, Voorzitter, oudlid"},
		{store.GroupUser{Status: "meeloper"}, "meeloper"},
		{store.GroupUser{}, ""},
	}
	for _, tc := range cases {
		if got := groupMemberRoleLabel(tc.member); got != tc.want {
			t.Fatalf("groupMemberRoleLabel(%+v) = %q, want %q", tc.member, got, tc.want)
		}
	}
}

func TestUserProfileMarksOldMembersAndMeelopers(t *testing.T) {
	user := &store.User{ID: 7, FirstName: "Emma", LastName: "Smit", Username: "emma.smit"}
	groups := []store.GroupUser{
		{GroupID: 1, UserID: 7, Status: "lid", Function: "voorzitter", Title: "Voorzitter", Group: store.Group{ID: 1, Name: "Actieve Commissie", GroupType: "commissie"}},
		{GroupID: 2, UserID: 7, Status: "oud_lid", Function: "voorzitter", Title: "Voorzitter", Group: store.Group{ID: 2, Name: "Oude Commissie", GroupType: "commissie"}},
		{GroupID: 3, UserID: 7, Status: "meeloper", Group: store.Group{ID: 3, Name: "Meeloopcommissie", GroupType: "commissie"}},
	}

	body := templatetest.Render(t, User(user, &groups))
	for _, want := range []string{
		`class="ml-10 link" href="/webalmanak/groep/1"`,
		`class="ml-10 text-red-800 hover:text-red-900 hover:underline" href="/webalmanak/groep/2"`,
		`class="ml-10 text-red-400 hover:text-red-500 hover:underline" href="/webalmanak/groep/3"`,
		"<p>voorzitter, Voorzitter, oudlid</p>",
		"<p>meeloper</p>",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in user profile, got %s", want, body)
		}
	}
}

func TestPublicGroupPageShowsFunctionBadges(t *testing.T) {
	group := &store.Group{ID: 5, Name: "Activiteitencommissie", GroupType: "commissie", StartDate: time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)}
	members := []store.GroupUser{
		{GroupID: 5, UserID: 7, Status: "lid", Function: "voorzitter", User: store.User{ID: 7, FirstName: "Emma", LastName: "Smit", Image: "/static/uploads/user/emma.jpg"}},
		{GroupID: 5, UserID: 8, Status: "lid", Function: "secretaris", User: store.User{ID: 8, FirstName: "Daan", LastName: "Visser", Image: "/static/uploads/user/daan.jpg"}},
		{GroupID: 5, UserID: 9, Status: "lid", Function: "penningmeester", User: store.User{ID: 9, FirstName: "Lotte", LastName: "de Vries", Image: "/static/uploads/user/lotte.jpg"}},
		{GroupID: 5, UserID: 10, Status: "lid", Title: "", User: store.User{ID: 10, FirstName: "Sanne", LastName: "Bakker", Image: "/static/uploads/user/sanne.jpg"}},
	}

	body := templatetest.Render(t, Group(group, &members, false))
	for _, want := range []string{
		"icon-[material-symbols-light--gavel]",
		`title="Voorzitter"`,
		"icon-[material-symbols-light--edit-rounded]",
		`title="Secretaris"`,
		"icon-[material-symbols-light--euro-rounded]",
		`title="Penningmeester"`,
		"absolute bottom-0.5 right-0.5",
		"rounded-full border-2 border-white bg-red-600",
		"Emma Smit",
		"Daan Visser",
		"Lotte de Vries",
		"Sanne Bakker",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in public group page, got %s", want, body)
		}
	}
	for _, unwanted := range []string{"<div>Lid</div>", "<div>Oud-lid</div>", "<div>Meeloper</div>"} {
		if strings.Contains(body, unwanted) {
			t.Fatalf("did not expect default status label %q as personal title", unwanted)
		}
	}
}

func TestGroupMemberSectionsRenderTintsAndBulkSave(t *testing.T) {
	group := &store.Group{ID: 5, Name: "Activiteitencommissie", GroupType: "commissie", StartDate: time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)}
	members := []store.GroupUser{
		{GroupID: 5, UserID: 7, Status: "lid", Title: "Voorzitter", Function: "voorzitter", User: store.User{ID: 7, FirstName: "Emma", LastName: "Smit", Username: "emma.smit", Image: "/static/uploads/user/emma.jpg"}},
		{GroupID: 5, UserID: 8, Status: "meeloper", Title: "Meeloper", User: store.User{ID: 8, FirstName: "Daan", LastName: "Visser", Username: "daan.visser", Image: "/static/uploads/user/daan.jpg"}},
		{GroupID: 5, UserID: 9, Status: "oud_lid", Title: "Oud-lid", User: store.User{ID: 9, FirstName: "Lotte", LastName: "de Vries", Username: "lotte", Image: "/static/uploads/user/lotte.jpg"}},
	}

	adminBody := templatetest.Render(t, AdminGroupMembers(group, members))
	for _, want := range []string{
		`<h4 class="text-sm font-medium text-neutral-900">Leden</h4>`,
		`<h4 class="text-sm font-medium text-neutral-900">Meelopers</h4>`,
		`<h4 class="text-sm font-medium text-neutral-900">Oud-leden</h4>`,
		"1 meeloper",
		"1 oud-lid",
		`hx-patch="/admin/groepen/5/leden"`,
		"Leden opslaan",
		"size-8 grayscale opacity-75",
		"size-8 brightness-50",
	} {
		if !strings.Contains(adminBody, want) {
			t.Fatalf("expected %q in admin member sections, got %s", want, adminBody)
		}
	}
	if strings.Index(adminBody, ">Leden</h4>") > strings.Index(adminBody, ">Meelopers</h4>") || strings.Index(adminBody, ">Meelopers</h4>") > strings.Index(adminBody, ">Oud-leden</h4>") {
		t.Fatalf("expected sections ordered Leden, Meelopers, Oud-leden")
	}

	publicBody := templatetest.Render(t, Group(group, &members, false))
	for _, want := range []string{
		">Leden</h2>",
		">Meelopers</h2>",
		">Oud-leden</h2>",
		"h-full w-full grayscale opacity-75",
		"h-full w-full brightness-50",
		"Emma Smit",
		"Daan Visser",
		"Lotte de Vries",
	} {
		if !strings.Contains(publicBody, want) {
			t.Fatalf("expected %q in public group sections, got %s", want, publicBody)
		}
	}
	if strings.Index(publicBody, ">Leden</h2>") > strings.Index(publicBody, ">Meelopers</h2>") || strings.Index(publicBody, ">Meelopers</h2>") > strings.Index(publicBody, ">Oud-leden</h2>") {
		t.Fatalf("expected public sections ordered Leden, Meelopers, Oud-leden")
	}
}

func TestAdminGroupEditorHiddenToggleAndListBadge(t *testing.T) {
	start := time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)
	hiddenGroup := store.Group{ID: 5, Name: "Kampkookploeg", GroupType: "werkgroep", Hidden: true, StartDate: start}
	extraGroup := store.Group{ID: 6, Name: "Persoonlijke BEER", GroupType: "extra", Hidden: true, StartDate: start}
	groups := []store.Group{hiddenGroup, extraGroup}
	listView := NewAdminGroupListView(&groups, nil, "", "")

	hiddenBody := templatetest.Render(t, AdminGroups(listView, NewAdminGroupEditorView(&hiddenGroup, 0, nil, &groups)))
	for _, want := range []string{"Kampkookploeg", "Verborgen", `name="hidden"`, `id="group-hidden"`, `value="1"`, "checked"} {
		if !strings.Contains(hiddenBody, want) {
			t.Fatalf("expected %q in admin group editor for hidden group", want)
		}
	}

	extraBody := templatetest.Render(t, AdminGroups(listView, NewAdminGroupEditorView(&extraGroup, 0, nil, &groups)))
	for _, want := range []string{"Extra groepen", "Persoonlijke BEER", "Verborgen", "name=\"hidden\"", "checked"} {
		if !strings.Contains(extraBody, want) {
			t.Fatalf("expected %q in admin group editor for extra group", want)
		}
	}

	newEditor := NewAdminGroupEditorView(nil, 0, nil, &groups)
	newBody := templatetest.Render(t, AdminGroups(listView, newEditor))
	if !strings.Contains(newBody, `name="hidden"`) || strings.Contains(newBody, `id="group-hidden" checked`) {
		t.Fatalf("expected unchecked hidden toggle for a new regular group")
	}
}

func TestAdminGroupEditorRendersHouseAddressAndAmbassadorFields(t *testing.T) {
	start := time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)
	house := store.Group{
		ID:        11,
		Name:      "Fort Fox",
		Prefix:    "Huize",
		GroupType: "huis",
		StartDate: start,
		House: &store.House{
			GroupID:         11,
			AmbassadorHouse: true,
			PostalCode:      "2611 CD",
			Street:          "Oude Delft",
			HouseNumber:     "54",
		},
	}
	groups := []store.Group{house}
	body := templatetest.Render(t, AdminGroups(NewAdminGroupListView(&groups, nil, "", ""), NewAdminGroupEditorView(&house, 0, nil, &groups)))
	for _, want := range []string{
		`name="street"`, `id="group-street"`, `value="Oude Delft"`,
		`name="postal_code"`, `id="group-postal-code"`, `value="2611 CD"`,
		`name="house_number"`, `id="group-house-number"`, `value="54"`,
		`name="ambassador_house"`, `id="group-ambassador-house"`, "Ambassadeurshuis",
		"Adres van het huis",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in admin house editor, got %s", want, body)
		}
	}
	if strings.Contains(body, `data-group-address-field style="display: none"`) {
		t.Fatalf("address fields should be visible for a house group")
	}

	nonHouse := store.Group{ID: 5, Name: "Activiteitencommissie", Prefix: "Com", GroupType: "commissie", StartDate: start}
	groups = append(groups, nonHouse)
	nonHouseBody := templatetest.Render(t, AdminGroups(NewAdminGroupListView(&groups, nil, "", ""), NewAdminGroupEditorView(&nonHouse, 0, nil, &groups)))
	if !strings.Contains(nonHouseBody, "data-group-address-field") || !strings.Contains(nonHouseBody, "display: none") {
		t.Fatalf("address fields should be hidden for a non-house group, got %s", nonHouseBody)
	}
}

func TestGroupEditAndGroupProfileRenderHouseAddress(t *testing.T) {
	start := time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)
	house := &store.Group{
		ID:          11,
		Name:        "Fort Fox",
		Prefix:      "Huize",
		GroupType:   "huis",
		StartDate:   start,
		Description: "Ambassadeurshuis",
		House: &store.House{
			GroupID:         11,
			AmbassadorHouse: true,
			PostalCode:      "2611 CD",
			Street:          "Oude Delft",
			HouseNumber:     "54",
		},
	}
	editBody := templatetest.Render(t, GroupEdit(house, nil))
	for _, want := range []string{"Adres van het huis", "Ambassadeurshuis", `name="postal_code"`, `value="2611 CD"`, `name="street"`, `value="Oude Delft"`, `name="house_number"`, `value="54"`} {
		if !strings.Contains(editBody, want) {
			t.Fatalf("expected %q in house group edit page, got %s", want, editBody)
		}
	}

	profileBody := templatetest.Render(t, Group(house, nil, false))
	for _, want := range []string{"Oude Delft 54, 2611 CD", "https://www.openstreetmap.org/search?query=Oude+Delft+54%2C+2611+CD", "Ambassadeurshuis"} {
		if !strings.Contains(profileBody, want) {
			t.Fatalf("expected %q in house group profile, got %s", want, profileBody)
		}
	}

	commission := &store.Group{ID: 5, Name: "Activiteitencommissie", Prefix: "Com", GroupType: "commissie", StartDate: start}
	commissionEdit := templatetest.Render(t, GroupEdit(commission, nil))
	if strings.Contains(commissionEdit, `name="postal_code"`) {
		t.Fatalf("non-house group edit should not render house address fields")
	}
}

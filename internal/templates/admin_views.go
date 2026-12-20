package templates

import (
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"sjb_site/internal/store"

	"github.com/a-h/templ"
)

type AdminPostListView struct {
	Posts      []store.Post
	Total      int64
	Page       int
	TotalPages int
	Query      string
	DateMode   string
	Date       string
	Sort       string
}

func (v AdminPostListView) HasFilters() bool {
	return v.Query != "" || v.Date != ""
}

type AdminLogFilterOption struct {
	Value string
	Label string
}

type AdminLogView struct {
	Entries       []store.ActivityLog
	Total         int64
	Page          int
	TotalPages    int
	Query         string
	EntityType    string
	EntityOptions []AdminLogFilterOption
}

func (v AdminLogView) HasFilters() bool {
	return v.Query != "" || v.EntityType != ""
}

func (v AdminLogView) EmptyText() string {
	if v.HasFilters() {
		return "Geen activiteiten gevonden voor deze filters."
	}
	return "Nog geen activiteiten vastgelegd."
}

func AdminLogEntityOptions() []AdminLogFilterOption {
	return []AdminLogFilterOption{
		{Value: "post", Label: "Posts"},
		{Value: "comment", Label: "Reacties"},
		{Value: "user", Label: "Leden"},
		{Value: "poll", Label: "Polls"},
		{Value: "promo", Label: "Prikbord"},
		{Value: "group", Label: "Groepen"},
		{Value: "menu", Label: "Eettafel"},
		{Value: "sjaarsch", Label: "Sjaarsch van de dag"},
		{Value: "form", Label: "Formulieren"},
		{Value: "role", Label: "Rollen"},
	}
}

func adminPostsPageQuery(v AdminPostListView, page int) string {
	values := url.Values{}
	if v.Query != "" {
		values.Set("q", v.Query)
	}
	if v.Date != "" {
		values.Set("date", v.Date)
		values.Set("date_mode", v.DateMode)
	}
	if v.Sort == "oldest" {
		values.Set("sort", "oldest")
	}
	if page > 1 {
		values.Set("page", strconv.Itoa(page))
	}
	return values.Encode()
}

func adminPostsPageURL(v AdminPostListView, page int) string {
	encoded := adminPostsPageQuery(v, page)
	if encoded == "" {
		return "/admin/posts"
	}
	return "/admin/posts?" + encoded
}

func adminPostActionURL(base string, v AdminPostListView) string {
	encoded := adminPostsPageQuery(v, v.Page)
	if encoded == "" {
		return base
	}
	return base + "?" + encoded
}

func adminLogPageURL(v AdminLogView, page int) string {
	values := url.Values{}
	if v.Query != "" {
		values.Set("q", v.Query)
	}
	if v.EntityType != "" {
		values.Set("type", v.EntityType)
	}
	if page > 1 {
		values.Set("page", strconv.Itoa(page))
	}
	encoded := values.Encode()
	if encoded == "" {
		return "/admin/log"
	}
	return "/admin/log?" + encoded
}

func promoStatusLabel(promo store.Promo, now time.Time) string {
	if now.Before(promo.StartDate) {
		return "Gepland"
	}
	if now.After(promo.EndDate) {
		return "Afgelopen"
	}
	return "Actief"
}

func promoDateRange(promo store.Promo) string {
	return fmt.Sprintf("%s t/m %s", promo.StartDate.Format("02-01-2006"), promo.EndDate.Format("02-01-2006"))
}

func adminPromoStatusRank(promo store.Promo, now time.Time) int {
	switch promoStatusLabel(promo, now) {
	case "Actief":
		return 0
	case "Gepland":
		return 1
	default:
		return 2
	}
}

func adminPromoList(promos *[]store.Promo, now time.Time) []store.Promo {
	if promos == nil {
		return nil
	}
	list := append([]store.Promo(nil), (*promos)...)
	sort.SliceStable(list, func(i, j int) bool {
		ri, rj := adminPromoStatusRank(list[i], now), adminPromoStatusRank(list[j], now)
		if ri != rj {
			return ri < rj
		}
		if !list[i].StartDate.Equal(list[j].StartDate) {
			return list[i].StartDate.After(list[j].StartDate)
		}
		return list[i].ID > list[j].ID
	})
	return list
}

func adminPromoInactiveCount(promos *[]store.Promo, now time.Time) int {
	if promos == nil {
		return 0
	}
	count := 0
	for _, promo := range *promos {
		if now.After(promo.EndDate) {
			count++
		}
	}
	return count
}

func adminEditorScrollJS(editorID string) templ.ComponentScript {
	return templ.JSUnsafeFuncCall(fmt.Sprintf("if (window.innerWidth < 1024) document.getElementById('%s').scrollIntoView({ behavior: 'smooth', block: 'start' })", editorID))
}

const (
	adminFieldInputClass  = "mt-1 block w-full rounded-md bg-white px-3 py-1.5 text-base text-gray-900 outline-1 -outline-offset-1 outline-gray-300 placeholder:text-gray-400 focus:outline-2 focus:-outline-offset-2 focus:outline-red-600 sm:text-sm/6"
	adminFieldSelectClass = "mt-1 block w-full rounded-md bg-white px-3 py-1.5 text-base text-gray-900 outline-1 -outline-offset-1 outline-gray-300 focus:outline-2 focus:-outline-offset-2 focus:outline-red-600 sm:text-sm/6"

	groupMemberInputClass  = "block min-w-0 rounded-md bg-white px-2 py-1 text-xs text-gray-900 outline-1 -outline-offset-1 outline-gray-300 placeholder:text-gray-400 focus:outline-2 focus:-outline-offset-2 focus:outline-red-600"
	groupMemberSelectClass = "block rounded-md bg-white px-2 py-1 text-xs text-gray-900 outline-1 -outline-offset-1 outline-gray-300 focus:outline-2 focus:-outline-offset-2 focus:outline-red-600"
)

type AdminSelectOption struct {
	Value string
	Label string
}

type AdminGroupOption struct {
	ID   uint
	Name string
}

type AdminGroupListItem struct {
	Group      store.Group
	ParentName string
}

type AdminGroupSection struct {
	Type   string
	Label  string
	Groups []AdminGroupListItem
}

type AdminGroupListView struct {
	Sections    []AdminGroupSection
	Total       int
	TotalAll    int
	Query       string
	Type        string
	TypeOptions []AdminSelectOption
}

func (v AdminGroupListView) HasFilters() bool {
	return v.Query != "" || v.Type != ""
}

type AdminGroupEditorView struct {
	Group         *store.Group
	ParentID      uint
	Members       []store.GroupUser
	ParentOptions []AdminGroupOption
}

func AdminGroupTypeOptions() []AdminSelectOption {
	return []AdminSelectOption{
		{Value: "barploeg", Label: "Barploegen"},
		{Value: "bestuur", Label: "Besturen"},
		{Value: "commissie", Label: "Commissies"},
		{Value: "gilde", Label: "Gilden"},
		{Value: "huis", Label: "Huizen"},
		{Value: "jaarclub", Label: "Jaarclubs"},
		{Value: "ondervereniging", Label: "Onderverenigingen"},
		{Value: "overkoepelend", Label: "Overkoepelende groepen"},
		{Value: "werkgroep", Label: "Werkgroepen"},
	}
}

func AdminGroupStatusOptions() []AdminSelectOption {
	return []AdminSelectOption{
		{Value: "lid", Label: "Lid"},
		{Value: "oud_lid", Label: "Oud-lid"},
		{Value: "meeloper", Label: "Meeloper"},
	}
}

func AdminGroupFunctionOptions() []AdminSelectOption {
	return []AdminSelectOption{
		{Value: "", Label: "Geen rol"},
		{Value: "voorzitter", Label: "Voorzitter"},
		{Value: "secretaris", Label: "Secretaris"},
		{Value: "penningmeester", Label: "Penningmeester"},
	}
}

type GroupMemberSection struct {
	Status  string
	Label   string
	Members []store.GroupUser
}

func groupMemberStatus(member store.GroupUser) string {
	switch member.Status {
	case "meeloper", "oud_lid":
		return member.Status
	default:
		return "lid"
	}
}

func groupMemberSections(members []store.GroupUser) []GroupMemberSection {
	definitions := []struct {
		Status string
		Label  string
	}{
		{Status: "lid", Label: "Leden"},
		{Status: "meeloper", Label: "Meelopers"},
		{Status: "oud_lid", Label: "Oud-leden"},
	}

	sections := make([]GroupMemberSection, 0, len(definitions))
	for _, definition := range definitions {
		section := GroupMemberSection{Status: definition.Status, Label: definition.Label}
		for _, member := range members {
			if groupMemberStatus(member) == definition.Status {
				section.Members = append(section.Members, member)
			}
		}
		if len(section.Members) > 0 {
			sections = append(sections, section)
		}
	}
	return sections
}

func groupMemberSectionCountLabel(status string, count int) string {
	switch status {
	case "meeloper":
		if count == 1 {
			return "1 meeloper"
		}
		return fmt.Sprintf("%d meelopers", count)
	case "oud_lid":
		if count == 1 {
			return "1 oud-lid"
		}
		return fmt.Sprintf("%d oud-leden", count)
	default:
		return memberCountLabel(count)
	}
}

func groupMemberAvatarClass(status string, baseClass string) string {
	switch status {
	case "meeloper":
		return baseClass + " grayscale opacity-75"
	case "oud_lid":
		return baseClass + " brightness-50"
	default:
		return baseClass
	}
}

func AdminGroupTypeIsValid(groupType string) bool {
	for _, option := range AdminGroupTypeOptions() {
		if option.Value == groupType {
			return true
		}
	}
	return false
}

func adminGroupTypeLabel(groupType string) string {
	for _, option := range AdminGroupTypeOptions() {
		if option.Value == groupType {
			return option.Label
		}
	}
	return groupType
}

func adminGroupStatusLabel(status string) string {
	for _, option := range AdminGroupStatusOptions() {
		if option.Value == status {
			return option.Label
		}
	}
	return status
}

func adminGroupParentOptions(groups *[]store.Group, excludeID uint) []AdminGroupOption {
	options := []AdminGroupOption{}
	if groups == nil {
		return options
	}
	for _, group := range *groups {
		if group.GroupType != "overkoepelend" || group.ID == excludeID {
			continue
		}
		options = append(options, AdminGroupOption{ID: group.ID, Name: group.Name})
	}
	sort.Slice(options, func(i, j int) bool {
		if strings.EqualFold(options[i].Name, options[j].Name) {
			return options[i].ID < options[j].ID
		}
		return strings.ToLower(options[i].Name) < strings.ToLower(options[j].Name)
	})
	return options
}

func NewAdminGroupEditorView(group *store.Group, parentID uint, members *[]store.GroupUser, groups *[]store.Group) AdminGroupEditorView {
	memberList := []store.GroupUser{}
	if members != nil {
		memberList = append(memberList, (*members)...)
	}
	excludeID := uint(0)
	if group != nil {
		excludeID = group.ID
	}
	return AdminGroupEditorView{
		Group:         group,
		ParentID:      parentID,
		Members:       memberList,
		ParentOptions: adminGroupParentOptions(groups, excludeID),
	}
}

func NewAdminGroupListView(groups *[]store.Group, parentGroups *[]store.ParentGroup, query string, typeFilter string) AdminGroupListView {
	query = strings.TrimSpace(query)
	typeFilter = strings.TrimSpace(typeFilter)
	if !AdminGroupTypeIsValid(typeFilter) {
		typeFilter = ""
	}

	groupNames := make(map[uint]string)
	totalAll := 0
	if groups != nil {
		totalAll = len(*groups)
		for _, group := range *groups {
			groupNames[group.ID] = group.Name
		}
	}

	parentNames := make(map[uint]string)
	if parentGroups != nil {
		for _, link := range *parentGroups {
			if name, ok := groupNames[link.ParentID]; ok {
				parentNames[link.ChildID] = name
			}
		}
	}

	queryLower := strings.ToLower(query)
	typeOptions := AdminGroupTypeOptions()

	sections := make([]AdminGroupSection, 0, len(typeOptions))
	total := 0
	for _, option := range typeOptions {
		if typeFilter != "" && option.Value != typeFilter {
			continue
		}
		section := AdminGroupSection{Type: option.Value, Label: option.Label, Groups: []AdminGroupListItem{}}
		if groups != nil {
			for _, group := range *groups {
				if group.GroupType != option.Value {
					continue
				}
				if queryLower != "" && !strings.Contains(strings.ToLower(group.Name), queryLower) {
					continue
				}
				section.Groups = append(section.Groups, AdminGroupListItem{
					Group:      group,
					ParentName: parentNames[group.ID],
				})
			}
		}
		if len(section.Groups) == 0 && typeFilter == "" {
			continue
		}
		total += len(section.Groups)
		sections = append(sections, section)
	}

	return AdminGroupListView{
		Sections:    sections,
		Total:       total,
		TotalAll:    totalAll,
		Query:       query,
		Type:        typeFilter,
		TypeOptions: typeOptions,
	}
}

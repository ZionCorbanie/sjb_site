package webalmanak

import (
	"fmt"
	"sort"
	"strings"

	"sjb_site/internal/store"
)

func cohortYearLabel(year int) string {
	if year <= 1 {
		return "Onbekend"
	}
	return fmt.Sprintf("%d", year)
}

func memberCountLabel(count int) string {
	if count == 1 {
		return "1 lid"
	}
	return fmt.Sprintf("%d leden", count)
}

func searchResultCountLabel(count int) string {
	if count == 1 {
		return "1 lid gevonden"
	}
	return fmt.Sprintf("%d leden gevonden", count)
}

func directoryEntryCount(entries *[]store.DirectoryEntry) int {
	if entries == nil {
		return 0
	}
	return len(*entries)
}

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
		{Value: "dispuut", Label: "Disputen"},
		{Value: "extra", Label: "Extra groepen"},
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

func groupFunctionBadge(function string) (string, string) {
	switch function {
	case "voorzitter":
		return "icon-[material-symbols-light--gavel]", "Voorzitter"
	case "secretaris":
		return "icon-[material-symbols-light--edit-rounded]", "Secretaris"
	case "penningmeester":
		return "icon-[material-symbols-light--euro-rounded]", "Penningmeester"
	default:
		return "", ""
	}
}

func groupMemberRoleLabel(member store.GroupUser) string {
	parts := make([]string, 0, 3)
	if function := strings.TrimSpace(member.Function); function != "" {
		parts = append(parts, function)
	}
	if title := strings.TrimSpace(member.Title); title != "" {
		parts = append(parts, title)
	}
	switch groupMemberStatus(member) {
	case "oud_lid":
		parts = append(parts, "oudlid")
	case "meeloper":
		parts = append(parts, "meeloper")
	}
	return strings.Join(parts, ", ")
}

func groupMemberProfileLinkClass(status string) string {
	switch status {
	case "oud_lid":
		return "text-red-800 hover:text-red-900 hover:underline"
	case "meeloper":
		return "text-red-400 hover:text-red-500 hover:underline"
	default:
		return "link"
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

func GroupTypeLabel(groupType string) string {
	for _, option := range AdminGroupTypeOptions() {
		if option.Value == groupType {
			return option.Label
		}
	}
	return groupType
}

// profileGroupTypeOrder is the display order of group types on a member's
// Webalmanak profile.
var profileGroupTypeOrder = []string{
	"jaarclub",
	"gilde",
	"bestuur",
	"commissie",
	"huis",
	"barploeg",
	"ondervereniging",
	"werkgroep",
	"dispuut",
	"overkoepelend",
	"extra",
}

var groupTypeRanks = func() map[string]int {
	ranks := make(map[string]int, len(profileGroupTypeOrder))
	for index, groupType := range profileGroupTypeOrder {
		ranks[groupType] = index
	}
	return ranks
}()

// groupMembersByType returns memberships ordered by group type and then group
// name so the member profile renders one heading per type.
func groupMembersByType(groups *[]store.GroupUser) []store.GroupUser {
	if groups == nil || len(*groups) == 0 {
		return nil
	}
	ordered := append([]store.GroupUser(nil), (*groups)...)
	sort.SliceStable(ordered, func(i, j int) bool {
		left, right := ordered[i].Group, ordered[j].Group
		leftRank, leftKnown := groupTypeRanks[left.GroupType]
		rightRank, rightKnown := groupTypeRanks[right.GroupType]
		if leftKnown != rightKnown {
			return leftKnown
		}
		if leftKnown && leftRank != rightRank {
			return leftRank < rightRank
		}
		if !leftKnown && !rightKnown && left.GroupType != right.GroupType {
			return left.GroupType < right.GroupType
		}
		leftName := strings.ToLower(strings.TrimSpace(left.Name))
		rightName := strings.ToLower(strings.TrimSpace(right.Name))
		if leftName != rightName {
			return leftName < rightName
		}
		return left.ID < right.ID
	})
	return ordered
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

func compactGroupNames(groups []store.Group) string {
	names := make([]string, 0, len(groups))
	for _, group := range groups {
		if name := strings.TrimSpace(group.Name); name != "" {
			names = append(names, name)
		}
	}
	return strings.Join(names, ", ")
}

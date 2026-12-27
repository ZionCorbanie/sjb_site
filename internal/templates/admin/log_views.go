package admin

import (
	"net/url"
	"strconv"

	"sjb_site/internal/store"
)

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
		{Value: "agenda", Label: "Agenda"},
		{Value: "sjaarsch", Label: "Sjaarsch van de dag"},
		{Value: "form", Label: "Formulieren"},
		{Value: "role", Label: "Rollen"},
		{Value: "media", Label: "Media"},
	}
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

package handlers

import (
	"net/http"
	"sjb_site/internal/middleware"
	"sjb_site/internal/store"
	"sjb_site/internal/templates"
	"sjb_site/internal/templates/components"

	"github.com/a-h/templ"
	"github.com/go-chi/chi/v5"
)

type GroupHandler struct {
	GroupStore     store.GroupStore
	GroupUserStore store.GroupUserStore
}

type GroupHandlerParams struct {
	GroupStore     store.GroupStore
	GroupUserStore store.GroupUserStore
}

func NewGroupHandler(params GroupHandlerParams) *GroupHandler {
	return &GroupHandler{
		GroupStore:     params.GroupStore,
		GroupUserStore: params.GroupUserStore,
	}
}

func (h *GroupHandler) Show(w http.ResponseWriter, r *http.Request) {
	groupID := chi.URLParam(r, "groupId")
	group, err := h.GroupStore.GetGroup(groupID)
	if err != nil {
		RenderStatusCardPage(w, r, http.StatusNotFound, "Not Found", templates.NotFound())
		return
	}

	users, err := h.GroupUserStore.GetGroupUserByGroup(groupID)
	if err != nil {
		RenderStatusCardPage(w, r, http.StatusNotFound, "Not Found", templates.NotFound())
		return
	}

	user := middleware.GetUser(r.Context())
	isVoorzitter := false
	if users != nil && user != nil {
		for _, u := range *users {
			if u.UserID == user.ID {
				isVoorzitter = true
				break
			}
		}
	}

	groups, title, err := h.GroupStore.GetSimilarGroups(group)
	var s templ.Component
	if err != nil || groups == nil || len(*groups) == 0 {
		s = templates.DefaultSidebar()
	} else {
		s = templates.SidebarGroup(groups, title)
	}

	c := templates.Group(group, users, isVoorzitter)
	RenderTemplate(w, r, templates.BannerLayout(
		components.Sidebar(components.Card(c), components.Card(s)),
		group.Image,
		group.Name,
	))
}

func (h *GroupHandler) List(w http.ResponseWriter, r *http.Request) {
	groupType := chi.URLParam(r, "groupType")

	groups, err := h.GroupStore.GetGroupsByType(groupType)
	if err != nil {
		RenderStatusCardPage(w, r, http.StatusNotFound, "Not Found", templates.NotFound())
		return
	}

	RenderCardPage(w, r, "Sint Jansbrug", templates.Groups(groups))
}

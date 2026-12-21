package admin

import (
	"net/http"
	"strconv"
	"strings"

	"sjb_site/internal/handlers"
	"sjb_site/internal/store"
	admintemplates "sjb_site/internal/templates/admin"
)

const adminLogPerPage = 20

type ActivityHandler struct {
	activityStore store.ActivityStore
}

type ActivityHandlerParams struct {
	ActivityStore store.ActivityStore
}

func NewActivityHandler(params ActivityHandlerParams) *ActivityHandler {
	return &ActivityHandler{
		activityStore: params.ActivityStore,
	}
}

func (h *ActivityHandler) List(w http.ResponseWriter, r *http.Request) {
	view, err := h.buildLogView(r)
	if err != nil {
		http.Error(w, "Error getting activity log", http.StatusInternalServerError)
		return
	}

	if handlers.IsHTMX(r) {
		handlers.RenderTemplate(w, r, admintemplates.AdminLogResults(view))
		return
	}

	handlers.RenderCardPage(w, r, "Sint Jansbrug - Activiteitenlog", admintemplates.AdminLog(view))
}

func validActivityEntity(entityType string) bool {
	if entityType == "" {
		return true
	}
	for _, option := range admintemplates.AdminLogEntityOptions() {
		if option.Value == entityType {
			return true
		}
	}
	return false
}

func (h *ActivityHandler) buildLogView(r *http.Request) (admintemplates.AdminLogView, error) {
	values := r.URL.Query()
	search := strings.TrimSpace(values.Get("q"))
	entityType := strings.TrimSpace(values.Get("type"))
	if !validActivityEntity(entityType) {
		entityType = ""
	}

	page, err := strconv.Atoi(values.Get("page"))
	if err != nil || page < 1 {
		page = 1
	}

	perPage := adminLogPerPage
	filter := store.ActivityFilter{
		Search:     search,
		EntityType: entityType,
		Page:       page - 1,
		PerPage:    perPage,
	}

	entries, total, err := h.activityStore.GetActivities(filter)
	if err != nil {
		return admintemplates.AdminLogView{}, err
	}

	totalPages := int((total + int64(perPage) - 1) / int64(perPage))
	if totalPages > 0 && page > totalPages {
		page = totalPages
		filter.Page = page - 1
		entries, total, err = h.activityStore.GetActivities(filter)
		if err != nil {
			return admintemplates.AdminLogView{}, err
		}
	}

	return admintemplates.AdminLogView{
		Entries:       *entries,
		Total:         total,
		Page:          page,
		TotalPages:    totalPages,
		Query:         search,
		EntityType:    entityType,
		EntityOptions: admintemplates.AdminLogEntityOptions(),
	}, nil
}

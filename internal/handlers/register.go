package handlers

import (
	"net/http"
	"sjb_site/internal/store"
	"sjb_site/internal/templates"
)

type RegisterHandler struct {
	userStore store.UserStore
}

type RegisterHandlerParams struct {
	UserStore store.UserStore
}

func NewRegisterHandler(params RegisterHandlerParams) *RegisterHandler {
	return &RegisterHandler{
		userStore: params.UserStore,
	}
}

func (h *RegisterHandler) Show(w http.ResponseWriter, r *http.Request) {
	RenderPage(w, r, "Sint Jansbrug", templates.RegisterPage())
}

// TODO: deze functie mag op de uiteindelijke site niet bestaan
func (h *RegisterHandler) Register(w http.ResponseWriter, r *http.Request) {
	username := r.FormValue("username")
	password := r.FormValue("password")

	err := h.userStore.CreateUser(username, password)
	if err != nil {
		RenderStatusTemplate(w, r, http.StatusBadRequest, templates.RegisterError())
		return
	}

	RenderTemplate(w, r, templates.RegisterSuccess())
}

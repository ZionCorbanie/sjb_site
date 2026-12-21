package auth

import (
	"net/http"

	"sjb_site/internal/handlers"
	"sjb_site/internal/store"
	authtemplates "sjb_site/internal/templates/auth"
)

// RegisterHandler handles account creation. It is only mounted in development;
// the final site does not expose public registration.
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
	handlers.RenderPage(w, r, "Sint Jansbrug", authtemplates.RegisterPage())
}

func (h *RegisterHandler) Register(w http.ResponseWriter, r *http.Request) {
	username := r.FormValue("username")
	password := r.FormValue("password")

	err := h.userStore.CreateUser(username, password)
	if err != nil {
		handlers.RenderStatusTemplate(w, r, http.StatusBadRequest, authtemplates.RegisterError())
		return
	}

	handlers.RenderTemplate(w, r, authtemplates.RegisterSuccess())
}

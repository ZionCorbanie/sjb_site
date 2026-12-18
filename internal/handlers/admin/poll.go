package admin

import (
	"net/http"
	"sjb_site/internal/handlers"
	"sjb_site/internal/store"
	"sjb_site/internal/store/dbstore"
	"sjb_site/internal/templates"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
)

type PollHandler struct {
	store *dbstore.PollStore
}

type PollHandlerParams struct {
	PollStore *dbstore.PollStore
}

func NewPollHandler(params PollHandlerParams) *PollHandler {
	return &PollHandler{
		store: params.PollStore,
	}
}

func pollOptionsFromForm(r *http.Request) []store.PollOption {
	values := r.Form["option"]
	options := make([]store.PollOption, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		options = append(options, store.PollOption{Option: value})
	}
	return options
}

func (h *PollHandler) New(w http.ResponseWriter, r *http.Request) {
	polls, err := h.store.GetPolls()
	if err != nil {
		http.Error(w, "Error getting polls", http.StatusInternalServerError)
		return
	}

	handlers.RenderCardPage(w, r, "Poll maken", templates.Polls(polls))
}

func (h *PollHandler) Create(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Invalid form", http.StatusBadRequest)
		return
	}

	title := strings.TrimSpace(r.Form.Get("title"))
	options := pollOptionsFromForm(r)
	if title == "" || len(options) == 0 {
		http.Error(w, "Titel en minimaal één antwoord zijn verplicht", http.StatusBadRequest)
		return
	}

	poll := &store.Poll{
		Title:   title,
		Options: options,
	}

	if err := h.store.CreatePoll(poll); err != nil {
		http.Error(w, "Error creating poll", http.StatusInternalServerError)
		return
	}

	polls, err := h.store.GetPolls()
	if err != nil {
		http.Error(w, "Error getting polls", http.StatusInternalServerError)
		return
	}

	handlers.SendPopup(w, "Poll aangemaakt")
	handlers.RenderTemplate(w, r, templates.Polls(polls))
}

func (h *PollHandler) Edit(w http.ResponseWriter, r *http.Request) {
	pollID := chi.URLParam(r, "pollId")
	poll, err := h.store.GetPoll(pollID)
	if err != nil {
		http.Error(w, "Poll not found", http.StatusNotFound)
		return
	}

	handlers.RenderTemplate(w, r, templates.PollForm(poll))
}

func (h *PollHandler) Put(w http.ResponseWriter, r *http.Request) {
	pollID, err := strconv.ParseUint(chi.URLParam(r, "pollId"), 10, 64)
	if err != nil {
		http.Error(w, "Invalid poll id", http.StatusBadRequest)
		return
	}

	if err := r.ParseForm(); err != nil {
		http.Error(w, "Invalid form", http.StatusBadRequest)
		return
	}

	title := strings.TrimSpace(r.Form.Get("title"))
	options := pollOptionsFromForm(r)
	if title == "" || len(options) == 0 {
		http.Error(w, "Titel en minimaal één antwoord zijn verplicht", http.StatusBadRequest)
		return
	}

	for i := range options {
		options[i].PollID = uint(pollID)
	}

	poll := store.Poll{
		ID:      uint(pollID),
		Title:   title,
		Options: options,
	}

	if err := h.store.PutPoll(poll); err != nil {
		http.Error(w, "Error updating poll", http.StatusInternalServerError)
		return
	}

	polls, err := h.store.GetPolls()
	if err != nil {
		http.Error(w, "Error getting polls", http.StatusInternalServerError)
		return
	}

	handlers.SendPopup(w, "Poll aangepast")
	handlers.RenderTemplate(w, r, templates.Polls(polls))
}

func (h *PollHandler) Delete(w http.ResponseWriter, r *http.Request) {
	pollID := chi.URLParam(r, "pollId")

	if err := h.store.DeletePoll(pollID); err != nil {
		http.Error(w, "Error deleting poll", http.StatusInternalServerError)
		return
	}

	polls, err := h.store.GetPolls()
	if err != nil {
		http.Error(w, "Error getting polls", http.StatusInternalServerError)
		return
	}

	handlers.SendPopup(w, "Poll verwijderd")
	handlers.RenderTemplate(w, r, templates.Polls(polls))
}

func (h *PollHandler) Activate(w http.ResponseWriter, r *http.Request) {
	pollID := chi.URLParam(r, "pollId")

	if err := h.store.Activate(pollID); err != nil {
		http.Error(w, "Error making poll active", http.StatusInternalServerError)
		return
	}

	polls, err := h.store.GetPolls()
	if err != nil {
		http.Error(w, "Error getting polls", http.StatusInternalServerError)
		return
	}

	handlers.RenderTemplate(w, r, templates.Polls(polls))
}

package content

import (
	"errors"
	"net/http"
	"strconv"

	"sjb_site/internal/handlers"
	"sjb_site/internal/middleware"
	"sjb_site/internal/store"
	"sjb_site/internal/store/dbstore"
	polltemplates "sjb_site/internal/templates/poll"

	"github.com/go-chi/chi/v5"
	"gorm.io/gorm"
)

type PollHandler struct {
	pollStore *dbstore.PollStore
}

type PollHandlerParams struct {
	PollStore *dbstore.PollStore
}

func NewPollHandler(params PollHandlerParams) *PollHandler {
	return &PollHandler{
		pollStore: params.PollStore,
	}
}

func totalVotes(poll *store.Poll) int {
	total := 0
	for _, option := range poll.Options {
		total += option.VoteCount
	}
	return total
}

func (h *PollHandler) renderPoll(w http.ResponseWriter, r *http.Request, poll *store.Poll, voted bool) {
	handlers.RenderTemplate(w, r, polltemplates.Poll(poll, voted, totalVotes(poll)))
}

func (h *PollHandler) renderPollByID(w http.ResponseWriter, r *http.Request, pollID uint, user *store.User) {
	var userID uint
	if user != nil {
		userID = user.ID
	}

	poll, voted := h.pollStore.GetPollVotes(pollID, userID)
	if poll == nil || poll.ID == 0 {
		http.Error(w, "Poll not found", http.StatusNotFound)
		return
	}

	h.renderPoll(w, r, poll, voted)
}

func (h *PollHandler) Show(w http.ResponseWriter, r *http.Request) {
	active, err := h.pollStore.GetActivePoll()
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			handlers.RenderTemplate(w, r, polltemplates.PollEmpty())
			return
		}
		handlers.RenderStatusTemplate(w, r, http.StatusInternalServerError, polltemplates.PollError())
		return
	}
	if active == nil || active.ID == 0 {
		handlers.RenderTemplate(w, r, polltemplates.PollEmpty())
		return
	}

	user := middleware.GetUser(r.Context())
	var userID uint
	if user != nil {
		userID = user.ID
	}

	poll, voted := h.pollStore.GetPollVotes(active.ID, userID)
	if poll == nil || poll.ID == 0 {
		handlers.RenderTemplate(w, r, polltemplates.PollEmpty())
		return
	}

	h.renderPoll(w, r, poll, voted)
}

func (h *PollHandler) Vote(w http.ResponseWriter, r *http.Request) {
	pollID, err := strconv.ParseUint(chi.URLParam(r, "pollId"), 10, 64)
	if err != nil {
		http.Error(w, "Invalid poll id", http.StatusBadRequest)
		return
	}

	if err := r.ParseForm(); err != nil {
		http.Error(w, "Invalid form", http.StatusBadRequest)
		return
	}

	optionID, err := strconv.ParseUint(r.Form.Get("option"), 10, 64)
	if err != nil {
		http.Error(w, "Invalid option id", http.StatusBadRequest)
		return
	}

	user := middleware.GetUser(r.Context())
	if user == nil {
		http.Error(w, "Not authorized", http.StatusUnauthorized)
		return
	}

	if err := h.pollStore.Vote(uint(pollID), uint(optionID), user.ID); err != nil {
		http.Error(w, "Error voting", http.StatusInternalServerError)
		return
	}

	h.renderPollByID(w, r, uint(pollID), user)
}

func (h *PollHandler) RemoveVote(w http.ResponseWriter, r *http.Request) {
	pollID, err := strconv.ParseUint(chi.URLParam(r, "pollId"), 10, 64)
	if err != nil {
		http.Error(w, "Invalid poll id", http.StatusBadRequest)
		return
	}

	user := middleware.GetUser(r.Context())
	if user == nil {
		http.Error(w, "Not authorized", http.StatusUnauthorized)
		return
	}

	if err := h.pollStore.DeleteVote(uint(pollID), user.ID); err != nil {
		http.Error(w, "Error deleting vote", http.StatusInternalServerError)
		return
	}

	h.renderPollByID(w, r, uint(pollID), user)
}

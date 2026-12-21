package forms

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	formcore "sjb_site/internal/forms"
	"sjb_site/internal/handlers"
	"sjb_site/internal/middleware"
	"sjb_site/internal/store"
	formtemplates "sjb_site/internal/templates/forms"

	"github.com/go-chi/chi/v5"
)

type FormHandler struct {
	formStore store.FormStore
}

type FormHandlerParams struct {
	FormStore store.FormStore
}

func NewFormHandler(params FormHandlerParams) *FormHandler {
	return &FormHandler{formStore: params.FormStore}
}

func formRespondentName(user *store.User) string {
	if user == nil {
		return ""
	}
	name := strings.TrimSpace(strings.TrimSpace(user.FirstName) + " " + strings.TrimSpace(user.LastName))
	if name != "" {
		return name
	}
	return strings.TrimSpace(user.Username)
}

func formLoginRedirect(r *http.Request) string {
	target := url.QueryEscape(r.URL.RequestURI())
	return fmt.Sprintf("/login?redirect=%s", target)
}

func renderFormMessage(w http.ResponseWriter, r *http.Request, status int, heading string, message string) {
	handlers.RenderStatusCardPage(w, r, status, "Sint Jansbrug", formtemplates.FormMessage(heading, message))
}

func renderFormNotFound(w http.ResponseWriter, r *http.Request) {
	renderFormMessage(w, r, http.StatusNotFound, "Formulier niet gevonden", "Dit formulier bestaat niet of is niet (meer) beschikbaar.")
}

func (h *FormHandler) loadForm(w http.ResponseWriter, r *http.Request) (*store.Form, formcore.Schema, bool) {
	token := strings.TrimSpace(chi.URLParam(r, "token"))
	if token == "" {
		renderFormNotFound(w, r)
		return nil, formcore.Schema{}, false
	}
	form, err := h.formStore.GetFormByToken(token)
	if err != nil {
		http.Error(w, "Error getting form", http.StatusInternalServerError)
		return nil, formcore.Schema{}, false
	}
	if form == nil {
		renderFormNotFound(w, r)
		return nil, formcore.Schema{}, false
	}
	schema, err := formcore.ParseSchema(form.SchemaJSON)
	if err != nil {
		http.Error(w, "Error reading form", http.StatusInternalServerError)
		return nil, formcore.Schema{}, false
	}
	return form, schema, true
}

func (h *FormHandler) ensureAvailable(w http.ResponseWriter, r *http.Request, form *store.Form) bool {
	if !formtemplates.FormIsActive(*form, time.Now()) {
		renderFormMessage(w, r, http.StatusNotFound, "Formulier niet beschikbaar", "Dit formulier is nog niet geopend of is inmiddels gesloten.")
		return false
	}
	return true
}

func (h *FormHandler) checkInternalAccess(w http.ResponseWriter, r *http.Request, form *store.Form) (*store.User, bool) {
	user := middleware.GetUser(r.Context())
	if !form.ExternalAllowed && user == nil {
		http.Redirect(w, r, formLoginRedirect(r), http.StatusFound)
		return nil, false
	}
	return user, true
}

func (h *FormHandler) internalAlreadySubmitted(w http.ResponseWriter, r *http.Request, form *store.Form, user *store.User) bool {
	if user == nil {
		return false
	}
	submission, err := h.formStore.GetSubmissionByUser(form.ID, user.ID)
	if err != nil {
		http.Error(w, "Error checking submission", http.StatusInternalServerError)
		return true
	}
	if submission != nil {
		renderFormMessage(w, r, http.StatusOK, "Al ingevuld", "Je hebt dit formulier al ingevuld. Een formulier kan maar één keer worden ingevuld.")
		return true
	}
	return false
}

func (h *FormHandler) Show(w http.ResponseWriter, r *http.Request) {
	form, schema, ok := h.loadForm(w, r)
	if !ok {
		return
	}
	if !h.ensureAvailable(w, r, form) {
		return
	}
	user, ok := h.checkInternalAccess(w, r, form)
	if !ok {
		return
	}
	if h.internalAlreadySubmitted(w, r, form, user) {
		return
	}

	view := formtemplates.FormFillView{
		Form:            *form,
		Schema:          schema,
		Values:          map[string][]string{},
		IsExternal:      user == nil,
		ActionURL:       "/formulieren/" + form.Token,
		RespondentName:  formRespondentName(user),
		RespondentEmail: "",
		RespondentPhone: "",
	}
	if user != nil {
		view.RespondentEmail = strings.ToLower(strings.TrimSpace(user.Email))
		view.RespondentPhone = strings.TrimSpace(user.PhoneNumber)
	}
	handlers.RenderCardPage(w, r, form.Title+" - Sint Jansbrug", formtemplates.FormFill(view))
}

func (h *FormHandler) Submit(w http.ResponseWriter, r *http.Request) {
	form, schema, ok := h.loadForm(w, r)
	if !ok {
		return
	}
	if !h.ensureAvailable(w, r, form) {
		return
	}
	user, ok := h.checkInternalAccess(w, r, form)
	if !ok {
		return
	}
	if h.internalAlreadySubmitted(w, r, form, user) {
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	if err := r.ParseForm(); err != nil {
		renderFormMessage(w, r, http.StatusBadRequest, "Ongeldig formulier", "Het formulier kon niet worden gelezen.")
		return
	}

	// Honeypot: a hidden field that humans never fill. Bots that fill it get a
	// normal-looking success page without anything being stored.
	if strings.TrimSpace(r.FormValue("website_url")) != "" {
		renderFormMessage(w, r, http.StatusOK, "Bedankt", "Je antwoord is opgeslagen.")
		return
	}

	view := formtemplates.FormFillView{
		Form:       *form,
		Schema:     schema,
		Values:     map[string][]string{},
		IsExternal: user == nil,
		ActionURL:  "/formulieren/" + form.Token,
		Errors:     map[string]string{},
	}

	var submission store.FormSubmission
	submission.FormID = form.ID
	if user != nil {
		submission.UserID = &user.ID
		submission.Name = formRespondentName(user)
		view.RespondentName = submission.Name
		view.RespondentEmail = strings.ToLower(strings.TrimSpace(user.Email))
		if email, err := formcore.NormalizeEmail(user.Email); err == nil {
			submission.Email = &email
		}
		view.RespondentPhone = strings.TrimSpace(user.PhoneNumber)
		if phone, err := formcore.NormalizePhone(user.PhoneNumber); err == nil {
			submission.Phone = &phone
		}
	} else {
		view.RespondentName = strings.TrimSpace(r.FormValue("respondent_name"))
		view.RespondentEmail = strings.TrimSpace(r.FormValue("respondent_email"))
		view.RespondentPhone = strings.TrimSpace(r.FormValue("respondent_phone"))
		if view.RespondentName == "" {
			view.Errors["respondent_name"] = "Vul je naam in."
			view.ErrorMessages = append(view.ErrorMessages, "Vul je naam in.")
		} else if len([]rune(view.RespondentName)) > 255 {
			view.Errors["respondent_name"] = "Je naam mag maximaal 255 tekens bevatten."
			view.ErrorMessages = append(view.ErrorMessages, "Je naam mag maximaal 255 tekens bevatten.")
		} else {
			submission.Name = view.RespondentName
		}
		if email, err := formcore.NormalizeEmail(view.RespondentEmail); err != nil {
			view.Errors["respondent_email"] = err.Error()
			view.ErrorMessages = append(view.ErrorMessages, err.Error())
		} else {
			submission.Email = &email
			view.RespondentEmail = email
		}
		if phone, err := formcore.NormalizePhone(view.RespondentPhone); err != nil {
			view.Errors["respondent_phone"] = err.Error()
			view.ErrorMessages = append(view.ErrorMessages, err.Error())
		} else {
			submission.Phone = &phone
			view.RespondentPhone = phone
		}
	}

	answers, answerErr := formcore.BuildAnswers(schema, r.PostForm)
	view.Values = answers
	if answerErr != nil {
		for fieldID, message := range answerErr.Fields {
			view.Errors[fieldID] = message
		}
		view.ErrorMessages = append(view.ErrorMessages, answerErr.Messages...)
	}
	if len(view.ErrorMessages) > 0 {
		handlers.RenderStatusCardPage(w, r, http.StatusBadRequest, form.Title+" - Sint Jansbrug", formtemplates.FormFill(view))
		return
	}

	answersJSON, err := formcore.MarshalAnswers(answers)
	if err != nil {
		http.Error(w, "Error saving submission", http.StatusInternalServerError)
		return
	}
	submission.AnswersJSON = answersJSON

	err = h.formStore.CreateSubmission(&submission)
	if err != nil {
		switch {
		case errors.Is(err, store.ErrFormAlreadySubmitted), errors.Is(err, store.ErrFormSubmissionExists):
			renderFormMessage(w, r, http.StatusOK, "Al ingevuld", "Je hebt dit formulier al ingevuld. Een formulier kan maar één keer worden ingevuld.")
		case errors.Is(err, store.ErrFormEmailAlreadyUsed), errors.Is(err, store.ErrFormPhoneAlreadyUsed):
			view.Errors["respondent_email"] = "Dit e-mailadres of telefoonnummer is al gebruikt voor dit formulier."
			view.ErrorMessages = append(view.ErrorMessages, "Je hebt dit formulier al ingevuld met dit e-mailadres of telefoonnummer.")
			handlers.RenderStatusCardPage(w, r, http.StatusBadRequest, form.Title+" - Sint Jansbrug", formtemplates.FormFill(view))
		default:
			http.Error(w, "Error saving submission", http.StatusInternalServerError)
		}
		return
	}

	renderFormMessage(w, r, http.StatusOK, "Bedankt", "Je antwoord is opgeslagen.")
}

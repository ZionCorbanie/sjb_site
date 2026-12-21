package forms

import (
	"encoding/csv"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	formcore "sjb_site/internal/forms"
	"sjb_site/internal/handlers"
	"sjb_site/internal/middleware"
	"sjb_site/internal/store"
	formtemplates "sjb_site/internal/templates/forms"

	"github.com/go-chi/chi/v5"
	qrcode "github.com/skip2/go-qrcode"
)

type FormsManageHandler struct {
	formStore     store.FormStore
	activityStore store.ActivityStore
}

type FormsManageHandlerParams struct {
	FormStore     store.FormStore
	ActivityStore store.ActivityStore
}

func NewFormsManageHandler(params FormsManageHandlerParams) *FormsManageHandler {
	return &FormsManageHandler{
		formStore:     params.FormStore,
		activityStore: params.ActivityStore,
	}
}

func parseFormIDParam(r *http.Request) (uint, error) {
	value, err := strconv.ParseUint(chi.URLParam(r, "formId"), 10, 64)
	if err != nil || value == 0 {
		return 0, errors.New("invalid form id")
	}
	return uint(value), nil
}

func parseDateTimeLocal(raw string) (time.Time, error) {
	raw = strings.TrimSpace(raw)
	for _, layout := range []string{"2006-01-02T15:04", "2006-01-02T15:04:05", "2006-01-02 15:04"} {
		if parsed, err := time.ParseInLocation(layout, raw, time.Local); err == nil {
			return parsed, nil
		}
	}
	return time.Time{}, errors.New("invalid date")
}

func formAbsoluteURL(r *http.Request, form *store.Form) string {
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	if forwarded := r.Header.Get("X-Forwarded-Proto"); forwarded != "" {
		if index := strings.Index(forwarded, ","); index >= 0 {
			forwarded = forwarded[:index]
		}
		forwarded = strings.TrimSpace(forwarded)
		if forwarded != "" {
			scheme = forwarded
		}
	}
	host := r.Host
	if host == "" {
		host = "localhost"
	}
	return fmt.Sprintf("%s://%s/formulieren/%s", scheme, host, form.Token)
}

func (h *FormsManageHandler) List(w http.ResponseWriter, r *http.Request) {
	formsList, err := h.formStore.ListForms()
	if err != nil {
		http.Error(w, "Error getting forms", http.StatusInternalServerError)
		return
	}
	now := time.Now()
	items := make([]formtemplates.AdminFormListItem, 0, len(*formsList))
	for _, form := range *formsList {
		count, err := h.formStore.CountSubmissions(form.ID)
		if err != nil {
			http.Error(w, "Error counting responses", http.StatusInternalServerError)
			return
		}
		items = append(items, formtemplates.AdminFormListItem{
			Form:          form,
			Status:        formtemplates.FormStatusLabel(form, now),
			ResponseCount: count,
			Active:        formtemplates.FormIsActive(form, now),
		})
	}
	handlers.RenderCardPage(w, r, "Sint Jansbrug - Formulieren beheren", formtemplates.AdminForms(formtemplates.AdminFormListView{
		Forms:   items,
		IsAdmin: middleware.IsAdmin(r.Context()),
	}))
}

func defaultFormEditorView(form store.Form, isNew bool) formtemplates.AdminFormEditorView {
	schemaJSON := form.SchemaJSON
	if strings.TrimSpace(schemaJSON) == "" {
		schemaJSON = `{"fields":[]}`
	}
	return formtemplates.AdminFormEditorView{
		Form:       form,
		IsNew:      isNew,
		SchemaJSON: schemaJSON,
		IsAdmin:    false,
	}
}

func (h *FormsManageHandler) New(w http.ResponseWriter, r *http.Request) {
	now := time.Now().Truncate(time.Minute)
	form := store.Form{
		StartsAt:   now,
		EndsAt:     now.Add(24 * time.Hour),
		SchemaJSON: `{"fields":[]}`,
	}
	view := defaultFormEditorView(form, true)
	view.IsAdmin = middleware.IsAdmin(r.Context())
	handlers.RenderCardPage(w, r, "Sint Jansbrug - Nieuw formulier", formtemplates.AdminFormEditor(view))
}

func (h *FormsManageHandler) buildEditorView(r *http.Request, form store.Form, isNew bool, schemaJSON string, errorMessage string, saved bool) formtemplates.AdminFormEditorView {
	view := defaultFormEditorView(form, isNew)
	view.SchemaJSON = schemaJSON
	view.ErrorMessage = errorMessage
	view.Saved = saved
	view.IsAdmin = middleware.IsAdmin(r.Context())
	if !isNew && form.ID != 0 {
		view.FillURL = formAbsoluteURL(r, &form)
		if count, err := h.formStore.CountSubmissions(form.ID); err == nil {
			view.ResponseCount = count
		}
	}
	return view
}

func (h *FormsManageHandler) Edit(w http.ResponseWriter, r *http.Request) {
	formID, err := parseFormIDParam(r)
	if err != nil {
		http.Error(w, "Ongeldig formulier", http.StatusBadRequest)
		return
	}
	form, err := h.formStore.GetForm(formID)
	if err != nil {
		http.Error(w, "Error getting form", http.StatusInternalServerError)
		return
	}
	if form == nil {
		http.NotFound(w, r)
		return
	}
	view := h.buildEditorView(r, *form, false, form.SchemaJSON, "", r.URL.Query().Get("saved") == "1")
	handlers.RenderCardPage(w, r, "Sint Jansbrug - Formulier bewerken", formtemplates.AdminFormEditor(view))
}

func (h *FormsManageHandler) parseFormRequest(w http.ResponseWriter, r *http.Request, existing *store.Form) (*store.Form, string, string) {
	r.Body = http.MaxBytesReader(w, r.Body, 2<<20)
	if err := r.ParseForm(); err != nil {
		return nil, "", "Het formulier kon niet worden gelezen."
	}
	schemaRaw := strings.TrimSpace(r.FormValue("schema_json"))
	schema, err := formcore.ParseSchema(schemaRaw)
	if err != nil {
		return nil, schemaRaw, err.Error()
	}
	if err := formcore.ValidateSchema(schema); err != nil {
		return nil, schemaRaw, err.Error()
	}
	normalizedSchema, err := formcore.MarshalSchema(schema)
	if err != nil {
		return nil, schemaRaw, "Het formulierenschema is ongeldig."
	}

	title := strings.TrimSpace(r.FormValue("title"))
	if title == "" {
		return nil, schemaRaw, "Vul een titel voor het formulier in."
	}
	if len([]rune(title)) > 255 {
		return nil, schemaRaw, "De titel mag maximaal 255 tekens bevatten."
	}
	description := strings.TrimSpace(r.FormValue("description"))
	if len([]rune(description)) > 2048 {
		return nil, schemaRaw, "De omschrijving mag maximaal 2048 tekens bevatten."
	}
	startsAt, err := parseDateTimeLocal(r.FormValue("starts_at"))
	if err != nil {
		return nil, schemaRaw, "Kies een geldige startdatum en -tijd."
	}
	endsAt, err := parseDateTimeLocal(r.FormValue("ends_at"))
	if err != nil {
		return nil, schemaRaw, "Kies een geldige einddatum en -tijd."
	}
	if !endsAt.After(startsAt) {
		return nil, schemaRaw, "De eindtijd moet na de starttijd liggen."
	}

	form := &store.Form{}
	if existing != nil {
		*form = *existing
	} else {
		form.Token = formcore.NewID("f_")
		if user := middleware.GetUser(r.Context()); user != nil {
			form.CreatedBy = user.ID
		}
	}
	form.Title = title
	form.Description = description
	form.Published = formCheckboxChecked(r.FormValue("published"))
	form.ExternalAllowed = formCheckboxChecked(r.FormValue("external_allowed"))
	form.StartsAt = startsAt
	form.EndsAt = endsAt
	form.SchemaJSON = normalizedSchema
	return form, normalizedSchema, ""
}

func formCheckboxChecked(raw string) bool {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "1", "on", "true", "yes":
		return true
	default:
		return false
	}
}

func (h *FormsManageHandler) Create(w http.ResponseWriter, r *http.Request) {
	form, schemaRaw, errorMessage := h.parseFormRequest(w, r, nil)
	if errorMessage != "" {
		viewForm := store.Form{
			Title:       r.FormValue("title"),
			Description: r.FormValue("description"),
			Published:   formCheckboxChecked(r.FormValue("published")),
			SchemaJSON:  schemaRaw,
		}
		view := h.buildEditorView(r, viewForm, true, schemaRaw, errorMessage, false)
		handlers.RenderStatusCardPage(w, r, http.StatusBadRequest, "Sint Jansbrug - Nieuw formulier", formtemplates.AdminFormEditor(view))
		return
	}
	if err := h.formStore.CreateForm(form); err != nil {
		http.Error(w, "Error saving form", http.StatusInternalServerError)
		return
	}
	handlers.RecordActivity(h.activityStore, r, "form", "created", form.ID, fmt.Sprintf("Formulier “%s” aangemaakt", form.Title))
	http.Redirect(w, r, fmt.Sprintf("/formulieren/beheer/%d?saved=1", form.ID), http.StatusSeeOther)
}

func (h *FormsManageHandler) Update(w http.ResponseWriter, r *http.Request) {
	formID, err := parseFormIDParam(r)
	if err != nil {
		http.Error(w, "Ongeldig formulier", http.StatusBadRequest)
		return
	}
	existing, err := h.formStore.GetForm(formID)
	if err != nil {
		http.Error(w, "Error getting form", http.StatusInternalServerError)
		return
	}
	if existing == nil {
		http.NotFound(w, r)
		return
	}
	form, schemaRaw, errorMessage := h.parseFormRequest(w, r, existing)
	if errorMessage != "" {
		viewForm := *existing
		viewForm.Title = r.FormValue("title")
		viewForm.Description = r.FormValue("description")
		viewForm.Published = formCheckboxChecked(r.FormValue("published"))
		viewForm.ExternalAllowed = formCheckboxChecked(r.FormValue("external_allowed"))
		if startsAt, err := parseDateTimeLocal(r.FormValue("starts_at")); err == nil {
			viewForm.StartsAt = startsAt
		}
		if endsAt, err := parseDateTimeLocal(r.FormValue("ends_at")); err == nil {
			viewForm.EndsAt = endsAt
		}
		view := h.buildEditorView(r, viewForm, false, schemaRaw, errorMessage, false)
		handlers.RenderStatusCardPage(w, r, http.StatusBadRequest, "Sint Jansbrug - Formulier bewerken", formtemplates.AdminFormEditor(view))
		return
	}
	if err := h.formStore.UpdateForm(form); err != nil {
		http.Error(w, "Error saving form", http.StatusInternalServerError)
		return
	}
	handlers.RecordActivity(h.activityStore, r, "form", "updated", form.ID, fmt.Sprintf("Formulier “%s” aangepast", form.Title))
	http.Redirect(w, r, fmt.Sprintf("/formulieren/beheer/%d?saved=1", form.ID), http.StatusSeeOther)
}

func (h *FormsManageHandler) Delete(w http.ResponseWriter, r *http.Request) {
	formID, err := parseFormIDParam(r)
	if err != nil {
		http.Error(w, "Ongeldig formulier", http.StatusBadRequest)
		return
	}
	form, err := h.formStore.GetForm(formID)
	if err != nil {
		http.Error(w, "Error getting form", http.StatusInternalServerError)
		return
	}
	if form == nil {
		http.NotFound(w, r)
		return
	}
	if err := h.formStore.DeleteForm(formID); err != nil {
		http.Error(w, "Error deleting form", http.StatusInternalServerError)
		return
	}
	handlers.RecordActivity(h.activityStore, r, "form", "deleted", form.ID, fmt.Sprintf("Formulier “%s” verwijderd", form.Title))
	http.Redirect(w, r, "/formulieren/beheer", http.StatusSeeOther)
}

func formResponsesView(r *http.Request, form *store.Form, schema formcore.Schema, submissions *[]store.FormSubmission, searchQuery string) formtemplates.AdminFormResponsesView {
	searchQuery = strings.TrimSpace(searchQuery)
	view := formtemplates.AdminFormResponsesView{
		Form:        *form,
		TotalAll:    len(*submissions),
		SearchQuery: searchQuery,
		IsAdmin:     middleware.IsAdmin(r.Context()),
		ExportURL:   fmt.Sprintf("/formulieren/beheer/%d/export.csv", form.ID),
		EditURL:     fmt.Sprintf("/formulieren/beheer/%d", form.ID),
	}

	type responseColumn struct {
		fieldID string
		label   string
		field   formcore.Field
		known   bool
	}
	columns := make([]responseColumn, 0, len(schema.Fields))
	knownFieldIDs := map[string]bool{}
	for _, field := range schema.Fields {
		if !formcore.IsAnswerableFieldType(field.Type) {
			continue
		}
		knownFieldIDs[field.ID] = true
		label := strings.TrimSpace(field.Label)
		if label == "" {
			label = "Vraag"
		}
		columns = append(columns, responseColumn{
			fieldID: field.ID,
			label:   label,
			field:   field,
			known:   true,
		})
	}

	parsedAnswers := make([]map[string][]string, 0, len(*submissions))
	unknownFieldIDs := map[string]bool{}
	for _, submission := range *submissions {
		answers, _ := formcore.ParseAnswers(submission.AnswersJSON)
		parsedAnswers = append(parsedAnswers, answers)
		for fieldID := range answers {
			if !knownFieldIDs[fieldID] {
				unknownFieldIDs[fieldID] = true
			}
		}
	}
	var unknownIDs []string
	for fieldID := range unknownFieldIDs {
		unknownIDs = append(unknownIDs, fieldID)
	}
	sort.Strings(unknownIDs)
	for _, fieldID := range unknownIDs {
		columns = append(columns, responseColumn{
			fieldID: fieldID,
			label:   "Vraag (niet meer in formulier)",
		})
	}

	tokens := strings.Fields(strings.ToLower(searchQuery))
	matchesSearch := func(submission store.FormSubmission) bool {
		if len(tokens) == 0 {
			return true
		}
		name := strings.ToLower(submission.Name)
		email := ""
		if submission.Email != nil {
			email = strings.ToLower(*submission.Email)
		}
		for _, token := range tokens {
			if !strings.Contains(name, token) && !strings.Contains(email, token) {
				return false
			}
		}
		return true
	}

	for index, submission := range *submissions {
		if !matchesSearch(submission) {
			continue
		}
		answers := parsedAnswers[index]
		item := formtemplates.AdminFormResponseItem{
			Submission:     submission,
			RespondentType: "Extern",
			CreatedAt:      submission.CreatedAt.Format("02-01-2006 15:04"),
		}
		if submission.UserID != nil {
			item.RespondentType = fmt.Sprintf("Lid #%d", *submission.UserID)
		}
		if submission.Email != nil {
			item.Email = *submission.Email
		}
		if submission.Phone != nil {
			item.Phone = *submission.Phone
		}
		for _, column := range columns {
			value := strings.Join(answers[column.fieldID], ", ")
			if column.known {
				value = formcore.FormatAnswer(column.field, answers[column.fieldID])
			}
			item.Answers = append(item.Answers, formtemplates.AdminFormResponseAnswer{
				FieldID: column.fieldID,
				Label:   column.label,
				Value:   value,
			})
		}
		view.Items = append(view.Items, item)
	}
	view.Total = len(view.Items)
	return view
}

func (h *FormsManageHandler) loadFormAndSchema(w http.ResponseWriter, r *http.Request) (*store.Form, formcore.Schema, bool) {
	formID, err := parseFormIDParam(r)
	if err != nil {
		http.Error(w, "Ongeldig formulier", http.StatusBadRequest)
		return nil, formcore.Schema{}, false
	}
	form, err := h.formStore.GetForm(formID)
	if err != nil {
		http.Error(w, "Error getting form", http.StatusInternalServerError)
		return nil, formcore.Schema{}, false
	}
	if form == nil {
		http.NotFound(w, r)
		return nil, formcore.Schema{}, false
	}
	schema, err := formcore.ParseSchema(form.SchemaJSON)
	if err != nil {
		http.Error(w, "Error reading form", http.StatusInternalServerError)
		return nil, formcore.Schema{}, false
	}
	return form, schema, true
}

func (h *FormsManageHandler) Responses(w http.ResponseWriter, r *http.Request) {
	form, schema, ok := h.loadFormAndSchema(w, r)
	if !ok {
		return
	}
	submissions, err := h.formStore.GetSubmissions(form.ID)
	if err != nil {
		http.Error(w, "Error getting submissions", http.StatusInternalServerError)
		return
	}
	view := formResponsesView(r, form, schema, submissions, r.URL.Query().Get("q"))
	handlers.RenderCardPage(w, r, form.Title+" - Reacties - Sint Jansbrug", formtemplates.AdminFormResponses(view))
}

func (h *FormsManageHandler) DeleteSubmission(w http.ResponseWriter, r *http.Request) {
	form, _, ok := h.loadFormAndSchema(w, r)
	if !ok {
		return
	}
	submissionID, err := strconv.ParseUint(chi.URLParam(r, "submissionId"), 10, 64)
	if err != nil || submissionID == 0 {
		http.Error(w, "Ongeldige reactie", http.StatusBadRequest)
		return
	}
	submission, err := h.formStore.GetSubmission(form.ID, uint(submissionID))
	if err != nil {
		http.Error(w, "Error getting submission", http.StatusInternalServerError)
		return
	}
	if submission == nil {
		http.NotFound(w, r)
		return
	}
	if err := h.formStore.DeleteSubmission(form.ID, uint(submissionID)); err != nil {
		http.Error(w, "Error deleting submission", http.StatusInternalServerError)
		return
	}
	handlers.RecordActivity(h.activityStore, r, "form", "submission_deleted", form.ID, fmt.Sprintf("Reactie van “%s” op formulier “%s” verwijderd", submission.Name, form.Title))
	target := fmt.Sprintf("/formulieren/beheer/%d/reacties", form.ID)
	query := strings.TrimSpace(r.FormValue("q"))
	if query != "" {
		if len([]rune(query)) > 255 {
			query = string([]rune(query)[:255])
		}
		target += "?q=" + url.QueryEscape(query)
	}
	http.Redirect(w, r, target, http.StatusSeeOther)
}

func (h *FormsManageHandler) ExportCSV(w http.ResponseWriter, r *http.Request) {
	form, schema, ok := h.loadFormAndSchema(w, r)
	if !ok {
		return
	}
	submissions, err := h.formStore.GetSubmissions(form.ID)
	if err != nil {
		http.Error(w, "Error getting submissions", http.StatusInternalServerError)
		return
	}

	answerFields := make([]formcore.Field, 0, len(schema.Fields))
	for _, field := range schema.Fields {
		if formcore.IsAnswerableFieldType(field.Type) {
			answerFields = append(answerFields, field)
		}
	}
	header := []string{"Ingediend op", "Naam", "Type", "E-mail", "Telefoon"}
	for _, field := range answerFields {
		label := strings.TrimSpace(field.Label)
		if label == "" {
			label = "Vraag"
		}
		header = append(header, label)
	}

	filename := fmt.Sprintf("formulier-%d.csv", form.ID)
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", filename))
	_, _ = w.Write([]byte{0xEF, 0xBB, 0xBF})
	writer := csv.NewWriter(w)
	defer writer.Flush()
	_ = writer.Write(header)

	for _, submission := range *submissions {
		row := []string{submission.CreatedAt.Format("2006-01-02 15:04")}
		row = append(row, submission.Name)
		if submission.UserID != nil {
			row = append(row, "Lid")
		} else {
			row = append(row, "Extern")
		}
		email := ""
		if submission.Email != nil {
			email = *submission.Email
		}
		phone := ""
		if submission.Phone != nil {
			phone = *submission.Phone
		}
		row = append(row, email, phone)
		answers, _ := formcore.ParseAnswers(submission.AnswersJSON)
		for _, field := range answerFields {
			row = append(row, formcore.FormatAnswer(field, answers[field.ID]))
		}
		for i := range row {
			row[i] = formcore.SafeCSVCell(row[i])
		}
		_ = writer.Write(row)
	}
}

func (h *FormsManageHandler) QRCode(w http.ResponseWriter, r *http.Request) {
	form, _, ok := h.loadFormAndSchema(w, r)
	if !ok {
		return
	}
	png, err := qrcode.Encode(formAbsoluteURL(r, form), qrcode.Medium, 256)
	if err != nil {
		http.Error(w, "Error generating QR code", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "private, max-age=300")
	_, _ = w.Write(png)
}

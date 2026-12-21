package forms

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	formcore "sjb_site/internal/forms"
	"sjb_site/internal/middleware"
	"sjb_site/internal/store"

	"github.com/go-chi/chi/v5"
)

type stubFormStore struct {
	forms       map[uint]*store.Form
	submissions []store.FormSubmission
	nextFormID  uint
	nextSubID   uint
}

func newStubFormStore() *stubFormStore {
	return &stubFormStore{
		forms:      map[uint]*store.Form{},
		nextFormID: 1,
		nextSubID:  1,
	}
}

func (s *stubFormStore) CreateForm(form *store.Form) error {
	if form.ID == 0 {
		form.ID = s.nextFormID
		s.nextFormID++
	}
	copied := *form
	s.forms[form.ID] = &copied
	return nil
}

func (s *stubFormStore) UpdateForm(form *store.Form) error {
	copied := *form
	s.forms[form.ID] = &copied
	return nil
}

func (s *stubFormStore) DeleteForm(id uint) error {
	delete(s.forms, id)
	kept := []store.FormSubmission{}
	for _, submission := range s.submissions {
		if submission.FormID != id {
			kept = append(kept, submission)
		}
	}
	s.submissions = kept
	return nil
}

func (s *stubFormStore) GetForm(id uint) (*store.Form, error) {
	form, ok := s.forms[id]
	if !ok {
		return nil, nil
	}
	copied := *form
	return &copied, nil
}

func (s *stubFormStore) GetFormByToken(token string) (*store.Form, error) {
	for _, form := range s.forms {
		if form.Token == token {
			copied := *form
			return &copied, nil
		}
	}
	return nil, nil
}

func (s *stubFormStore) ListForms() (*[]store.Form, error) {
	result := make([]store.Form, 0, len(s.forms))
	for _, form := range s.forms {
		result = append(result, *form)
	}
	return &result, nil
}

func (s *stubFormStore) CountSubmissions(formID uint) (int64, error) {
	var count int64
	for _, submission := range s.submissions {
		if submission.FormID == formID {
			count++
		}
	}
	return count, nil
}

func (s *stubFormStore) GetSubmissionByUser(formID uint, userID uint) (*store.FormSubmission, error) {
	for _, submission := range s.submissions {
		if submission.FormID == formID && submission.UserID != nil && *submission.UserID == userID {
			copied := submission
			return &copied, nil
		}
	}
	return nil, nil
}

func (s *stubFormStore) GetSubmission(formID uint, submissionID uint) (*store.FormSubmission, error) {
	for _, submission := range s.submissions {
		if submission.FormID == formID && submission.ID == submissionID {
			copied := submission
			return &copied, nil
		}
	}
	return nil, nil
}

func (s *stubFormStore) DeleteSubmission(formID uint, submissionID uint) error {
	kept := []store.FormSubmission{}
	for _, submission := range s.submissions {
		if submission.FormID == formID && submission.ID == submissionID {
			continue
		}
		kept = append(kept, submission)
	}
	s.submissions = kept
	return nil
}

func (s *stubFormStore) GetSubmissions(formID uint) (*[]store.FormSubmission, error) {
	result := []store.FormSubmission{}
	for _, submission := range s.submissions {
		if submission.FormID == formID {
			result = append(result, submission)
		}
	}
	return &result, nil
}

func (s *stubFormStore) CreateSubmission(submission *store.FormSubmission) error {
	if submission.UserID != nil {
		for _, existing := range s.submissions {
			if existing.FormID == submission.FormID && existing.UserID != nil && *existing.UserID == *submission.UserID {
				return store.ErrFormAlreadySubmitted
			}
		}
	}
	if submission.Email != nil && *submission.Email != "" {
		for _, existing := range s.submissions {
			if existing.FormID == submission.FormID && existing.Email != nil && *existing.Email == *submission.Email {
				return store.ErrFormEmailAlreadyUsed
			}
		}
	}
	if submission.Phone != nil && *submission.Phone != "" {
		for _, existing := range s.submissions {
			if existing.FormID == submission.FormID && existing.Phone != nil && *existing.Phone == *submission.Phone {
				return store.ErrFormPhoneAlreadyUsed
			}
		}
	}
	if submission.ID == 0 {
		submission.ID = s.nextSubID
		s.nextSubID++
	}
	if submission.CreatedAt.IsZero() {
		submission.CreatedAt = time.Now()
	}
	copied := *submission
	s.submissions = append(s.submissions, copied)
	return nil
}

func formTestSchemaJSON(t *testing.T) string {
	t.Helper()
	schema := formcore.Schema{Fields: []formcore.Field{
		{ID: "f_intro", Type: formcore.FieldTextBlock, Label: "Welkom", Description: "Introductie"},
		{ID: "f_name", Type: formcore.FieldShortText, Label: "Naam", Required: true},
		{ID: "f_join", Type: formcore.FieldRadio, Label: "Kom je?", Required: true, Options: []formcore.Option{{ID: "o_yes", Label: "Ja"}, {ID: "o_no", Label: "Nee"}}},
		{ID: "f_diet", Type: formcore.FieldShortText, Label: "Dieet", Required: true, Conditions: []formcore.Condition{{FieldID: "f_join", Operator: formcore.OperatorEquals, Value: "o_yes"}}},
		{ID: "f_extra", Type: formcore.FieldMulti, Label: "Extra's", Options: []formcore.Option{{ID: "o_a", Label: "A"}, {ID: "o_b", Label: "B"}}},
	}}
	raw, err := formcore.MarshalSchema(schema)
	if err != nil {
		t.Fatalf("marshal schema: %v", err)
	}
	return raw
}

func formTestFixture(t *testing.T, external bool) (*stubFormStore, *store.Form) {
	t.Helper()
	formStore := newStubFormStore()
	form := &store.Form{
		Title:           "Testformulier",
		Description:     "Een test",
		Token:           "f_testtoken",
		Published:       true,
		ExternalAllowed: external,
		StartsAt:        time.Now().Add(-time.Hour),
		EndsAt:          time.Now().Add(time.Hour),
		SchemaJSON:      formTestSchemaJSON(t),
	}
	if err := formStore.CreateForm(form); err != nil {
		t.Fatalf("create form: %v", err)
	}
	return formStore, form
}

func formTestRequest(method string, form *store.Form, user *store.User, values url.Values, params map[string]string) *http.Request {
	target := "/formulieren/" + form.Token
	body := strings.NewReader("")
	if values != nil {
		body = strings.NewReader(values.Encode())
	}
	req := httptest.NewRequest(method, target, body)
	if values != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	rctx := chi.NewRouteContext()
	for key, value := range params {
		rctx.URLParams.Add(key, value)
	}
	ctx := context.WithValue(req.Context(), chi.RouteCtxKey, rctx)
	if user != nil {
		ctx = context.WithValue(ctx, middleware.UserKey, user)
	}
	return req.WithContext(ctx)
}

func TestPublicFormShowInternalRequiresLogin(t *testing.T) {
	formStore, form := formTestFixture(t, false)
	handler := NewFormHandler(FormHandlerParams{FormStore: formStore})

	rec := httptest.NewRecorder()
	handler.Show(rec, formTestRequest(http.MethodGet, form, nil, nil, map[string]string{"token": form.Token}))
	if rec.Code != http.StatusFound || !strings.Contains(rec.Header().Get("Location"), "/login?redirect=") {
		t.Fatalf("expected login redirect, got %d %q", rec.Code, rec.Header().Get("Location"))
	}
}

func TestPublicFormShowRendersFieldsConditionsAndHoneypot(t *testing.T) {
	formStore, form := formTestFixture(t, true)
	handler := NewFormHandler(FormHandlerParams{FormStore: formStore})

	rec := httptest.NewRecorder()
	handler.Show(rec, formTestRequest(http.MethodGet, form, nil, nil, map[string]string{"token": form.Token}))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, want := range []string{
		"Testformulier",
		"Je gegevens",
		`name="respondent_name"`,
		`name="respondent_email"`,
		`name="respondent_phone"`,
		"Welkom",
		"Kom je?",
		`name="field_f_join"`,
		`name="field_f_diet"`,
		`class="form-field-conditions"`,
		`name="website_url"`,
		`src="/static/script/form-conditions.js"`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in public form", want)
		}
	}
}

func TestPublicFormShowClosedAndAlreadySubmitted(t *testing.T) {
	formStore, form := formTestFixture(t, false)
	user := &store.User{ID: 7, FirstName: "Emma", LastName: "Smit", Username: "emma.smit"}
	formStore.submissions = append(formStore.submissions, store.FormSubmission{ID: 1, FormID: form.ID, UserID: &user.ID, Name: "Emma Smit"})
	handler := NewFormHandler(FormHandlerParams{FormStore: formStore})

	rec := httptest.NewRecorder()
	handler.Show(rec, formTestRequest(http.MethodGet, form, user, nil, map[string]string{"token": form.Token}))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "al ingevuld") {
		t.Fatalf("expected already submitted message, got %d: %s", rec.Code, rec.Body.String())
	}

	form.Published = false
	formStore.forms[form.ID] = form
	rec = httptest.NewRecorder()
	handler.Show(rec, formTestRequest(http.MethodGet, form, user, nil, map[string]string{"token": form.Token}))
	if rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), "niet beschikbaar") {
		t.Fatalf("expected unavailable message, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestPublicFormSubmitInternalAttachesUserAndValidatesConditions(t *testing.T) {
	formStore, form := formTestFixture(t, false)
	user := &store.User{
		ID:          7,
		FirstName:   "Emma",
		LastName:    "Smit",
		Username:    "emma.smit",
		Email:       "Emma.Smit@Example.com",
		PhoneNumber: "06-11000007",
	}
	handler := NewFormHandler(FormHandlerParams{FormStore: formStore})

	values := url.Values{
		"field_f_name":  {"Emma Smit"},
		"field_f_join":  {"o_yes"},
		"field_f_diet":  {"Vegetarisch"},
		"field_f_extra": {"o_b", "o_a"},
		"website_url":   {""},
	}
	rec := httptest.NewRecorder()
	handler.Submit(rec, formTestRequest(http.MethodPost, form, user, values, map[string]string{"token": form.Token}))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "opgeslagen") {
		t.Fatalf("expected success, got %d: %s", rec.Code, rec.Body.String())
	}
	if len(formStore.submissions) != 1 {
		t.Fatalf("expected 1 submission, got %d", len(formStore.submissions))
	}
	submission := formStore.submissions[0]
	if submission.UserID == nil || *submission.UserID != 7 || submission.Name != "Emma Smit" {
		t.Fatalf("expected attached user data, got %+v", submission)
	}
	if submission.Email == nil || *submission.Email != "emma.smit@example.com" {
		t.Fatalf("expected normalized email snapshot, got %+v", submission.Email)
	}
	if submission.Phone == nil || *submission.Phone != "31611000007" {
		t.Fatalf("expected normalized phone snapshot, got %+v", submission.Phone)
	}
	answers, err := formcore.ParseAnswers(submission.AnswersJSON)
	if err != nil {
		t.Fatalf("parse answers: %v", err)
	}
	if len(answers["f_diet"]) != 1 || answers["f_diet"][0] != "Vegetarisch" {
		t.Fatalf("expected conditional diet answer, got %+v", answers)
	}

	// A second submission is rejected.
	rec = httptest.NewRecorder()
	handler.Submit(rec, formTestRequest(http.MethodPost, form, user, values, map[string]string{"token": form.Token}))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "al ingevuld") {
		t.Fatalf("expected already submitted response, got %d: %s", rec.Code, rec.Body.String())
	}
	if len(formStore.submissions) != 1 {
		t.Fatalf("expected duplicate not to be stored")
	}
}

func TestPublicFormSubmitHiddenConditionalFieldRequiredIgnored(t *testing.T) {
	formStore, form := formTestFixture(t, false)
	user := &store.User{ID: 7, FirstName: "Emma", LastName: "Smit", Username: "emma.smit", Email: "emma@sjb.local", PhoneNumber: "06-11000007"}
	handler := NewFormHandler(FormHandlerParams{FormStore: formStore})
	values := url.Values{
		"field_f_name": {"Emma"},
		"field_f_join": {"o_no"},
	}
	rec := httptest.NewRecorder()
	handler.Submit(rec, formTestRequest(http.MethodPost, form, user, values, map[string]string{"token": form.Token}))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected hidden required conditional field to be ignored, got %d: %s", rec.Code, rec.Body.String())
	}
	answers, _ := formcore.ParseAnswers(formStore.submissions[0].AnswersJSON)
	if _, ok := answers["f_diet"]; ok {
		t.Fatalf("expected no hidden answer stored, got %+v", answers)
	}
}

func TestPublicFormSubmitExternalRequiresUniqueContactDetails(t *testing.T) {
	formStore, form := formTestFixture(t, true)
	handler := NewFormHandler(FormHandlerParams{FormStore: formStore})
	base := url.Values{
		"respondent_name":  {"Extern Persoon"},
		"respondent_email": {"extern@example.com"},
		"respondent_phone": {"06-12345678"},
		"field_f_name":     {"Extern"},
		"field_f_join":     {"o_no"},
	}
	rec := httptest.NewRecorder()
	handler.Submit(rec, formTestRequest(http.MethodPost, form, nil, base, map[string]string{"token": form.Token}))
	if rec.Code != http.StatusOK || len(formStore.submissions) != 1 {
		t.Fatalf("expected external submission success, got %d %s", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	handler.Submit(rec, formTestRequest(http.MethodPost, form, nil, base, map[string]string{"token": form.Token}))
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "al ingevuld") {
		t.Fatalf("expected duplicate email/phone error, got %d: %s", rec.Code, rec.Body.String())
	}

	bad := url.Values{
		"respondent_name":  {""},
		"respondent_email": {"geen-email"},
		"respondent_phone": {"abc"},
		"field_f_name":     {"X"},
		"field_f_join":     {"o_no"},
	}
	rec = httptest.NewRecorder()
	handler.Submit(rec, formTestRequest(http.MethodPost, form, nil, bad, map[string]string{"token": form.Token}))
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "e-mailadres") || !strings.Contains(rec.Body.String(), "telefoonnummer") {
		t.Fatalf("expected contact validation errors, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestPublicFormSubmitHoneypotPretendsSuccessWithoutStoring(t *testing.T) {
	formStore, form := formTestFixture(t, true)
	handler := NewFormHandler(FormHandlerParams{FormStore: formStore})
	values := url.Values{
		"website_url":      {"https://spam.example"},
		"respondent_name":  {"Bot"},
		"respondent_email": {"bot@example.com"},
		"respondent_phone": {"0612345678"},
		"field_f_name":     {"Bot"},
		"field_f_join":     {"o_no"},
	}
	rec := httptest.NewRecorder()
	handler.Submit(rec, formTestRequest(http.MethodPost, form, nil, values, map[string]string{"token": form.Token}))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "opgeslagen") {
		t.Fatalf("expected fake success, got %d: %s", rec.Code, rec.Body.String())
	}
	if len(formStore.submissions) != 0 {
		t.Fatalf("expected honeypot submission not to be stored")
	}
}

func TestFormResponsesTableSearchTruncateAndDelete(t *testing.T) {
	formStore := newStubFormStore()
	schema := formcore.Schema{Fields: []formcore.Field{
		{ID: "f_note", Type: formcore.FieldLongText, Label: "Lange opmerking"},
	}}
	schemaRaw, _ := formcore.MarshalSchema(schema)
	form := &store.Form{
		Title:      "Zoekformulier",
		Token:      "f_search",
		Published:  true,
		StartsAt:   time.Now().Add(-time.Hour),
		EndsAt:     time.Now().Add(time.Hour),
		SchemaJSON: schemaRaw,
	}
	if err := formStore.CreateForm(form); err != nil {
		t.Fatalf("create form: %v", err)
	}
	longAnswer := strings.Repeat("x", 120)
	answers, _ := formcore.MarshalAnswers(map[string][]string{"f_note": {longAnswer}})
	aliceEmail := "alice@example.com"
	bobEmail := "bob@example.com"
	formStore.submissions = append(formStore.submissions,
		store.FormSubmission{ID: 1, FormID: form.ID, Name: "Alice Jansen", Email: &aliceEmail, AnswersJSON: answers, CreatedAt: time.Date(2026, 12, 20, 12, 0, 0, 0, time.Local)},
		store.FormSubmission{ID: 2, FormID: form.ID, Name: "Bob de Vries", Email: &bobEmail, AnswersJSON: `{"f_note":["Kort"]}`, CreatedAt: time.Date(2026, 12, 20, 13, 0, 0, 0, time.Local)},
	)
	handler := NewFormsManageHandler(FormsManageHandlerParams{FormStore: formStore})

	// Search by name and e-mail, with case-insensitive matching.
	for _, query := range []string{"alice", "ALICE@EXAMPLE.COM"} {
		req := withHandlerFormParams(httptest.NewRequest(http.MethodGet, "/formulieren/beheer/1/reacties?q="+query, nil), map[string]string{"formId": "1"})
		rec := httptest.NewRecorder()
		handler.Responses(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 searching %q, got %d", query, rec.Code)
		}
		body := rec.Body.String()
		if !strings.Contains(body, "Alice Jansen") || strings.Contains(body, "Bob de Vries") {
			t.Fatalf("expected only Alice for query %q", query)
		}
		if !strings.Contains(body, "1 van 2 reacties") {
			t.Fatalf("expected search count label, got body")
		}
		for _, want := range []string{"overflow-auto", "sticky top-0", "Zoek op naam of e-mail", `action="/formulieren/beheer/1/reacties/1/delete"`, longAnswer[:77] + "..."} {
			if !strings.Contains(body, want) {
				t.Fatalf("expected %q in responses table for query %q", want, query)
			}
		}
	}

	// Search without matches shows empty state and clear link.
	emptyReq := withHandlerFormParams(httptest.NewRequest(http.MethodGet, "/formulieren/beheer/1/reacties?q=nobody", nil), map[string]string{"formId": "1"})
	emptyRec := httptest.NewRecorder()
	handler.Responses(emptyRec, emptyReq)
	if !strings.Contains(emptyRec.Body.String(), "Geen reacties gevonden voor deze zoekopdracht.") {
		t.Fatalf("expected no-search-results message")
	}

	// Delete one response and preserve the search query.
	deleteBody := strings.NewReader("q=alice")
	deleteReq := withHandlerFormParams(httptest.NewRequest(http.MethodPost, "/formulieren/beheer/1/reacties/1/delete", deleteBody), map[string]string{"formId": "1", "submissionId": "1"})
	deleteReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	deleteRec := httptest.NewRecorder()
	handler.DeleteSubmission(deleteRec, deleteReq)
	if deleteRec.Code != http.StatusSeeOther {
		t.Fatalf("expected redirect after delete, got %d: %s", deleteRec.Code, deleteRec.Body.String())
	}
	if location := deleteRec.Header().Get("Location"); location != "/formulieren/beheer/1/reacties?q=alice" {
		t.Fatalf("expected redirect preserving query, got %q", location)
	}
	if len(formStore.submissions) != 1 || formStore.submissions[0].ID != 2 {
		t.Fatalf("expected Alice's response to be deleted, got %+v", formStore.submissions)
	}

	// Deleting a missing response returns 404.
	missingReq := withHandlerFormParams(httptest.NewRequest(http.MethodPost, "/formulieren/beheer/1/reacties/999/delete", nil), map[string]string{"formId": "1", "submissionId": "999"})
	missingRec := httptest.NewRecorder()
	handler.DeleteSubmission(missingRec, missingReq)
	if missingRec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 deleting missing submission, got %d", missingRec.Code)
	}
}

func TestFormsManageCreateUpdateResponsesCSVAndQR(t *testing.T) {
	formStore := newStubFormStore()
	handler := NewFormsManageHandler(FormsManageHandlerParams{FormStore: formStore})
	admin := &store.User{ID: 1, FirstName: "Admin", LastName: "User", UserType: "admin"}

	schemaJSON := formTestSchemaJSON(t)
	createValues := url.Values{
		"title":            {"Aanmelding feest"},
		"description":      {"Meld je aan"},
		"starts_at":        {time.Now().Add(-time.Hour).Format("2006-01-02T15:04")},
		"ends_at":          {time.Now().Add(24 * time.Hour).Format("2006-01-02T15:04")},
		"published":        {"1"},
		"external_allowed": {""},
		"schema_json":      {schemaJSON},
	}
	req := httptest.NewRequest(http.MethodPost, "/formulieren/beheer", strings.NewReader(createValues.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req = req.WithContext(context.WithValue(req.Context(), middleware.UserKey, admin))
	rec := httptest.NewRecorder()
	handler.Create(rec, req)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("expected redirect after create, got %d: %s", rec.Code, rec.Body.String())
	}
	if len(formStore.forms) != 1 {
		t.Fatalf("expected 1 form, got %d", len(formStore.forms))
	}
	var createdAt uint
	var token string
	for id, form := range formStore.forms {
		createdAt = id
		token = form.Token
		if form.Title != "Aanmelding feest" || !form.Published || form.ExternalAllowed {
			t.Fatalf("unexpected created form: %+v", form)
		}
	}

	// Invalid schema is rejected.
	badValues := url.Values{
		"title":       {"Kapot"},
		"starts_at":   {time.Now().Format("2006-01-02T15:04")},
		"ends_at":     {time.Now().Add(time.Hour).Format("2006-01-02T15:04")},
		"schema_json": {`{"fields":[]}`},
	}
	badReq := httptest.NewRequest(http.MethodPost, "/formulieren/beheer", strings.NewReader(badValues.Encode()))
	badReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	badReq = badReq.WithContext(context.WithValue(badReq.Context(), middleware.UserKey, admin))
	badRec := httptest.NewRecorder()
	handler.Create(badRec, badReq)
	if badRec.Code != http.StatusBadRequest || !strings.Contains(badRec.Body.String(), "minimaal één veld") {
		t.Fatalf("expected schema validation error, got %d: %s", badRec.Code, badRec.Body.String())
	}

	// Update form.
	updateValues := url.Values{
		"title":            {"Aanmelding feest 2"},
		"description":      {"Aangepast"},
		"starts_at":        {time.Now().Add(-2 * time.Hour).Format("2006-01-02T15:04")},
		"ends_at":          {time.Now().Add(48 * time.Hour).Format("2006-01-02T15:04")},
		"published":        {"1"},
		"external_allowed": {"1"},
		"schema_json":      {schemaJSON},
	}
	updateReq := httptest.NewRequest(http.MethodPost, "/formulieren/beheer/1", strings.NewReader(updateValues.Encode()))
	updateReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	updateReq = withHandlerFormParams(updateReq, map[string]string{"formId": "1"})
	updateReq = updateReq.WithContext(context.WithValue(updateReq.Context(), middleware.UserKey, admin))
	updateRec := httptest.NewRecorder()
	handler.Update(updateRec, updateReq)
	if updateRec.Code != http.StatusSeeOther {
		t.Fatalf("expected update redirect, got %d: %s", updateRec.Code, updateRec.Body.String())
	}
	if formStore.forms[createdAt].Title != "Aanmelding feest 2" || formStore.forms[createdAt].Token != token || !formStore.forms[createdAt].ExternalAllowed {
		t.Fatalf("unexpected updated form: %+v", formStore.forms[createdAt])
	}

	// Seed responses, including formula-looking text for CSV safety.
	email := "extern@example.com"
	phone := "31612345678"
	formID := createdAt
	answers, _ := formcore.MarshalAnswers(map[string][]string{
		"f_name":  {"=HYPERLINK(\"https://evil\")"},
		"f_join":  {"o_yes"},
		"f_diet":  {"Vegetarisch"},
		"f_extra": {"o_a", "o_b"},
	})
	formStore.submissions = append(formStore.submissions, store.FormSubmission{
		ID:          1,
		FormID:      formID,
		Name:        "Extern Persoon",
		Email:       &email,
		Phone:       &phone,
		AnswersJSON: answers,
		CreatedAt:   time.Date(2026, 12, 20, 12, 30, 0, 0, time.Local),
	})

	responsesReq := withHandlerFormParams(httptest.NewRequest(http.MethodGet, "/formulieren/beheer/1/reacties", nil), map[string]string{"formId": "1"})
	responsesRec := httptest.NewRecorder()
	handler.Responses(responsesRec, responsesReq)
	if responsesRec.Code != http.StatusOK {
		t.Fatalf("expected responses page 200, got %d: %s", responsesRec.Code, responsesRec.Body.String())
	}
	for _, want := range []string{"Aanmelding feest 2", "Extern Persoon", "extern@example.com", "Vegetarisch", "A, B"} {
		if !strings.Contains(responsesRec.Body.String(), want) {
			t.Fatalf("expected %q in responses page", want)
		}
	}

	csvReq := withHandlerFormParams(httptest.NewRequest(http.MethodGet, "/formulieren/beheer/1/export.csv", nil), map[string]string{"formId": "1"})
	csvRec := httptest.NewRecorder()
	handler.ExportCSV(csvRec, csvReq)
	if csvRec.Code != http.StatusOK {
		t.Fatalf("expected csv 200, got %d", csvRec.Code)
	}
	if !strings.Contains(csvRec.Header().Get("Content-Type"), "text/csv") {
		t.Fatalf("expected csv content type, got %q", csvRec.Header().Get("Content-Type"))
	}
	csvBody := csvRec.Body.String()
	if !strings.HasPrefix(csvBody, "\xef\xbb\xbf") {
		t.Fatalf("expected UTF-8 BOM")
	}
	for _, want := range []string{"Ingediend op,Naam,Type,E-mail,Telefoon", "'=HYPERLINK", "Vegetarisch", `"A, B"`} {
		if !strings.Contains(csvBody, want) {
			t.Fatalf("expected %q in CSV, got %q", want, csvBody)
		}
	}

	qrReq := withHandlerFormParams(httptest.NewRequest(http.MethodGet, "/formulieren/beheer/1/qr.png", nil), map[string]string{"formId": "1"})
	qrRec := httptest.NewRecorder()
	handler.QRCode(qrRec, qrReq)
	if qrRec.Code != http.StatusOK || qrRec.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("expected png qr, got %d %q", qrRec.Code, qrRec.Header().Get("Content-Type"))
	}
	if len(qrRec.Body.Bytes()) < 8 || string(qrRec.Body.Bytes()[:4]) != "\x89PNG" {
		t.Fatalf("expected PNG signature")
	}

	deleteReq := withHandlerFormParams(httptest.NewRequest(http.MethodPost, "/formulieren/beheer/1/delete", nil), map[string]string{"formId": "1"})
	deleteReq = deleteReq.WithContext(context.WithValue(deleteReq.Context(), middleware.UserKey, admin))
	deleteRec := httptest.NewRecorder()
	handler.Delete(deleteRec, deleteReq)
	if deleteRec.Code != http.StatusSeeOther || len(formStore.forms) != 0 || len(formStore.submissions) != 0 {
		t.Fatalf("expected form and submissions deleted, got %d forms=%d submissions=%d", deleteRec.Code, len(formStore.forms), len(formStore.submissions))
	}
}

func withHandlerFormParams(req *http.Request, params map[string]string) *http.Request {
	rctx := chi.NewRouteContext()
	for key, value := range params {
		rctx.URLParams.Add(key, value)
	}
	return req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, rctx))
}

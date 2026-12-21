package templates

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"sjb_site/internal/forms"
	"sjb_site/internal/store"
)

type AdminFormListItem struct {
	Form          store.Form
	Status        string
	ResponseCount int64
	Active        bool
}

type AdminFormListView struct {
	Forms   []AdminFormListItem
	IsAdmin bool
}

type AdminFormEditorView struct {
	Form          store.Form
	IsNew         bool
	SchemaJSON    string
	ResponseCount int64
	FillURL       string
	ErrorMessage  string
	Saved         bool
	IsAdmin       bool
}

type AdminFormResponseAnswer struct {
	FieldID string
	Label   string
	Value   string
}

type AdminFormResponseItem struct {
	Submission     store.FormSubmission
	RespondentType string
	Email          string
	Phone          string
	CreatedAt      string
	Answers        []AdminFormResponseAnswer
}

type AdminFormResponsesView struct {
	Form        store.Form
	Items       []AdminFormResponseItem
	Total       int
	TotalAll    int
	SearchQuery string
	IsAdmin     bool
	ExportURL   string
	EditURL     string
}

func truncateResponseText(value string, max int) string {
	if max <= 3 {
		return value
	}
	runes := []rune(strings.Join(strings.Fields(value), " "))
	if len(runes) <= max {
		return string(runes)
	}
	return string(runes[:max-3]) + "..."
}

func formResponsesCountLabel(view AdminFormResponsesView) string {
	if view.SearchQuery != "" {
		if view.Total == 1 {
			return fmt.Sprintf("1 van %d reacties", view.TotalAll)
		}
		return fmt.Sprintf("%d van %d reacties", view.Total, view.TotalAll)
	}
	if view.Total == 1 {
		return "1 reactie"
	}
	return fmt.Sprintf("%d reacties", view.Total)
}

type FormFillView struct {
	Form            store.Form
	Schema          forms.Schema
	Values          map[string][]string
	RespondentName  string
	RespondentEmail string
	RespondentPhone string
	Errors          map[string]string
	ErrorMessages   []string
	IsExternal      bool
	ActionURL       string
}

func FormStatusLabel(form store.Form, now time.Time) string {
	if !form.Published {
		return "Concept"
	}
	if !form.StartsAt.IsZero() && now.Before(form.StartsAt) {
		return "Gepland"
	}
	if !form.EndsAt.IsZero() && !now.Before(form.EndsAt) {
		return "Verlopen"
	}
	return "Actief"
}

func FormIsActive(form store.Form, now time.Time) bool {
	if !form.Published {
		return false
	}
	if !form.StartsAt.IsZero() && now.Before(form.StartsAt) {
		return false
	}
	if !form.EndsAt.IsZero() && !now.Before(form.EndsAt) {
		return false
	}
	return true
}

func formDateTimeInput(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Format("2006-01-02T15:04")
}

func formDateTimeDisplay(t time.Time) string {
	if t.IsZero() {
		return "-"
	}
	return t.Format("02-01-2006 15:04")
}

func formPeriodLabel(form store.Form) string {
	return fmt.Sprintf("%s t/m %s", formDateTimeDisplay(form.StartsAt), formDateTimeDisplay(form.EndsAt))
}

func formAnswerValues(view FormFillView, fieldID string) []string {
	if view.Values == nil {
		return nil
	}
	return view.Values[fieldID]
}

func formFirstValue(view FormFillView, fieldID string) string {
	values := formAnswerValues(view, fieldID)
	if len(values) > 0 {
		return values[0]
	}
	return ""
}

func formHasAnswer(view FormFillView, fieldID string, value string) bool {
	return slices.Contains(formAnswerValues(view, fieldID), value)
}

func formFieldError(view FormFillView, fieldID string) string {
	if view.Errors == nil {
		return ""
	}
	return view.Errors[fieldID]
}

func formFieldVisible(view FormFillView, index int) bool {
	return forms.IsFieldVisible(view.Schema, index, view.Values)
}

func formConditionsJSON(field forms.Field) string {
	if len(field.Conditions) == 0 {
		return "[]"
	}
	bytes, err := json.Marshal(field.Conditions)
	if err != nil {
		return "[]"
	}
	return string(bytes)
}

func formFieldName(fieldID string) string {
	return "field_" + fieldID
}

func formExternalFieldError(view FormFillView, key string) string {
	if view.Errors == nil {
		return ""
	}
	return view.Errors[key]
}

func formsResponseSummary(item AdminFormResponseItem) string {
	parts := []string{item.RespondentType}
	if item.Email != "" {
		parts = append(parts, item.Email)
	}
	if item.Phone != "" {
		parts = append(parts, item.Phone)
	}
	return strings.Join(parts, " · ")
}

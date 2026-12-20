package forms

import (
	"net/url"
	"strings"
	"testing"
)

func validSchema() Schema {
	return Schema{Fields: []Field{
		{ID: "f_intro", Type: FieldTextBlock, Label: "Welkom", Description: "Lees dit eerst."},
		{ID: "f_yesno", Type: FieldRadio, Label: "Kom je?", Required: true, Options: []Option{{ID: "o_yes", Label: "Ja"}, {ID: "o_no", Label: "Nee"}}},
		{ID: "f_diet", Type: FieldShortText, Label: "Dieetwensen", Conditions: []Condition{{FieldID: "f_yesno", Operator: OperatorEquals, Value: "o_yes"}}},
		{ID: "f_extra", Type: FieldMulti, Label: "Extra's", Options: []Option{{ID: "o_a", Label: "A"}, {ID: "o_b", Label: "B"}}, Conditions: []Condition{{FieldID: "f_yesno", Operator: OperatorEquals, Value: "o_yes"}}},
		{ID: "f_note", Type: FieldLongText, Label: "Opmerking"},
	}}
}

func TestValidateSchemaAcceptsValidSchema(t *testing.T) {
	if err := ValidateSchema(validSchema()); err != nil {
		t.Fatalf("expected valid schema, got %v", err)
	}
}

func TestValidateSchemaRejectsInvalidSchemas(t *testing.T) {
	cases := []struct {
		name   string
		schema Schema
		want   string
	}{
		{"empty", Schema{}, "minimaal één veld"},
		{"bad type", Schema{Fields: []Field{{ID: "f_1", Type: "unknown", Label: "Vraag"}}}, "geldig veldtype"},
		{"empty label", Schema{Fields: []Field{{ID: "f_1", Type: FieldShortText, Label: " "}}}, "label"},
		{"duplicate id", Schema{Fields: []Field{{ID: "f_1", Type: FieldShortText, Label: "A"}, {ID: "f_1", Type: FieldShortText, Label: "B"}}}, "dubbele ID"},
		{"choice without options", Schema{Fields: []Field{{ID: "f_1", Type: FieldRadio, Label: "A"}}}, "minimaal één optie"},
		{"condition reference later", Schema{Fields: []Field{
			{ID: "f_1", Type: FieldShortText, Label: "A", Conditions: []Condition{{FieldID: "f_2", Operator: OperatorAnswered}}},
			{ID: "f_2", Type: FieldShortText, Label: "B"},
		}}, "eerdere vraag"},
		{"condition bad operator", Schema{Fields: []Field{
			{ID: "f_1", Type: FieldRadio, Label: "A", Options: []Option{{ID: "o_1", Label: "1"}}},
			{ID: "f_2", Type: FieldShortText, Label: "B", Conditions: []Condition{{FieldID: "f_1", Operator: OperatorContains, Value: "o_1"}}},
		}}, "geldige voorwaarde"},
		{"condition bad option", Schema{Fields: []Field{
			{ID: "f_1", Type: FieldRadio, Label: "A", Options: []Option{{ID: "o_1", Label: "1"}}},
			{ID: "f_2", Type: FieldShortText, Label: "B", Conditions: []Condition{{FieldID: "f_1", Operator: OperatorEquals, Value: "o_missing"}}},
		}}, "geldige optie"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateSchema(tc.schema)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("expected error containing %q, got %v", tc.want, err)
			}
		})
	}
}

func TestParseSchemaRejectsUnknownFieldsAndTrailingData(t *testing.T) {
	if _, err := ParseSchema(`{"fields":[{"id":"f_1","type":"short_text","label":"A","bogus":true}]}`); err == nil {
		t.Fatalf("expected unknown field to be rejected")
	}
	if _, err := ParseSchema(`{"fields":[]} {"fields":[]}`); err == nil {
		t.Fatalf("expected trailing JSON to be rejected")
	}
}

func TestBuildAnswersHandlesConditionsAndRequiredFields(t *testing.T) {
	schema := validSchema()

	values := url.Values{
		"field_f_yesno": {"o_no"},
		"field_f_extra": {"o_a"},
	}
	answers, validationErr := BuildAnswers(schema, values)
	if validationErr != nil {
		t.Fatalf("expected no validation error, got %v", validationErr)
	}
	if len(answers["f_yesno"]) != 1 || answers["f_yesno"][0] != "o_no" {
		t.Fatalf("unexpected radio answer: %+v", answers)
	}
	if _, ok := answers["f_extra"]; ok {
		t.Fatalf("expected hidden conditional field answer to be ignored: %+v", answers)
	}
	if _, ok := answers["f_diet"]; ok {
		t.Fatalf("expected unconditional diet question to be omitted: %+v", answers)
	}

	values = url.Values{
		"field_f_yesno": {"o_yes"},
		"field_f_diet":  {"Vegetarisch"},
		"field_f_extra": {"o_b", "o_a"},
	}
	answers, validationErr = BuildAnswers(schema, values)
	if validationErr != nil {
		t.Fatalf("expected no validation error, got %v", validationErr)
	}
	if got := FormatAnswer(schema.Fields[2], answers["f_diet"]); got != "Vegetarisch" {
		t.Fatalf("unexpected diet answer %q", got)
	}
	if got := FormatAnswer(schema.Fields[3], answers["f_extra"]); got != "A, B" {
		t.Fatalf("expected option labels in schema order, got %q", got)
	}
}

func TestBuildAnswersRejectsMissingRequiredAndInvalidChoices(t *testing.T) {
	schema := validSchema()
	_, validationErr := BuildAnswers(schema, url.Values{})
	if validationErr == nil || validationErr.Fields["f_yesno"] == "" {
		t.Fatalf("expected required error for f_yesno, got %v", validationErr)
	}

	values := url.Values{
		"field_f_yesno": {"o_invalid"},
	}
	_, validationErr = BuildAnswers(schema, values)
	if validationErr == nil || validationErr.Fields["f_yesno"] == "" {
		t.Fatalf("expected invalid option error, got %v", validationErr)
	}

	values = url.Values{
		"field_f_yesno": {"o_yes"},
		"field_f_extra": {"o_invalid"},
	}
	_, validationErr = BuildAnswers(schema, values)
	if validationErr == nil || validationErr.Fields["f_extra"] == "" {
		t.Fatalf("expected invalid multi option error, got %v", validationErr)
	}
}

func TestFormatAnswerHandlesTextAndMissingOptions(t *testing.T) {
	field := Field{ID: "f_1", Type: FieldRadio, Label: "Kleur", Options: []Option{{ID: "o_rood", Label: "Rood"}}}
	if got := FormatAnswer(field, []string{"o_rood"}); got != "Rood" {
		t.Fatalf("expected option label, got %q", got)
	}
	if got := FormatAnswer(field, []string{"o_verwijderd"}); got != "o_verwijderd" {
		t.Fatalf("expected raw value for removed option, got %q", got)
	}
	if got := FormatAnswer(Field{Type: FieldLongText}, []string{"regel 1", "regel 2"}); got != "regel 1\nregel 2" {
		t.Fatalf("expected newline joined text, got %q", got)
	}
}

func TestNormalizeContactDetails(t *testing.T) {
	email, err := NormalizeEmail("  Sanne.Bakker@Example.COM ")
	if err != nil || email != "sanne.bakker@example.com" {
		t.Fatalf("unexpected normalized email %q, err=%v", email, err)
	}
	if _, err := NormalizeEmail("geen-email"); err == nil {
		t.Fatalf("expected invalid email error")
	}

	for raw, want := range map[string]string{
		"06-11000005":      "31611000005",
		"+31 6 11000005":   "31611000005",
		"0031 6 11000005":  "31611000005",
		"(06) 11 00 00 05": "31611000005",
	} {
		got, err := NormalizePhone(raw)
		if err != nil || got != want {
			t.Fatalf("NormalizePhone(%q) = %q, %v; want %q", raw, got, err, want)
		}
	}
	if _, err := NormalizePhone("abc"); err == nil {
		t.Fatalf("expected invalid phone error")
	}
}

func TestSafeCSVCellNeutralizesFormulas(t *testing.T) {
	for _, input := range []string{"=1+1", "+cmd", "-2", "@SUM(A1)", "  =HYPERLINK(\"x\")"} {
		if got := SafeCSVCell(input); !strings.HasPrefix(got, "'") {
			t.Fatalf("expected formula %q to be prefixed, got %q", input, got)
		}
	}
	if got := SafeCSVCell("gewone tekst"); got != "gewone tekst" {
		t.Fatalf("expected normal text unchanged, got %q", got)
	}
}

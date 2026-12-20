package forms

import (
	"net/url"
	"strings"
	"unicode/utf8"
)

const (
	MaxShortTextLength = 500
	MaxLongTextLength  = 10000
)

type AnswerValidationError struct {
	Fields   map[string]string
	Messages []string
}

func (e *AnswerValidationError) Error() string {
	if e == nil {
		return ""
	}
	return strings.Join(e.Messages, " ")
}

func (e *AnswerValidationError) Add(fieldID string, message string) {
	if e.Fields == nil {
		e.Fields = map[string]string{}
	}
	e.Fields[fieldID] = message
	e.Messages = append(e.Messages, message)
}

func conditionMatches(condition Condition, refField Field, answers map[string][]string) bool {
	values := nonEmptyValues(answers[condition.FieldID])
	answered := len(values) > 0
	switch condition.Operator {
	case OperatorAnswered:
		return answered
	case OperatorNotAnswered:
		return !answered
	case OperatorEquals, OperatorContains:
		for _, value := range values {
			if value == condition.Value {
				return true
			}
		}
		return false
	case OperatorNotEquals, OperatorNotContains:
		for _, value := range values {
			if value == condition.Value {
				return false
			}
		}
		return true
	default:
		return false
	}
}

func nonEmptyValues(values []string) []string {
	result := make([]string, 0, len(values))
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			result = append(result, value)
		}
	}
	return result
}

func IsFieldVisible(schema Schema, fieldIndex int, answers map[string][]string) bool {
	if fieldIndex < 0 || fieldIndex >= len(schema.Fields) {
		return false
	}
	field := schema.Fields[fieldIndex]
	for _, condition := range field.Conditions {
		refIndex := findFieldIndex(schema, condition.FieldID)
		if refIndex < 0 {
			return false
		}
		if !conditionMatches(condition, schema.Fields[refIndex], answers) {
			return false
		}
	}
	return true
}

func BuildAnswers(schema Schema, values url.Values) (map[string][]string, *AnswerValidationError) {
	answers := map[string][]string{}
	answerError := &AnswerValidationError{Fields: map[string]string{}}

	for index, field := range schema.Fields {
		if !IsAnswerableFieldType(field.Type) {
			continue
		}
		if !IsFieldVisible(schema, index, answers) {
			continue
		}

		key := "field_" + field.ID
		label := strings.TrimSpace(field.Label)
		if label == "" {
			label = "vraag"
		}

		switch field.Type {
		case FieldShortText, FieldLongText:
			value := strings.TrimSpace(values.Get(key))
			maxLength := MaxShortTextLength
			if field.Type == FieldLongText {
				maxLength = MaxLongTextLength
			}
			if utf8.RuneCountInString(value) > maxLength {
				answerError.Add(field.ID, "Het antwoord bij “"+label+"” mag maximaal "+itoa(maxLength)+" tekens bevatten.")
				continue
			}
			if field.Required && value == "" {
				answerError.Add(field.ID, "Vul een antwoord in bij “"+label+"”.")
				continue
			}
			if value != "" {
				answers[field.ID] = []string{value}
			}
		case FieldRadio:
			value := strings.TrimSpace(values.Get(key))
			if value == "" {
				if field.Required {
					answerError.Add(field.ID, "Kies een optie bij “"+label+"”.")
				}
				continue
			}
			if findOption(field, value) == nil {
				answerError.Add(field.ID, "Kies een geldige optie bij “"+label+"”.")
				continue
			}
			answers[field.ID] = []string{value}
		case FieldMulti:
			submitted := values[key]
			allowed := map[string]bool{}
			for _, option := range field.Options {
				allowed[option.ID] = true
			}
			selected := make([]string, 0, len(field.Options))
			invalid := false
			for _, option := range field.Options {
				for _, value := range submitted {
					if strings.TrimSpace(value) == option.ID {
						selected = append(selected, option.ID)
						break
					}
				}
			}
			for _, value := range submitted {
				trimmed := strings.TrimSpace(value)
				if trimmed != "" && !allowed[trimmed] {
					invalid = true
				}
			}
			if invalid {
				answerError.Add(field.ID, "Kies geldige opties bij “"+label+"”.")
				continue
			}
			if field.Required && len(selected) == 0 {
				answerError.Add(field.ID, "Kies minimaal één optie bij “"+label+"”.")
				continue
			}
			if len(selected) > 0 {
				answers[field.ID] = selected
			}
		}
	}

	if len(answerError.Messages) > 0 {
		return answers, answerError
	}
	return answers, nil
}

func itoa(value int) string {
	if value == 0 {
		return "0"
	}
	digits := ""
	for value > 0 {
		digits = string(rune('0'+value%10)) + digits
		value /= 10
	}
	return digits
}

func FormatAnswer(field Field, values []string) string {
	values = nonEmptyValues(values)
	if len(values) == 0 {
		return ""
	}
	if field.Type == FieldRadio || field.Type == FieldMulti {
		labels := make([]string, 0, len(values))
		for _, value := range values {
			if option := findOption(field, value); option != nil {
				labels = append(labels, option.Label)
			} else {
				labels = append(labels, value)
			}
		}
		return strings.Join(labels, ", ")
	}
	return strings.Join(values, "\n")
}

func FieldOptionLabel(field Field, value string) string {
	if option := findOption(field, value); option != nil {
		return option.Label
	}
	return value
}

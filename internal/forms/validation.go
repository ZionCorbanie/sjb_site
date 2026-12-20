package forms

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

var idPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

const (
	OperatorEquals      = "equals"
	OperatorNotEquals   = "not_equals"
	OperatorContains    = "contains"
	OperatorNotContains = "not_contains"
	OperatorAnswered    = "answered"
	OperatorNotAnswered = "not_answered"
)

func ValidOperatorForField(fieldType string, operator string) bool {
	switch operator {
	case OperatorAnswered, OperatorNotAnswered:
		return IsAnswerableFieldType(fieldType)
	case OperatorEquals, OperatorNotEquals:
		return fieldType == FieldShortText || fieldType == FieldLongText || fieldType == FieldRadio
	case OperatorContains, OperatorNotContains:
		return fieldType == FieldMulti
	default:
		return false
	}
}

func findFieldIndex(schema Schema, fieldID string) int {
	for index, field := range schema.Fields {
		if field.ID == fieldID {
			return index
		}
	}
	return -1
}

func findOption(field Field, optionID string) *Option {
	for index := range field.Options {
		if field.Options[index].ID == optionID {
			return &field.Options[index]
		}
	}
	return nil
}

func ValidateSchema(schema Schema) error {
	if len(schema.Fields) == 0 {
		return errors.New("Voeg minimaal één veld toe aan het formulier.")
	}
	if len(schema.Fields) > 150 {
		return errors.New("Een formulier mag maximaal 150 velden bevatten.")
	}

	seenFieldIDs := make(map[string]bool, len(schema.Fields))
	for index, field := range schema.Fields {
		field.ID = strings.TrimSpace(field.ID)
		if !idPattern.MatchString(field.ID) {
			return errors.New("Een veld heeft een ongeldige ID.")
		}
		if seenFieldIDs[field.ID] {
			return errors.New("Velden mogen geen dubbele ID hebben.")
		}
		seenFieldIDs[field.ID] = true

		if !ValidFieldTypes[field.Type] {
			return errors.New("Kies een geldig veldtype.")
		}
		if strings.TrimSpace(field.Label) == "" {
			return errors.New("Vul een label in voor elk veld.")
		}
		if len([]rune(field.Label)) > 255 {
			return fmt.Errorf("Het label van veld %d mag maximaal 255 tekens bevatten.", index+1)
		}
		if len([]rune(field.Description)) > 2048 {
			return fmt.Errorf("De uitleg van veld %d mag maximaal 2048 tekens bevatten.", index+1)
		}

		if field.Type == FieldTextBlock {
			field.Required = false
		}

		if field.Type == FieldRadio || field.Type == FieldMulti {
			if len(field.Options) == 0 {
				return fmt.Errorf("Voeg minimaal één optie toe aan keuzevraag “%s”.", strings.TrimSpace(field.Label))
			}
			if len(field.Options) > 100 {
				return fmt.Errorf("Keuzevraag “%s” mag maximaal 100 opties bevatten.", strings.TrimSpace(field.Label))
			}
			seenOptions := make(map[string]bool, len(field.Options))
			for _, option := range field.Options {
				if !idPattern.MatchString(strings.TrimSpace(option.ID)) {
					return fmt.Errorf("Een optie van “%s” heeft een ongeldige ID.", strings.TrimSpace(field.Label))
				}
				if seenOptions[option.ID] {
					return fmt.Errorf("Opties van “%s” mogen geen dubbele ID hebben.", strings.TrimSpace(field.Label))
				}
				seenOptions[option.ID] = true
				if strings.TrimSpace(option.Label) == "" {
					return fmt.Errorf("Vul een label in voor elke optie van “%s”.", strings.TrimSpace(field.Label))
				}
				if len([]rune(option.Label)) > 255 {
					return fmt.Errorf("Een optielabel van “%s” mag maximaal 255 tekens bevatten.", strings.TrimSpace(field.Label))
				}
			}
		} else if len(field.Options) > 0 {
			return fmt.Errorf("Veld “%s” mag geen keuzeopties hebben.", strings.TrimSpace(field.Label))
		}

		if len(field.Conditions) > 20 {
			return fmt.Errorf("Veld “%s” mag maximaal 20 voorwaarden hebben.", strings.TrimSpace(field.Label))
		}
		for _, condition := range field.Conditions {
			refIndex := findFieldIndex(schema, condition.FieldID)
			if refIndex < 0 || refIndex >= index {
				return fmt.Errorf("Een voorwaarde van “%s” moet verwijzen naar een eerdere vraag.", strings.TrimSpace(field.Label))
			}
			refField := schema.Fields[refIndex]
			if !IsAnswerableFieldType(refField.Type) {
				return fmt.Errorf("Een voorwaarde van “%s” moet verwijzen naar een vraag met antwoord.", strings.TrimSpace(field.Label))
			}
			if !ValidOperatorForField(refField.Type, condition.Operator) {
				return fmt.Errorf("Kies een geldige voorwaarde voor “%s”.", strings.TrimSpace(field.Label))
			}
			if condition.Operator != OperatorAnswered && condition.Operator != OperatorNotAnswered {
				if strings.TrimSpace(condition.Value) == "" {
					return fmt.Errorf("Kies een waarde voor de voorwaarde van “%s”.", strings.TrimSpace(field.Label))
				}
				if refField.Type == FieldRadio || refField.Type == FieldMulti {
					if findOption(refField, condition.Value) == nil {
						return fmt.Errorf("Kies een geldige optie in de voorwaarde van “%s”.", strings.TrimSpace(field.Label))
					}
				}
			}
		}
	}
	return nil
}

package forms

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"strings"
)

const (
	FieldTextBlock = "text_block"
	FieldShortText = "short_text"
	FieldLongText  = "long_text"
	FieldRadio     = "radio"
	FieldMulti     = "multi_select"
)

var ValidFieldTypes = map[string]bool{
	FieldTextBlock: true,
	FieldShortText: true,
	FieldLongText:  true,
	FieldRadio:     true,
	FieldMulti:     true,
}

type Schema struct {
	Fields []Field `json:"fields"`
}

type Field struct {
	ID          string      `json:"id"`
	Type        string      `json:"type"`
	Label       string      `json:"label"`
	Description string      `json:"description,omitempty"`
	Required    bool        `json:"required,omitempty"`
	Options     []Option    `json:"options,omitempty"`
	Conditions  []Condition `json:"conditions,omitempty"`
}

type Option struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

type Condition struct {
	FieldID  string `json:"field_id"`
	Operator string `json:"operator"`
	Value    string `json:"value,omitempty"`
}

func NewID(prefix string) string {
	bytes := make([]byte, 16)
	if _, err := rand.Read(bytes); err != nil {
		return prefix + "fallback"
	}
	return prefix + hex.EncodeToString(bytes)
}

func ParseSchema(raw string) (Schema, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return Schema{}, nil
	}
	var schema Schema
	decoder := json.NewDecoder(strings.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&schema); err != nil {
		return Schema{}, errors.New("Het formulierenschema is ongeldig.")
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		return Schema{}, errors.New("Het formulierenschema is ongeldig.")
	}
	return schema, nil
}

func MarshalSchema(schema Schema) (string, error) {
	if schema.Fields == nil {
		schema.Fields = []Field{}
	}
	bytes, err := json.Marshal(schema)
	if err != nil {
		return "", err
	}
	return string(bytes), nil
}

func ParseAnswers(raw string) (map[string][]string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return map[string][]string{}, nil
	}
	var answers map[string][]string
	if err := json.Unmarshal([]byte(raw), &answers); err != nil {
		return nil, err
	}
	if answers == nil {
		answers = map[string][]string{}
	}
	return answers, nil
}

func MarshalAnswers(answers map[string][]string) (string, error) {
	if answers == nil {
		answers = map[string][]string{}
	}
	bytes, err := json.Marshal(answers)
	if err != nil {
		return "", err
	}
	return string(bytes), nil
}

func IsAnswerableFieldType(fieldType string) bool {
	switch fieldType {
	case FieldShortText, FieldLongText, FieldRadio, FieldMulti:
		return true
	default:
		return false
	}
}

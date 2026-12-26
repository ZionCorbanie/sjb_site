// Package address contains the structured address fields used for members and
// houses, plus helpers to normalize, validate and render them.
package address

import (
	"errors"
	"net/http"
	"strings"
)

const (
	FieldPostalCode  = "postal_code"
	FieldStreet      = "street"
	FieldHouseNumber = "house_number"
)

// Address is the structured Dutch address used to geocode members and houses.
type Address struct {
	PostalCode  string
	Street      string
	HouseNumber string
}

// FromFields normalizes the separate form/database fields.
func FromFields(postalCode, street, houseNumber string) Address {
	return Address{
		PostalCode:  NormalizePostalCode(postalCode),
		Street:      strings.TrimSpace(street),
		HouseNumber: strings.TrimSpace(houseNumber),
	}
}

// NormalizePostalCode trims, uppercases and formats a Dutch postcode with a
// single space between the digits and letters ("2611ab" -> "2611 AB").
func NormalizePostalCode(raw string) string {
	cleaned := strings.ToUpper(strings.Join(strings.Fields(raw), ""))
	if len(cleaned) == 6 {
		return cleaned[:4] + " " + cleaned[4:]
	}
	return cleaned
}

// Empty reports whether all fields are empty.
func (a Address) Empty() bool {
	return a.PostalCode == "" && a.Street == "" && a.HouseNumber == ""
}

// Complete reports whether all three fields are filled.
func (a Address) Complete() bool {
	return a.PostalCode != "" && a.Street != "" && a.HouseNumber != ""
}

// Validate rejects incomplete or overly long addresses. An empty address is
// allowed so members and houses can omit their address.
func (a Address) Validate() error {
	if a.Empty() {
		return nil
	}
	if len([]rune(a.PostalCode)) > 16 {
		return errors.New("De postcode mag maximaal 16 tekens bevatten.")
	}
	if len([]rune(a.Street)) > 255 {
		return errors.New("De straatnaam mag maximaal 255 tekens bevatten.")
	}
	if len([]rune(a.HouseNumber)) > 32 {
		return errors.New("Het huisnummer mag maximaal 32 tekens bevatten.")
	}
	if !a.Complete() {
		return errors.New("Vul postcode, straatnaam en huisnummer in.")
	}
	return nil
}

// String renders the structured address as "Straat huisnummer, postcode".
func (a Address) String() string {
	streetLine := strings.TrimSpace(strings.TrimSpace(a.Street) + " " + strings.TrimSpace(a.HouseNumber))
	parts := make([]string, 0, 2)
	if streetLine != "" {
		parts = append(parts, streetLine)
	}
	if postalCode := strings.TrimSpace(a.PostalCode); postalCode != "" {
		parts = append(parts, postalCode)
	}
	return strings.Join(parts, ", ")
}

// Format returns the structured address when one of its fields is present, and
// otherwise falls back to the legacy free-text address.
func Format(postalCode, street, houseNumber, legacy string) string {
	structured := FromFields(postalCode, street, houseNumber)
	if !structured.Empty() {
		return structured.String()
	}
	return strings.TrimSpace(legacy)
}

// FromRequest reads the structured address fields from a parsed form. The
// boolean reports whether any structured address field was part of the form;
// this allows updates to distinguish "leave unchanged" from "clear address".
func FromRequest(r *http.Request) (Address, bool) {
	present := false
	for _, key := range []string{FieldPostalCode, FieldStreet, FieldHouseNumber} {
		if _, ok := FormValue(r, key); ok {
			present = true
		}
	}
	if !present {
		return Address{}, false
	}
	return FromFields(
		formFirstValue(r, FieldPostalCode),
		formFirstValue(r, FieldStreet),
		formFirstValue(r, FieldHouseNumber),
	), true
}

// FormValue returns the first value for a form field and whether the field is
// present at all in the URL, form or multipart body.
func FormValue(r *http.Request, key string) (string, bool) {
	values, ok := formValues(r, key)
	if !ok || len(values) == 0 {
		return "", ok
	}
	return values[0], true
}

func formFirstValue(r *http.Request, key string) string {
	value, _ := FormValue(r, key)
	return value
}

func formValues(r *http.Request, key string) ([]string, bool) {
	if r == nil {
		return nil, false
	}
	if values, ok := r.Form[key]; ok {
		return values, true
	}
	if values, ok := r.PostForm[key]; ok {
		return values, true
	}
	if r.MultipartForm != nil {
		if values, ok := r.MultipartForm.Value[key]; ok {
			return values, true
		}
	}
	return nil, false
}

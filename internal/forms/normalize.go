package forms

import (
	"errors"
	"net/mail"
	"strings"
	"unicode"
)

func NormalizeEmail(raw string) (string, error) {
	email := strings.ToLower(strings.TrimSpace(raw))
	if email == "" || len([]rune(email)) > 255 {
		return "", errors.New("Vul een geldig e-mailadres in.")
	}
	parsed, err := mail.ParseAddress(email)
	if err != nil || parsed.Address != email {
		return "", errors.New("Vul een geldig e-mailadres in.")
	}
	return email, nil
}

func NormalizePhone(raw string) (string, error) {
	digits := make([]rune, 0, 16)
	for _, r := range strings.TrimSpace(raw) {
		if unicode.IsDigit(r) {
			digits = append(digits, r)
		} else if r != '+' && r != '-' && r != ' ' && r != '(' && r != ')' && r != '.' {
			return "", errors.New("Vul een geldig telefoonnummer in.")
		}
	}
	number := string(digits)
	if strings.HasPrefix(number, "0031") {
		number = number[2:]
	} else if strings.HasPrefix(number, "06") {
		number = "31" + number[1:]
	}
	if len(number) < 6 || len(number) > 15 {
		return "", errors.New("Vul een geldig telefoonnummer in.")
	}
	return number, nil
}

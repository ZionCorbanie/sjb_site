package format

import "fmt"

// CentsDecimal formats cents as a decimal with a comma, suitable for Dutch
// spreadsheets and CSV files (for example 1234 -> "12,34").
func CentsDecimal(cents int64) string {
	sign := ""
	if cents < 0 {
		sign = "-"
		cents = -cents
	}
	return fmt.Sprintf("%s%d,%02d", sign, cents/100, cents%100)
}

// EuroCents formats cents as a Dutch euro amount with thousands separators
// (for example 123456 -> "€ 1.234,56").
func EuroCents(cents int64) string {
	sign := ""
	if cents < 0 {
		sign = "-"
		cents = -cents
	}
	whole := fmt.Sprintf("%d", cents/100)
	var grouped string
	for i, digit := range whole {
		if i > 0 && (len(whole)-i)%3 == 0 {
			grouped += "."
		}
		grouped += string(digit)
	}
	return fmt.Sprintf("%s€ %s,%02d", sign, grouped, cents%100)
}

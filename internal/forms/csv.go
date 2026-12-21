package forms

import "sjb_site/internal/format"

// SafeCSVCell prevents spreadsheet formula injection when exporting
// user-controlled text to CSV files.
func SafeCSVCell(value string) string {
	return format.SafeCSVCell(value)
}

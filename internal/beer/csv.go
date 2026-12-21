package beer

import (
	"encoding/csv"
	"io"
	"strconv"
	"strings"
	"time"

	"sjb_site/internal/format"
	"sjb_site/internal/store"
)

// WriteTransactionsCSV writes an Excel-friendly CSV (UTF-8 BOM, semicolon
// separator, Dutch decimal comma) with the full transaction history.
func WriteTransactionsCSV(w io.Writer, transactions []store.BeerTransaction) error {
	if _, err := w.Write([]byte{0xEF, 0xBB, 0xBF}); err != nil {
		return err
	}
	writer := csv.NewWriter(w)
	writer.Comma = ';'
	writer.UseCRLF = true

	if err := writer.Write([]string{
		"Kassadag", "Besteld op", "Artikel", "Aantal", "Prijs per stuk", "Bedrag",
	}); err != nil {
		return err
	}
	for _, transaction := range transactions {
		orderedAt := ""
		if !transaction.OrderedAt.IsZero() {
			orderedAt = transaction.OrderedAt.In(Amsterdam()).Format("02-01-2006 15:04")
		}
		row := []string{
			NormalizeDate(transaction.BusinessDate).Format("02-01-2006"),
			orderedAt,
			format.SafeCSVCell(transaction.ArticleName),
			strconv.Itoa(transaction.Quantity),
			format.CentsDecimal(transaction.SinglePriceCents),
			format.CentsDecimal(transaction.AmountCents),
		}
		if err := writer.Write(row); err != nil {
			return err
		}
	}
	writer.Flush()
	return writer.Error()
}

// CSVFilename builds a safe download filename for a selected account and
// period.
func CSVFilename(identifier string, from time.Time, to time.Time) string {
	var builder strings.Builder
	for _, r := range strings.ToLower(identifier) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			builder.WriteRune(r)
		case r == ' ' || r == '-' || r == '_':
			if builder.Len() > 0 && !strings.HasSuffix(builder.String(), "-") {
				builder.WriteByte('-')
			}
		}
	}
	slug := strings.Trim(builder.String(), "-")
	if slug == "" {
		slug = "account"
	}
	return "beer-" + slug + "-" + FormatDate(from) + "-tot-" + FormatDate(to) + ".csv"
}

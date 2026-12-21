package beer

import (
	"bytes"
	"encoding/csv"
	"strings"
	"testing"
	"time"

	"sjb_site/internal/store"
)

func TestWriteTransactionsCSVExcelFriendlyAndSafe(t *testing.T) {
	loc := Amsterdam()
	transactions := []store.BeerTransaction{
		{
			BusinessDate:     time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC),
			OrderedAt:        time.Date(2026, 12, 20, 22, 15, 0, 0, loc),
			ArticleName:      "Bier van de tap",
			Quantity:         2,
			SinglePriceCents: 325,
			AmountCents:      650,
		},
		{
			BusinessDate:     time.Date(2026, 12, 19, 0, 0, 0, 0, time.UTC),
			ArticleName:      "=SUM(A1:A2)",
			Quantity:         1,
			SinglePriceCents: -123,
			AmountCents:      -123,
		},
	}

	var buf bytes.Buffer
	if err := WriteTransactionsCSV(&buf, transactions); err != nil {
		t.Fatalf("WriteTransactionsCSV: %v", err)
	}

	raw := buf.Bytes()
	if len(raw) < 3 || raw[0] != 0xEF || raw[1] != 0xBB || raw[2] != 0xBF {
		t.Fatalf("expected UTF-8 BOM at start, got % x", raw[:min(3, len(raw))])
	}
	content := string(raw[3:])
	if !strings.Contains(content, "\r\n") {
		t.Fatalf("expected CRLF line endings, got %q", content)
	}
	if strings.Contains(strings.ReplaceAll(content, "\r\n", ""), "\n") {
		t.Fatalf("expected only CRLF line endings")
	}

	reader := csv.NewReader(strings.NewReader(content))
	reader.Comma = ';'
	records, err := reader.ReadAll()
	if err != nil {
		t.Fatalf("parse CSV: %v", err)
	}
	if len(records) != 3 {
		t.Fatalf("expected header + 2 rows, got %d records: %#v", len(records), records)
	}
	wantHeader := []string{"Kassadag", "Besteld op", "Artikel", "Aantal", "Prijs per stuk", "Bedrag"}
	for i := range wantHeader {
		if records[0][i] != wantHeader[i] {
			t.Fatalf("header[%d] = %q, want %q", i, records[0][i], wantHeader[i])
		}
	}
	wantRow := []string{"20-12-2026", "20-12-2026 22:15", "Bier van de tap", "2", "3,25", "6,50"}
	for i := range wantRow {
		if records[1][i] != wantRow[i] {
			t.Fatalf("row[%d] = %q, want %q", i, records[1][i], wantRow[i])
		}
	}
	if records[2][0] != "19-12-2026" || records[2][1] != "" || records[2][2] != "'=SUM(A1:A2)" || records[2][4] != "-1,23" || records[2][5] != "-1,23" {
		t.Fatalf("unexpected second row: %#v", records[2])
	}
}

func TestWriteTransactionsCSVQuotesSemicolonsAndQuotes(t *testing.T) {
	transactions := []store.BeerTransaction{{
		BusinessDate: time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC),
		ArticleName:  `Speciaal; "dubbel"`,
		Quantity:     1,
		AmountCents:  100,
	}}
	var buf bytes.Buffer
	if err := WriteTransactionsCSV(&buf, transactions); err != nil {
		t.Fatalf("WriteTransactionsCSV: %v", err)
	}
	reader := csv.NewReader(bytes.NewReader(buf.Bytes()[3:]))
	reader.Comma = ';'
	records, err := reader.ReadAll()
	if err != nil {
		t.Fatalf("parse CSV: %v", err)
	}
	if records[1][2] != `Speciaal; "dubbel"` {
		t.Fatalf("unexpected quoted article: %q", records[1][2])
	}
}

func TestWriteTransactionsCSVEmptyStillWritesHeader(t *testing.T) {
	var buf bytes.Buffer
	if err := WriteTransactionsCSV(&buf, nil); err != nil {
		t.Fatalf("WriteTransactionsCSV: %v", err)
	}
	content := string(buf.Bytes()[3:])
	if !strings.Contains(content, "Kassadag;Besteld op;Artikel;Aantal;Prijs per stuk;Bedrag\r\n") {
		t.Fatalf("unexpected CSV header: %q", content)
	}
}

func TestCSVFilenameSanitizesIdentifier(t *testing.T) {
	from := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	to := time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC)

	cases := []struct {
		identifier string
		want       string
	}{
		{"daan.visser", "beer-daanvisser-2026-12-01-tot-2026-12-31.csv"},
		{"Groep 5 — Com Activiteiten", "beer-groep-5-com-activiteiten-2026-12-01-tot-2026-12-31.csv"},
		{"  Mijn_Leuke--Groep  ", "beer-mijn-leuke-groep-2026-12-01-tot-2026-12-31.csv"},
		{"../../etc/passwd", "beer-etcpasswd-2026-12-01-tot-2026-12-31.csv"},
		{"!!!", "beer-account-2026-12-01-tot-2026-12-31.csv"},
		{"", "beer-account-2026-12-01-tot-2026-12-31.csv"},
	}
	for _, tc := range cases {
		if got := CSVFilename(tc.identifier, from, to); got != tc.want {
			t.Fatalf("CSVFilename(%q) = %q, want %q", tc.identifier, got, tc.want)
		}
	}
}

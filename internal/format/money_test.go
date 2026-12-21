package format

import "testing"

func TestCentsDecimal(t *testing.T) {
	cases := []struct {
		cents int64
		want  string
	}{
		{cents: 0, want: "0,00"},
		{cents: 5, want: "0,05"},
		{cents: 50, want: "0,50"},
		{cents: 100, want: "1,00"},
		{cents: 1234, want: "12,34"},
		{cents: -5, want: "-0,05"},
		{cents: -250, want: "-2,50"},
		{cents: 123456789, want: "1234567,89"},
	}
	for _, tc := range cases {
		if got := CentsDecimal(tc.cents); got != tc.want {
			t.Fatalf("CentsDecimal(%d) = %q, want %q", tc.cents, got, tc.want)
		}
	}
}

func TestEuroCents(t *testing.T) {
	cases := []struct {
		cents int64
		want  string
	}{
		{cents: 0, want: "€ 0,00"},
		{cents: 5, want: "€ 0,05"},
		{cents: 250, want: "€ 2,50"},
		{cents: 1234, want: "€ 12,34"},
		{cents: 99999, want: "€ 999,99"},
		{cents: 100000, want: "€ 1.000,00"},
		{cents: 123456, want: "€ 1.234,56"},
		{cents: 1000000, want: "€ 10.000,00"},
		{cents: 123456789, want: "€ 1.234.567,89"},
		{cents: -5, want: "-€ 0,05"},
		{cents: -250, want: "-€ 2,50"},
		{cents: -123456, want: "-€ 1.234,56"},
	}
	for _, tc := range cases {
		if got := EuroCents(tc.cents); got != tc.want {
			t.Fatalf("EuroCents(%d) = %q, want %q", tc.cents, got, tc.want)
		}
	}
}

func TestSafeCSVCell(t *testing.T) {
	cases := []struct {
		name  string
		value string
		want  string
	}{
		{name: "empty", value: "", want: ""},
		{name: "plain", value: "Pils", want: "Pils"},
		{name: "equals formula", value: "=SUM(A1:A2)", want: "'=SUM(A1:A2)"},
		{name: "plus formula", value: "+1+1", want: "'+1+1"},
		{name: "minus formula", value: "-1", want: "'-1"},
		{name: "at formula", value: "@SUM(A1:A2)", want: "'@SUM(A1:A2)"},
		{name: "leading space before formula", value: " =1", want: "' =1"},
		{name: "leading tab before formula", value: "\t=1", want: "'\t=1"},
		{name: "leading newline before formula", value: "\n+1", want: "'\n+1"},
		{name: "only whitespace", value: "   ", want: "   "},
		{name: "equals not first", value: "a=b", want: "a=b"},
		{name: "minus not first", value: "1-2", want: "1-2"},
		{name: "already prefixed", value: "'=1", want: "'=1"},
		{name: "euro amount", value: "€ 5,00", want: "€ 5,00"},
		{name: "unicode text", value: "Café 2", want: "Café 2"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := SafeCSVCell(tc.value); got != tc.want {
				t.Fatalf("SafeCSVCell(%q) = %q, want %q", tc.value, got, tc.want)
			}
		})
	}
}

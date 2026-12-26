package address

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestNormalizePostalCodeAndFields(t *testing.T) {
	if got := NormalizePostalCode("  2611 ab "); got != "2611 AB" {
		t.Fatalf("NormalizePostalCode() = %q, want %q", got, "2611 AB")
	}
	if got := NormalizePostalCode("2611AB"); got != "2611 AB" {
		t.Fatalf("NormalizePostalCode() = %q, want %q", got, "2611 AB")
	}
	if got := NormalizePostalCode("12345"); got != "12345" {
		t.Fatalf("NormalizePostalCode() should keep other values, got %q", got)
	}

	addr := FromFields(" 2611cd ", "  Oude Delft ", " 54 ")
	if addr.PostalCode != "2611 CD" || addr.Street != "Oude Delft" || addr.HouseNumber != "54" {
		t.Fatalf("unexpected normalized address: %+v", addr)
	}
}

func TestAddressValidate(t *testing.T) {
	if err := (Address{}).Validate(); err != nil {
		t.Fatalf("empty address should be valid: %v", err)
	}
	if err := FromFields("2611 CD", "Oude Delft", "54").Validate(); err != nil {
		t.Fatalf("complete address should be valid: %v", err)
	}
	if err := FromFields("2611 CD", "Oude Delft", "").Validate(); err == nil || !strings.Contains(err.Error(), "Vul postcode, straatnaam en huisnummer in.") {
		t.Fatalf("expected incomplete address error, got %v", err)
	}
	for _, tc := range []struct {
		name string
		addr Address
		want string
	}{
		{"postcode too long", FromFields(strings.Repeat("1", 17), "Straat", "1"), "De postcode mag maximaal 16 tekens bevatten."},
		{"street too long", FromFields("2611 CD", strings.Repeat("a", 256), "1"), "De straatnaam mag maximaal 255 tekens bevatten."},
		{"house number too long", FromFields("2611 CD", "Straat", strings.Repeat("1", 33)), "Het huisnummer mag maximaal 32 tekens bevatten."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := tc.addr.Validate(); err == nil || err.Error() != tc.want {
				t.Fatalf("Validate() = %v, want %q", err, tc.want)
			}
		})
	}
}

func TestAddressStringAndFormat(t *testing.T) {
	addr := FromFields("2611 cd", "Oude Delft", "50-52")
	if got := addr.String(); got != "Oude Delft 50-52, 2611 CD" {
		t.Fatalf("String() = %q", got)
	}
	if got := Format("2611 CD", "Oude Delft", "54", "Oud adres"); got != "Oude Delft 54, 2611 CD" {
		t.Fatalf("Format() structured = %q", got)
	}
	if got := Format("", "", "", "  Oud adres "); got != "Oud adres" {
		t.Fatalf("Format() legacy = %q", got)
	}
}

func TestFromRequestDistinguishesMissingFromEmpty(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/", nil)
	req.Form = url.Values{}
	if _, ok := FromRequest(req); ok {
		t.Fatalf("missing fields should report not provided")
	}

	req = httptest.NewRequest(http.MethodPost, "/", strings.NewReader(url.Values{
		FieldPostalCode:  {"2611cd"},
		FieldStreet:      {"Oude Delft"},
		FieldHouseNumber: {"54"},
	}.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if err := req.ParseForm(); err != nil {
		t.Fatalf("ParseForm: %v", err)
	}
	addr, ok := FromRequest(req)
	if !ok {
		t.Fatalf("expected fields to be present")
	}
	if addr.PostalCode != "2611 CD" || addr.Street != "Oude Delft" || addr.HouseNumber != "54" {
		t.Fatalf("unexpected address from request: %+v", addr)
	}

	emptyReq := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(url.Values{
		FieldPostalCode:  {""},
		FieldStreet:      {""},
		FieldHouseNumber: {""},
	}.Encode()))
	emptyReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if err := emptyReq.ParseForm(); err != nil {
		t.Fatalf("ParseForm: %v", err)
	}
	emptyAddr, ok := FromRequest(emptyReq)
	if !ok || !emptyAddr.Empty() {
		t.Fatalf("empty submitted fields should report provided empty address: ok=%v addr=%+v", ok, emptyAddr)
	}
}

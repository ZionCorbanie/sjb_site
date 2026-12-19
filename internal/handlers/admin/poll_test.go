package admin

import (
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestPollOptionsFromFormTrimsAndSkipsEmptyValues(t *testing.T) {
	form := url.Values{}
	form.Add("option", "  Ja  ")
	form.Add("option", "   ")
	form.Add("option", "Nee")
	form.Add("option", "")

	req := httptest.NewRequest("POST", "/admin/poll", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if err := req.ParseForm(); err != nil {
		t.Fatalf("parse form: %v", err)
	}

	options := pollOptionsFromForm(req)
	if len(options) != 2 || options[0].Option != "Ja" || options[1].Option != "Nee" {
		t.Fatalf("unexpected options %+v", options)
	}
}

package content

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
)

func withMenuRouteParam(req *http.Request, key string, value string) *http.Request {
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add(key, value)
	return req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, rctx))
}

func TestMenuDayRejectsInvalidMenuIDWithStyledError(t *testing.T) {
	handler := NewMenuHandler(MenuHandlerParams{MenuStore: &stubHomeMenuStore{}})
	req := httptest.NewRequest(http.MethodGet, "/menu/abc", nil)
	req = withMenuRouteParam(req, "menuId", "abc")
	rec := httptest.NewRecorder()
	handler.Day(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
	for _, want := range []string{`id="menu"`, "Ongeldig menu.", "Weekmenu bekijken"} {
		if !strings.Contains(rec.Body.String(), want) {
			t.Fatalf("expected %q in invalid menu response, got %s", want, rec.Body.String())
		}
	}
}

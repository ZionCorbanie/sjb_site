package poll

import (
	"strings"
	"testing"

	"sjb_site/internal/templates/templatetest"
)

func TestAdminPollsEmptyState(t *testing.T) {
	body := templatetest.Render(t, AdminPolls(nil))

	if !strings.Contains(body, "Polls beheren") {
		t.Fatalf("expected page header in rendered admin polls")
	}
	if !strings.Contains(body, "Nog geen polls aangemaakt.") {
		t.Fatalf("expected empty state in rendered admin polls")
	}
	if !strings.Contains(body, `hx-post="/admin/poll"`) {
		t.Fatalf("expected create form in rendered admin polls")
	}
}

func TestPollErrorRendersRetryState(t *testing.T) {
	body := templatetest.Render(t, PollError())
	for _, want := range []string{"Poll kon niet worden geladen.", `hx-get="/poll"`, `hx-target="#poll"`, "Opnieuw proberen"} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in poll error state, got %s", want, body)
		}
	}
}

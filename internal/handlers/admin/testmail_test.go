package admin

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"sjb_site/internal/mail"
	"sjb_site/internal/store"
)

type testMailRecordingMailer struct {
	messages []mail.Message
	err      error
}

func (m *testMailRecordingMailer) SendMail(ctx context.Context, message mail.Message) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if m.err != nil {
		return m.err
	}
	m.messages = append(m.messages, message)
	return nil
}

func TestTestMailSendsToFixedITBAddress(t *testing.T) {
	mailer := &testMailRecordingMailer{}
	activity := &stubAdminActivityStore{}
	handler := NewTestMailHandler(TestMailHandlerParams{Mailer: mailer, ActivityStore: activity})

	req := httptest.NewRequest(http.MethodPost, "/admin/testmail?to=aanvaller@example.nl", strings.NewReader("to=aanvaller@example.nl"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req = withAdminGroupUser(req, &store.User{ID: 1, FirstName: "Beheerder", LastName: "Sint Jansbrug", UserType: "admin"})
	rec := httptest.NewRecorder()
	handler.Send(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if len(mailer.messages) != 1 {
		t.Fatalf("expected 1 mail, got %d", len(mailer.messages))
	}
	message := mailer.messages[0]
	if message.To != "itb@sintjansbrug.nl" {
		t.Fatalf("mail recipient = %q, want itb@sintjansbrug.nl", message.To)
	}
	if message.Subject != testMailSubject {
		t.Fatalf("mail subject = %q, want %q", message.Subject, testMailSubject)
	}
	for _, want := range []string{"automatische testmail", "mailconfiguratie van de site"} {
		if !strings.Contains(message.TextBody, want) {
			t.Fatalf("mail body %q does not contain %q", message.TextBody, want)
		}
	}
	if trigger := rec.Header().Get("HX-Trigger"); !strings.Contains(trigger, "Testmail verstuurd naar itb@sintjansbrug.nl") {
		t.Fatalf("expected success popup trigger, got %q", trigger)
	}
	if len(activity.entries) != 1 {
		t.Fatalf("expected 1 activity entry, got %+v", activity.entries)
	}
	entry := activity.entries[0]
	if entry.EntityType != "system" || entry.Action != "testmail" || entry.ActorID != 1 || !strings.Contains(entry.Summary, "itb@sintjansbrug.nl") {
		t.Fatalf("unexpected activity entry: %+v", entry)
	}
}

func TestTestMailReportsMailerFailureWithoutLeakingDetails(t *testing.T) {
	mailer := &testMailRecordingMailer{err: errors.New("smtp wachtwoord ongeldig")}
	activity := &stubAdminActivityStore{}
	handler := NewTestMailHandler(TestMailHandlerParams{Mailer: mailer, ActivityStore: activity})

	req := withAdminGroupUser(httptest.NewRequest(http.MethodPost, "/admin/testmail", nil), &store.User{ID: 1, UserType: "admin"})
	rec := httptest.NewRecorder()
	handler.Send(rec, req)

	if rec.Code != http.StatusBadGateway {
		t.Fatalf("expected 502, got %d: %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "Testmail versturen mislukt") {
		t.Fatalf("expected failure message, got %q", rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "smtp wachtwoord ongeldig") {
		t.Fatalf("internal mailer error should not be exposed")
	}
	if rec.Header().Get("HX-Trigger") != "" {
		t.Fatalf("failure should not trigger success popup")
	}
	if len(activity.entries) != 0 {
		t.Fatalf("failure should not be logged as successful testmail")
	}
}

func TestTestMailHandlesMissingMailer(t *testing.T) {
	handler := NewTestMailHandler(TestMailHandlerParams{ActivityStore: &stubAdminActivityStore{}})
	req := httptest.NewRequest(http.MethodPost, "/admin/testmail", nil)
	rec := httptest.NewRecorder()
	handler.Send(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d: %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "Testmail versturen mislukt") {
		t.Fatalf("expected failure message, got %q", rec.Body.String())
	}
}

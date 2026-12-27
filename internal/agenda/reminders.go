// Package agenda contains background helpers for the calendar, such as the
// reminder e-mails sent to members who indicated that they are coming.
package agenda

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"sjb_site/internal/mail"
	"sjb_site/internal/notify"
	"sjb_site/internal/store"
)

const (
	ReminderKindDayBefore = "day_before"
	ReminderKindSoon      = "soon"

	DayBeforeWindow = 24 * time.Hour
	SoonWindow      = 4 * time.Hour

	defaultBaseURL = "https://www.sintjansbrug.nl"
)

type ReminderNotifierParams struct {
	Store             store.CalendarStore
	NotificationStore store.NotificationStore
	Mailer            mail.Mailer
	BaseURL           string
	Logger            *slog.Logger
	Now               func() time.Time
}

type ReminderNotifier struct {
	store         store.CalendarStore
	notifications store.NotificationStore
	mailer        mail.Mailer
	baseURL       string
	logger        *slog.Logger
	now           func() time.Time
}

func NewReminderNotifier(params ReminderNotifierParams) *ReminderNotifier {
	now := params.Now
	if now == nil {
		now = time.Now
	}
	logger := params.Logger
	if logger == nil {
		logger = slog.Default()
	}
	baseURL := strings.TrimRight(strings.TrimSpace(params.BaseURL), "/")
	if baseURL == "" {
		baseURL = defaultBaseURL
	}
	return &ReminderNotifier{
		store:         params.Store,
		notifications: params.NotificationStore,
		mailer:        params.Mailer,
		baseURL:       baseURL,
		logger:        logger,
		now:           now,
	}
}

// Run checks periodically for events that need a reminder. The first check
// runs immediately so a restart does not skip a reminder window.
func (n *ReminderNotifier) Run(ctx context.Context, interval time.Duration) {
	if n == nil || n.store == nil {
		return
	}
	if interval <= 0 {
		interval = time.Minute
	}
	if _, err := n.SendDue(ctx, n.now()); err != nil {
		n.logger.Warn("Agenda-herinneringen versturen mislukt", slog.Any("err", err))
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if _, err := n.SendDue(ctx, n.now()); err != nil {
				n.logger.Warn("Agenda-herinneringen versturen mislukt", slog.Any("err", err))
			}
		}
	}
}

// SendDue sends the day-before and few-hours-before reminders for upcoming
// events to attendees who answered going or maybe. Every reminder is recorded
// so a member receives it at most once.
func (n *ReminderNotifier) SendDue(ctx context.Context, now time.Time) (int, error) {
	if n == nil || n.store == nil || n.mailer == nil {
		return 0, nil
	}
	events, err := n.store.GetCalendarItemsStartingBetween(now, now.Add(DayBeforeWindow))
	if err != nil {
		return 0, err
	}

	sent := 0
	for _, event := range events {
		untilStart := event.StartDate.Sub(now)
		if untilStart <= 0 {
			continue
		}
		kind := ""
		switch {
		case untilStart <= SoonWindow:
			kind = ReminderKindSoon
		case untilStart <= DayBeforeWindow:
			kind = ReminderKindDayBefore
		default:
			continue
		}

		attendees, err := n.store.GetCalendarAttendees(event.ID)
		if err != nil {
			return sent, err
		}
		for _, attendee := range attendees {
			email := strings.TrimSpace(attendee.Email)
			if email == "" {
				continue
			}
			alreadySent, err := n.store.HasCalendarReminder(event.ID, attendee.ID, kind)
			if err != nil {
				return sent, err
			}
			if alreadySent {
				continue
			}

			message := mail.Message{
				To:       email,
				Subject:  fmt.Sprintf("Herinnering: %s", event.Title),
				TextBody: reminderBody(n.baseURL, event, attendee, now, kind),
			}
			if err := n.mailer.SendMail(ctx, message); err != nil {
				n.logger.Warn("Agenda-herinnering versturen mislukt",
					slog.Uint64("event_id", uint64(event.ID)),
					slog.Uint64("user_id", uint64(attendee.ID)),
					slog.Any("err", err))
				continue
			}
			if err := n.store.RecordCalendarReminder(&store.CalendarReminder{
				CalendarItemID: event.ID,
				UserID:         attendee.ID,
				Kind:           kind,
				SentAt:         now,
			}); err != nil {
				n.logger.Warn("Agenda-herinnering vastleggen mislukt",
					slog.Uint64("event_id", uint64(event.ID)),
					slog.Uint64("user_id", uint64(attendee.ID)),
					slog.Any("err", err))
				continue
			}
			if n.notifications != nil {
				body := fmt.Sprintf("%s om %s", event.StartDate.Format("02-01-2006"), event.StartDate.Format("15:04"))
				if strings.TrimSpace(event.Location) != "" {
					body += " · " + strings.TrimSpace(event.Location)
				}
				notify.Send(n.notifications, store.Notification{
					UserID: attendee.ID,
					Kind:   store.NotificationKindAgenda,
					Title:  "Herinnering: " + event.Title,
					Body:   body,
					URL:    "/agenda",
				})
			}
			sent++
		}
	}
	return sent, nil
}

func reminderBody(baseURL string, event store.CalendarItem, attendee store.User, now time.Time, kind string) string {
	name := strings.TrimSpace(attendee.FirstName + " " + attendee.LastName)
	if name == "" {
		name = strings.TrimSpace(attendee.Username)
	}
	if name == "" {
		name = "lid"
	}
	intro := "Over een paar uur begint"
	if kind == ReminderKindDayBefore {
		intro = "Morgen staat op de agenda"
	}
	// If the event is later today, "morgen" would be wrong.
	if kind == ReminderKindDayBefore && event.StartDate.In(now.Location()).Format("2006-01-02") == now.In(now.Location()).Format("2006-01-02") {
		intro = "Vandaag staat op de agenda"
	}

	var body strings.Builder
	fmt.Fprintf(&body, "Hallo %s,\n\n%s: %s.\n", name, intro, event.Title)
	fmt.Fprintf(&body, "Je hebt aangegeven dat je komt of misschien komt.\n\n")
	fmt.Fprintf(&body, "Wat: %s\n", event.Title)
	fmt.Fprintf(&body, "Wanneer: %s", event.StartDate.Format("02-01-2006 15:04"))
	if !event.EndDate.IsZero() {
		fmt.Fprintf(&body, " - %s", event.EndDate.Format("15:04"))
	}
	fmt.Fprintf(&body, "\n")
	if strings.TrimSpace(event.Location) != "" {
		fmt.Fprintf(&body, "Locatie: %s\n", strings.TrimSpace(event.Location))
	}
	if strings.TrimSpace(event.Description) != "" {
		fmt.Fprintf(&body, "Omschrijving: %s\n", strings.TrimSpace(event.Description))
	}
	fmt.Fprintf(&body, "\nBekijk de agenda op %s/agenda\n\nMet Gevoelens van Broederlijcken Liiefde,\nSint Jansbrug\n", baseURL)
	return body.String()
}

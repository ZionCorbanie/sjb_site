package afschrijfmap

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	afschrijfdomain "sjb_site/internal/afschrijfmap"
	"sjb_site/internal/mail"
	"sjb_site/internal/notify"
	"sjb_site/internal/store"
)

const mailSendTimeout = 30 * time.Second

func userDisplayName(user store.User) string {
	name := strings.TrimSpace(user.FirstName + " " + user.LastName)
	if name != "" {
		return name
	}
	if strings.TrimSpace(user.Username) != "" {
		return user.Username
	}
	return "lid"
}

func (h *Handler) buildURL(r *http.Request, path string) string {
	base := strings.TrimRight(strings.TrimSpace(h.baseURL), "/")
	if base == "" {
		scheme := "http"
		if r.TLS != nil {
			scheme = "https"
		}
		if forwarded := strings.TrimSpace(strings.Split(r.Header.Get("X-Forwarded-Proto"), ",")[0]); strings.EqualFold(forwarded, "https") {
			scheme = "https"
		} else if strings.EqualFold(forwarded, "http") {
			scheme = "http"
		}
		host := strings.TrimSpace(r.Host)
		if host == "" {
			host = "localhost"
		}
		base = scheme + "://" + host
	}
	return base + path
}

func resourceNames(resources []store.AfschrijfResource) string {
	names := make([]string, 0, len(resources))
	for _, resource := range resources {
		names = append(names, resource.Name)
	}
	if len(names) == 0 {
		return "-"
	}
	return strings.Join(names, ", ")
}

func (h *Handler) sendReservationMail(r *http.Request, recipient store.User, subject, messageLine string, reservation store.AfschrijfReservation, resources []store.AfschrijfResource, dates []string) {
	if h.notificationStore != nil {
		notify.Send(h.notificationStore, store.Notification{
			UserID: recipient.ID,
			Kind:   store.NotificationKindAfschrijfmap,
			Title:  subject,
			Body:   messageLine,
			URL:    "/leden/afschrijfmap/mijn",
		})
	}
	if h.mailer == nil {
		h.logger.Error("Afschrijfmap-e-mail niet verstuurd: mailer niet geconfigureerd", slog.Uint64("reservation_id", uint64(reservation.ID)))
		return
	}
	email := strings.TrimSpace(recipient.Email)
	if email == "" {
		h.logger.Warn("Afschrijfmap-e-mail niet verstuurd: lid heeft geen e-mailadres", slog.Uint64("user_id", uint64(recipient.ID)))
		return
	}
	if len(dates) == 0 {
		dates = []string{reservation.Date}
	}
	dateText := afschrijfdomain.DateLongLabel(dates[0])
	if len(dates) > 1 {
		dateText = fmt.Sprintf("Reeks van %s t/m %s (%d momenten)", afschrijfdomain.DateLongLabel(dates[0]), afschrijfdomain.DateLongLabel(dates[len(dates)-1]), len(dates))
	}
	var body strings.Builder
	fmt.Fprintf(&body, "Hallo %s,\n\n%s\n\n", userDisplayName(recipient), messageLine)
	fmt.Fprintf(&body, "Titel: %s\n", reservation.Title)
	fmt.Fprintf(&body, "Groepering: %s\n", reservation.Grouping)
	fmt.Fprintf(&body, "Objecten: %s\n", resourceNames(resources))
	fmt.Fprintf(&body, "Datum: %s\n", dateText)
	fmt.Fprintf(&body, "Tijd: %s\n", afschrijfdomain.SlotRangeLabel(reservation.StartSlot, reservation.EndSlot))
	fmt.Fprintf(&body, "Status: %s\n", statusLabelForMail(reservation.Status))
	if description := strings.TrimSpace(reservation.Description); description != "" {
		fmt.Fprintf(&body, "Beschrijving: %s\n", description)
	}
	fmt.Fprintf(&body, "\nJe kunt je reserveringen bekijken op %s\n\nMet Gevoelens van Broederlijcken Liiefde,\nSint Jansbrug\n", h.buildURL(r, "/leden/afschrijfmap/mijn"))

	message := mail.Message{
		To:       email,
		Subject:  subject,
		TextBody: body.String(),
	}
	reservationID := reservation.ID
	h.mailWG.Add(1)
	go func() {
		defer h.mailWG.Done()
		ctx, cancel := context.WithTimeout(context.Background(), mailSendTimeout)
		defer cancel()
		if err := h.mailer.SendMail(ctx, message); err != nil {
			h.logger.Error("Afschrijfmap-e-mail versturen mislukt", slog.Uint64("reservation_id", uint64(reservationID)), slog.Any("err", err))
		}
	}()
}

// WaitForMail waits for all queued background e-mails to finish. It is used
// by tests and can be used during a graceful shutdown.
func (h *Handler) WaitForMail() {
	h.mailWG.Wait()
}

func statusLabelForMail(status string) string {
	switch status {
	case store.ReservationStatusPending:
		return "Aangevraagd"
	case store.ReservationStatusApproved:
		return "Goedgekeurd"
	case store.ReservationStatusRejected:
		return "Afgewezen"
	case store.ReservationStatusCancelled:
		return "Geannuleerd"
	default:
		return "Onbekend"
	}
}

func (h *Handler) sendReservationConfirmation(r *http.Request, recipient store.User, reservation store.AfschrijfReservation, resources []store.AfschrijfResource, dates []string) {
	h.sendReservationMail(r, recipient,
		fmt.Sprintf("Afschrijfmap: aanvraag ontvangen - %s", reservation.Title),
		"Je aanvraag is ontvangen en wordt door het bestuur beoordeeld. Je ontvangt bericht zodra er een beslissing is.",
		reservation, resources, dates)
}

func (h *Handler) sendReservationApproved(r *http.Request, recipient store.User, reservation store.AfschrijfReservation, resources []store.AfschrijfResource) {
	h.sendReservationMail(r, recipient,
		fmt.Sprintf("Afschrijfmap: reservering goedgekeurd - %s", reservation.Title),
		"Je reservering is goedgekeurd door het bestuur.",
		reservation, resources, []string{reservation.Date})
}

func (h *Handler) sendReservationRejected(r *http.Request, recipient store.User, reservation store.AfschrijfReservation, resources []store.AfschrijfResource) {
	h.sendReservationMail(r, recipient,
		fmt.Sprintf("Afschrijfmap: reservering afgewezen - %s", reservation.Title),
		"Je reservering is helaas afgewezen door het bestuur.",
		reservation, resources, []string{reservation.Date})
}

func (h *Handler) sendReservationCancelled(r *http.Request, recipient store.User, reservation store.AfschrijfReservation, resources []store.AfschrijfResource) {
	h.sendReservationMail(r, recipient,
		fmt.Sprintf("Afschrijfmap: reservering geannuleerd - %s", reservation.Title),
		"Je reservering is geannuleerd.",
		reservation, resources, []string{reservation.Date})
}

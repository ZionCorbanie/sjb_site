package agenda

import (
	"strings"
	"testing"
	"time"

	"sjb_site/internal/store"
)

func TestEventICSRendersMetadataInUTC(t *testing.T) {
	start := time.Date(2026, 12, 28, 20, 0, 0, 0, time.FixedZone("CET", 3600))
	end := start.Add(3 * time.Hour)
	event := store.CalendarItem{
		ID:          5,
		Title:       "Borrel; gezellig, met iedereen",
		Description: "Regel een\nen twee",
		Location:    "Sociëteit, Delft",
		StartDate:   start,
		EndDate:     end,
		Group:       &store.Group{ID: 42, Name: "Feestcommissie", Prefix: "Com", GroupType: "commissie"},
	}
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)

	ics := string(EventICS(event, now))
	for _, want := range []string{
		"BEGIN:VCALENDAR\r\n",
		"VERSION:2.0\r\n",
		"BEGIN:VEVENT\r\n",
		"UID:sjb-event-5@sintjansbrug.nl\r\n",
		"DTSTAMP:20261228T120000Z\r\n",
		"DTSTART:20261228T190000Z\r\n",
		"DTEND:20261228T220000Z\r\n",
		"SUMMARY:Borrel\\; gezellig\\, met iedereen\r\n",
		"DESCRIPTION:Regel een\\nen twee\\nGeorganiseerd door: Com Feestcommissie\r\n",
		"LOCATION:Sociëteit\\, Delft\r\n",
		"END:VEVENT\r\nEND:VCALENDAR\r\n",
	} {
		if !strings.Contains(ics, want) {
			t.Fatalf("expected %q in ICS, got %q", want, ics)
		}
	}
}

func TestAgendaICSRendersMultipleEventsAndFoldsLongLines(t *testing.T) {
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	longTitle := strings.Repeat("Lang evenement ", 12)
	events := []store.CalendarItem{
		{ID: 1, Title: "Eerste", StartDate: now.Add(time.Hour), EndDate: now.Add(2 * time.Hour)},
		{ID: 2, Title: longTitle, StartDate: now.Add(3 * time.Hour), EndDate: now.Add(4 * time.Hour)},
	}
	ics := string(AgendaICS(events, now))
	if strings.Count(ics, "BEGIN:VEVENT") != 2 {
		t.Fatalf("expected two events, got %q", ics)
	}
	if !strings.Contains(ics, "X-WR-CALNAME:Sint Jansbrug agenda\r\n") {
		t.Fatalf("expected calendar name in ICS")
	}
	for _, line := range strings.Split(ics, "\r\n") {
		if len(line) > 75 {
			t.Fatalf("line exceeds 75 octets (%d): %q", len(line), line)
		}
	}
	if !strings.Contains(ics, "\r\n ") {
		t.Fatalf("expected folded continuation line for long title")
	}
}

func TestEventICSFilenames(t *testing.T) {
	if got := EventICSFilename(5); got != "sint-jansbrug-agenda-5.ics" {
		t.Fatalf("EventICSFilename = %q", got)
	}
	if got := AgendaICSFilename(); got != "sint-jansbrug-agenda.ics" {
		t.Fatalf("AgendaICSFilename = %q", got)
	}
}

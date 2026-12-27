package agenda

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"sjb_site/internal/format"
	"sjb_site/internal/store"
)

const (
	icsEventAttachmentPrefix = "sint-jansbrug-agenda-"
	icsAgendaFilename        = "sint-jansbrug-agenda.ics"
)

// EventICS renders one calendar item as an iCalendar snapshot.
func EventICS(event store.CalendarItem, now time.Time) []byte {
	return buildICS([]store.CalendarItem{event}, now, "")
}

// AgendaICS renders the supplied upcoming events as one iCalendar snapshot.
func AgendaICS(events []store.CalendarItem, now time.Time) []byte {
	return buildICS(events, now, "Sint Jansbrug agenda")
}

// EventICSFilename returns the download filename for a single event.
func EventICSFilename(eventID uint) string {
	return fmt.Sprintf("%s%d.ics", icsEventAttachmentPrefix, eventID)
}

// AgendaICSFilename returns the download filename for the agenda export.
func AgendaICSFilename() string {
	return icsAgendaFilename
}

func buildICS(events []store.CalendarItem, now time.Time, calendarName string) []byte {
	lines := []string{
		"BEGIN:VCALENDAR",
		"VERSION:2.0",
		"PRODID:-//Sint Jansbrug//Agenda//NL",
		"CALSCALE:GREGORIAN",
		"METHOD:PUBLISH",
	}
	if calendarName != "" {
		lines = append(lines, "X-WR-CALNAME:"+escapeICSText(calendarName))
	}
	for _, event := range events {
		end := event.EndDate
		if end.IsZero() || !end.After(event.StartDate) {
			end = event.StartDate.Add(time.Hour)
		}
		description := strings.TrimSpace(event.Description)
		if event.Group != nil {
			groupName := format.GroupName(event.Group)
			if groupName != "" {
				if description != "" {
					description += "\n"
				}
				description += "Georganiseerd door: " + groupName
			}
		}
		lines = append(lines,
			"BEGIN:VEVENT",
			fmt.Sprintf("UID:sjb-event-%d@sintjansbrug.nl", event.ID),
			"DTSTAMP:"+now.UTC().Format("20060102T150405Z"),
			"DTSTART:"+event.StartDate.UTC().Format("20060102T150405Z"),
			"DTEND:"+end.UTC().Format("20060102T150405Z"),
			"SUMMARY:"+escapeICSText(event.Title),
		)
		if description != "" {
			lines = append(lines, "DESCRIPTION:"+escapeICSText(description))
		}
		if strings.TrimSpace(event.Location) != "" {
			lines = append(lines, "LOCATION:"+escapeICSText(event.Location))
		}
		lines = append(lines, "END:VEVENT")
	}
	lines = append(lines, "END:VCALENDAR")

	folded := make([]string, 0, len(lines))
	for _, line := range lines {
		folded = append(folded, foldICSLine(line))
	}
	return []byte(strings.Join(folded, "\r\n") + "\r\n")
}

func escapeICSText(value string) string {
	replacer := strings.NewReplacer(
		"\\", "\\\\",
		"\r\n", "\\n",
		"\r", "\\n",
		"\n", "\\n",
		";", "\\;",
		",", "\\,",
	)
	return replacer.Replace(value)
}

func foldICSLine(line string) string {
	if len(line) <= 75 {
		return line
	}
	var builder strings.Builder
	remaining := line
	first := true
	for len(remaining) > 0 {
		limit := 75
		if !first {
			limit = 74 // continuation lines start with a space and stay <= 75 octets
		}
		cut := len(remaining)
		if cut > limit {
			cut = limit
			for cut > 0 && !utf8.RuneStart(remaining[cut]) {
				cut--
			}
			if cut == 0 {
				cut = limit
			}
		}
		if !first {
			builder.WriteString("\r\n ")
		}
		builder.WriteString(remaining[:cut])
		remaining = remaining[cut:]
		first = false
	}
	return builder.String()
}

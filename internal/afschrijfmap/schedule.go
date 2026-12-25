package afschrijfmap

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata"

	"github.com/goodsign/monday"
)

const (
	// SlotsPerDay is the number of 30-minute slots between 10:00 and 10:00
	// the next morning.
	SlotsPerDay = 48
	// SlotMinutes is the granularity of reservations and blocks.
	SlotMinutes = 30
	// DayStartHour is the hour at which an operational afschrijfmap day starts.
	DayStartHour = 10
	// MaxRecurrenceDays bounds a recurring series to roughly one year.
	MaxRecurrenceDays = 366
	// MaxRecurrenceOccurrences bounds the number of generated occurrences.
	MaxRecurrenceOccurrences = 400
	// StaleReservationRetention is how long rejected and cancelled
	// reservations are kept before the cleanup task removes them.
	StaleReservationRetention = 7 * 24 * time.Hour
)

const (
	RecurrenceNone     = ""
	RecurrenceDaily    = "daily"
	RecurrenceWeekdays = "weekdays"
	RecurrenceWeekly   = "weekly"
	RecurrenceBiweekly = "biweekly"
	RecurrenceMonthly  = "monthly"
)

type RecurrenceOption struct {
	Value string
	Label string
}

var netherlandsLocation = func() *time.Location {
	location, err := time.LoadLocation("Europe/Amsterdam")
	if err != nil {
		return time.FixedZone("CET", 3600)
	}
	return location
}()

func Location() *time.Location {
	return netherlandsLocation
}

// CurrentOperationalDate returns the operational day for now. Times before
// 10:00 belong to the previous operational day (the borrelavond before).
func CurrentOperationalDate(now time.Time) string {
	local := now.In(Location())
	if local.Hour() < DayStartHour {
		local = local.AddDate(0, 0, -1)
	}
	return local.Format("2006-01-02")
}

func ParseDate(value string) (time.Time, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return time.Time{}, errors.New("Kies een datum.")
	}
	parsed, err := time.ParseInLocation("2006-01-02", value, Location())
	if err != nil {
		return time.Time{}, errors.New("Kies een geldige datum.")
	}
	return parsed, nil
}

func ValidDate(value string) bool {
	_, err := ParseDate(value)
	return err == nil
}

func AddDays(date string, days int) (string, error) {
	parsed, err := ParseDate(date)
	if err != nil {
		return "", err
	}
	return parsed.AddDate(0, 0, days).Format("2006-01-02"), nil
}

func DateRange(start string, count int) ([]string, error) {
	if count <= 0 {
		return []string{}, nil
	}
	parsed, err := ParseDate(start)
	if err != nil {
		return nil, err
	}
	dates := make([]string, 0, count)
	for index := 0; index < count; index++ {
		dates = append(dates, parsed.AddDate(0, 0, index).Format("2006-01-02"))
	}
	return dates, nil
}

// SlotLabel converts a slot index (0 = 10:00, 48 = 10:00 next day) to HH:MM.
func SlotLabel(slot int) string {
	minutes := (DayStartHour*60 + slot*SlotMinutes) % (24 * 60)
	if minutes < 0 {
		minutes += 24 * 60
	}
	return fmt.Sprintf("%02d:%02d", minutes/60, minutes%60)
}

func SlotRangeLabel(startSlot, endSlot int) string {
	return SlotLabel(startSlot) + " – " + SlotLabel(endSlot)
}

func HourLabel(index int) string {
	return SlotLabel(index * 2)
}

func ParseSlot(raw string) (int, error) {
	value, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil {
		return 0, errors.New("Kies een geldige tijd.")
	}
	return value, nil
}

func ValidateSlotRange(startSlot, endSlot int) error {
	if startSlot < 0 || startSlot >= SlotsPerDay || endSlot <= 0 || endSlot > SlotsPerDay || startSlot >= endSlot {
		return errors.New("Kies een geldige begintijd en eindtijd.")
	}
	return nil
}

func DateShortLabel(date string) string {
	parsed, err := ParseDate(date)
	if err != nil {
		return date
	}
	return monday.Format(parsed, "Mon 2 Jan", monday.LocaleNlNL)
}

func DateLongLabel(date string) string {
	parsed, err := ParseDate(date)
	if err != nil {
		return date
	}
	return monday.Format(parsed, "Monday 2 January 2006", monday.LocaleNlNL)
}

func DateCompactLabel(date string) string {
	parsed, err := ParseDate(date)
	if err != nil {
		return date
	}
	return monday.Format(parsed, "Mon 2", monday.LocaleNlNL)
}

func DateRangeLabel(startDate, endDate string) string {
	return DateShortLabel(startDate) + " t/m " + DateShortLabel(endDate)
}

func RecurrenceOptions() []RecurrenceOption {
	return []RecurrenceOption{
		{Value: RecurrenceNone, Label: "Niet herhalen"},
		{Value: RecurrenceDaily, Label: "Dagelijks"},
		{Value: RecurrenceWeekdays, Label: "Op weekdagen (ma–vr)"},
		{Value: RecurrenceWeekly, Label: "Wekelijks"},
		{Value: RecurrenceBiweekly, Label: "Om de week"},
		{Value: RecurrenceMonthly, Label: "Maandelijks"},
	}
}

func RecurrenceLabel(value string) string {
	for _, option := range RecurrenceOptions() {
		if option.Value == strings.TrimSpace(value) {
			return option.Label
		}
	}
	return "Onbekend"
}

// RecurrenceDates expands a reservation date into occurrence dates.
// An empty recurrence returns just the start date.
func RecurrenceDates(startDate, recurrence, untilDate string) ([]string, error) {
	start, err := ParseDate(startDate)
	if err != nil {
		return nil, err
	}
	recurrence = strings.TrimSpace(recurrence)
	if recurrence == "" || recurrence == RecurrenceNone {
		return []string{start.Format("2006-01-02")}, nil
	}
	switch recurrence {
	case RecurrenceDaily, RecurrenceWeekdays, RecurrenceWeekly, RecurrenceBiweekly, RecurrenceMonthly:
	default:
		return nil, errors.New("Kies een geldige herhaling.")
	}
	if strings.TrimSpace(untilDate) == "" {
		return nil, errors.New("Vul een einddatum in voor de herhaling.")
	}
	until, err := ParseDate(untilDate)
	if err != nil {
		return nil, errors.New("Kies een geldige einddatum voor de herhaling.")
	}
	if until.Before(start) {
		return nil, errors.New("De einddatum van de herhaling mag niet voor de startdatum liggen.")
	}
	if until.After(start.AddDate(0, 0, MaxRecurrenceDays)) {
		return nil, errors.New("Herhalen kan maximaal één jaar vooruit.")
	}

	startUTC := time.Date(start.Year(), start.Month(), start.Day(), 0, 0, 0, 0, time.UTC)
	dates := make([]string, 0)
	for day := start; !day.After(until); day = day.AddDate(0, 0, 1) {
		dayUTC := time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, time.UTC)
		diff := int(dayUTC.Sub(startUTC).Hours() / 24)
		matches := false
		switch recurrence {
		case RecurrenceDaily:
			matches = true
		case RecurrenceWeekdays:
			matches = day.Weekday() != time.Saturday && day.Weekday() != time.Sunday
		case RecurrenceWeekly:
			matches = diff%7 == 0
		case RecurrenceBiweekly:
			matches = diff%14 == 0
		case RecurrenceMonthly:
			matches = day.Day() == start.Day()
		}
		if matches {
			dates = append(dates, day.Format("2006-01-02"))
			if len(dates) > MaxRecurrenceOccurrences {
				return nil, errors.New("De herhaling levert te veel reserveringen op; kies een kortere periode.")
			}
		}
	}
	return dates, nil
}

func NewSeriesID() (string, error) {
	buf := make([]byte, 8)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

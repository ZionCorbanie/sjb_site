package calendar

import (
	"strings"

	"sjb_site/internal/store"
)

type AttendanceView struct {
	EventID       uint
	Counts        store.CalendarAttendanceCounts
	Going         []store.CalendarAttendance
	Maybe         []store.CalendarAttendance
	NotGoing      []store.CalendarAttendance
	CurrentStatus string
}

func attendanceButtonClass(active bool) string {
	base := "cursor-pointer rounded-md border px-2 py-1.5 text-xs font-semibold transition-colors"
	if active {
		return base + " border-red-500 bg-red-50 text-red-700"
	}
	return base + " border-stone-300 bg-white text-neutral-700 hover:border-red-300 hover:text-red-700"
}

func attendanceNames(attendances []store.CalendarAttendance) string {
	names := make([]string, 0, len(attendances))
	for _, attendance := range attendances {
		name := strings.TrimSpace(attendance.User.FirstName + " " + attendance.User.LastName)
		if name == "" {
			name = strings.TrimSpace(attendance.User.Username)
		}
		if name == "" {
			name = "Lid"
		}
		names = append(names, name)
	}
	return strings.Join(names, ", ")
}

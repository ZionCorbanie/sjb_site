package afschrijfmap

import (
	"fmt"
	"strings"

	afschrijfdomain "sjb_site/internal/afschrijfmap"
	"sjb_site/internal/store"
)

const timelineWidthRem = 120.0
const slotWidthRem = 2.5

type TimeOptionView struct {
	Value    string
	Label    string
	Selected bool
}

type RecurrenceOptionView struct {
	Value    string
	Label    string
	Selected bool
}

type ResourceOptionView struct {
	ID      uint
	Name    string
	Checked bool
}

type ScheduleBlockView struct {
	Title         string
	RequesterName string
	Status        string
	DetailURL     string
	Style         string
	Tooltip       string
	IsBlock       bool
}

type ScheduleRowView struct {
	Label    string
	SubLabel string
	Link     string
	Blocks   []ScheduleBlockView
}

type ScheduleView struct {
	Rows      []ScheduleRowView
	EmptyText string
}

type DayPageView struct {
	Date      string
	DateLabel string
	PrevDate  string
	NextDate  string
	TodayDate string
	Schedule  ScheduleView
	IsAdmin   bool
}

type ResourcePageView struct {
	Resource   store.AfschrijfResource
	StartDate  string
	EndDate    string
	RangeLabel string
	PrevStart  string
	NextStart  string
	NewDate    string
	Schedule   ScheduleView
	IsAdmin    bool
}

type ReservationFormView struct {
	IsNew             bool
	IsAdmin           bool
	ReservationID     uint
	Date              string
	StartSlot         string
	EndSlot           string
	StartOptions      []TimeOptionView
	EndOptions        []TimeOptionView
	Resources         []ResourceOptionView
	Grouping          string
	Title             string
	Description       string
	Recurrence        string
	RecurrenceOptions []RecurrenceOptionView
	RecurrenceUntil   string
	SeriesID          string
	ErrorMessage      string
}

type ReservationItemView struct {
	Reservation   store.AfschrijfReservation
	DateLabel     string
	TimeLabel     string
	ResourceNames string
	StatusLabel   string
	StatusClass   string
	RequesterName string
	CanEdit       bool
	CanCancel     bool
}

type MyReservationsView struct {
	Pending   []ReservationItemView
	Approved  []ReservationItemView
	Archived  []ReservationItemView
	Saved     bool
	Cancelled bool
}

type ReservationDetailView struct {
	ID            uint
	Title         string
	Description   string
	Grouping      string
	RequesterName string
	DateLabel     string
	TimeLabel     string
	ResourceNames string
	StatusLabel   string
	StatusClass   string
	CanEdit       bool
	IsSeries      bool
}

type BlockDetailView struct {
	Title        string
	DateLabel    string
	TimeLabel    string
	ResourceName string
	IsSeries     bool
}

type AdminIndexView struct {
	Pending      []ReservationItemView
	Upcoming     []ReservationItemView
	Notice       string
	ErrorMessage string
}

type AdminResourcesView struct {
	Resources []store.AfschrijfResource
	Saved     bool
	Deleted   bool
}

type ResourceFormView struct {
	IsNew        bool
	Resource     store.AfschrijfResource
	ErrorMessage string
}

type AdminBlockView struct {
	Block        store.AfschrijfBlock
	ResourceName string
	Title        string
	DateLabel    string
	TimeLabel    string
	HasSeries    bool
}

type AdminBlocksView struct {
	Blocks  []AdminBlockView
	Saved   bool
	Deleted bool
}

type BlockFormView struct {
	Resources         []ResourceOptionView
	Date              string
	StartSlot         string
	EndSlot           string
	StartOptions      []TimeOptionView
	EndOptions        []TimeOptionView
	FullDay           bool
	Title             string
	Recurrence        string
	RecurrenceOptions []RecurrenceOptionView
	RecurrenceUntil   string
	ErrorMessage      string
}

func StartTimeOptions(selected int) []TimeOptionView {
	options := make([]TimeOptionView, 0, afschrijfdomain.SlotsPerDay)
	for slot := 0; slot < afschrijfdomain.SlotsPerDay; slot++ {
		options = append(options, TimeOptionView{
			Value:    fmt.Sprintf("%d", slot),
			Label:    afschrijfdomain.SlotLabel(slot),
			Selected: slot == selected,
		})
	}
	return options
}

func EndTimeOptions(selected int) []TimeOptionView {
	options := make([]TimeOptionView, 0, afschrijfdomain.SlotsPerDay)
	for slot := 1; slot <= afschrijfdomain.SlotsPerDay; slot++ {
		label := afschrijfdomain.SlotLabel(slot)
		if slot == afschrijfdomain.SlotsPerDay {
			label = "10:00 (volgende dag)"
		}
		options = append(options, TimeOptionView{
			Value:    fmt.Sprintf("%d", slot),
			Label:    label,
			Selected: slot == selected,
		})
	}
	return options
}

func RecurrenceOptionViews(selected string) []RecurrenceOptionView {
	options := afschrijfdomain.RecurrenceOptions()
	views := make([]RecurrenceOptionView, 0, len(options))
	for _, option := range options {
		views = append(views, RecurrenceOptionView{
			Value:    option.Value,
			Label:    option.Label,
			Selected: option.Value == selected,
		})
	}
	return views
}

func StatusLabel(status string) string {
	switch strings.TrimSpace(status) {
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

func StatusBadgeClass(status string) string {
	base := "inline-flex items-center rounded-full px-2.5 py-0.5 text-xs font-medium "
	switch strings.TrimSpace(status) {
	case store.ReservationStatusPending:
		return base + "bg-amber-100 text-amber-800"
	case store.ReservationStatusApproved:
		return base + "bg-green-100 text-green-800"
	case store.ReservationStatusRejected:
		return base + "bg-red-100 text-red-800"
	case store.ReservationStatusCancelled:
		return base + "bg-stone-200 text-stone-700"
	default:
		return base + "bg-stone-100 text-stone-700"
	}
}

func blockClass(status string) string {
	base := "absolute top-1 bottom-1 z-10 flex cursor-pointer flex-col justify-center overflow-hidden rounded-md border px-1.5 text-left shadow-sm transition-colors "
	switch strings.TrimSpace(status) {
	case store.ReservationStatusPending:
		return base + "border-amber-400 bg-amber-100 text-amber-950 hover:bg-amber-200"
	case store.ReservationStatusApproved:
		return base + "border-red-500 bg-red-100 text-red-950 hover:bg-red-200"
	default:
		return base + "border-stone-400 bg-stone-200 text-stone-800 hover:bg-stone-300"
	}
}

func BlockStyle(startSlot, endSlot int, blocked bool) string {
	left := float64(startSlot)*slotWidthRem + 0.125
	width := float64(endSlot-startSlot)*slotWidthRem - 0.25
	if width < 0.25 {
		width = 0.25
	}
	style := fmt.Sprintf("left: %.3frem; width: %.3frem;", left, width)
	if blocked {
		style += " background-image: repeating-linear-gradient(135deg, rgba(68,64,60,0.14) 0, rgba(68,64,60,0.14) 6px, transparent 6px, transparent 12px);"
	}
	return style
}

func ScheduleTimelineWidthStyle() string {
	return fmt.Sprintf("width: %.0frem; flex: 0 0 %.0frem;", timelineWidthRem, timelineWidthRem)
}

func ScheduleTimelineBackdropStyle() string {
	return ScheduleTimelineWidthStyle() + " background-color: #ffffff; background-image: repeating-linear-gradient(to right, #e7e5e4 0, #e7e5e4 1px, transparent 1px, transparent 2.5rem), repeating-linear-gradient(to right, #d6d3d1 0, #d6d3d1 1px, transparent 1px, transparent 5rem);"
}

func RequesterName(user store.User) string {
	name := strings.TrimSpace(user.FirstName + " " + user.LastName)
	if name != "" {
		return name
	}
	if strings.TrimSpace(user.Username) != "" {
		return user.Username
	}
	return "Onbekend"
}

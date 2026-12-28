package afschrijfmap

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	afschrijfdomain "sjb_site/internal/afschrijfmap"
	"sjb_site/internal/handlers"
	"sjb_site/internal/mail"
	"sjb_site/internal/middleware"
	"sjb_site/internal/store"
	afschrijftemplates "sjb_site/internal/templates/afschrijfmap"
	"sjb_site/internal/templates/components"

	"github.com/a-h/templ"
)

const (
	maxGroupingLength    = 150
	maxTitleLength       = 150
	maxDescriptionLength = 1000
	maxResourceNameLen   = 255
	maxBlockTitleLength  = 150
)

type Handler struct {
	store             store.AfschrijfStore
	activityStore     store.ActivityStore
	notificationStore store.NotificationStore
	mailer            mail.Mailer
	baseURL           string
	now               func() time.Time
	logger            *slog.Logger
	mailWG            sync.WaitGroup
}

type HandlerParams struct {
	Store             store.AfschrijfStore
	ActivityStore     store.ActivityStore
	NotificationStore store.NotificationStore
	Mailer            mail.Mailer
	AppBaseURL        string
	Now               func() time.Time
	Logger            *slog.Logger
}

func NewHandler(params HandlerParams) *Handler {
	now := params.Now
	if now == nil {
		now = time.Now
	}
	logger := params.Logger
	if logger == nil {
		logger = slog.Default()
	}
	return &Handler{
		store:             params.Store,
		activityStore:     params.ActivityStore,
		notificationStore: params.NotificationStore,
		mailer:            params.Mailer,
		baseURL:           params.AppBaseURL,
		now:               now,
		logger:            logger,
	}
}

func (h *Handler) currentOperationalDate() string {
	return afschrijfdomain.CurrentOperationalDate(h.now())
}

func (h *Handler) renderPage(w http.ResponseWriter, r *http.Request, status int, component templ.Component) {
	if status == http.StatusOK {
		handlers.RenderTemplate(w, r, component)
		return
	}
	handlers.RenderStatusTemplate(w, r, status, component)
}

func renderCardPage(w http.ResponseWriter, r *http.Request, status int, title string, component templ.Component) {
	if status == http.StatusOK {
		handlers.RenderCardPage(w, r, title, component)
		return
	}
	handlers.RenderStatusCardPage(w, r, status, title, component)
}

type reservationFormInput struct {
	Date        string
	StartSlot   int
	EndSlot     int
	ResourceIDs []uint
	Grouping    string
	Title       string
	Description string
	Recurrence  string
	Until       string
}

func parseResourceIDs(r *http.Request) ([]uint, error) {
	rawIDs := r.Form["resources"]
	if len(rawIDs) == 0 {
		return nil, errors.New("geen objecten")
	}
	seen := map[uint]bool{}
	ids := make([]uint, 0, len(rawIDs))
	for _, raw := range rawIDs {
		value, err := strconv.ParseUint(strings.TrimSpace(raw), 10, 64)
		if err != nil || value == 0 {
			return nil, errors.New("ongeldig object")
		}
		id := uint(value)
		if seen[id] {
			continue
		}
		seen[id] = true
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		return nil, errors.New("geen objecten")
	}
	return ids, nil
}

func parseReservationForm(r *http.Request, allowRecurrence bool) (reservationFormInput, string) {
	input := reservationFormInput{StartSlot: -1, EndSlot: -1}
	if err := r.ParseForm(); err != nil {
		return input, "Het formulier kon niet worden gelezen."
	}
	input.Date = strings.TrimSpace(r.FormValue("datum"))
	input.Grouping = strings.TrimSpace(r.FormValue("groepering"))
	input.Title = strings.TrimSpace(r.FormValue("titel"))
	input.Description = strings.TrimSpace(r.FormValue("beschrijving"))
	if allowRecurrence {
		input.Recurrence = strings.TrimSpace(r.FormValue("herhaling"))
		input.Until = strings.TrimSpace(r.FormValue("herhalen_tot"))
	}
	if !afschrijfdomain.ValidDate(input.Date) {
		return input, "Kies een geldige datum."
	}
	startSlot, err := afschrijfdomain.ParseSlot(r.FormValue("start"))
	if err != nil {
		return input, "Kies een geldige begintijd."
	}
	input.StartSlot = startSlot
	endSlot, err := afschrijfdomain.ParseSlot(r.FormValue("eind"))
	if err != nil {
		return input, "Kies een geldige eindtijd."
	}
	input.EndSlot = endSlot
	if err := afschrijfdomain.ValidateSlotRange(startSlot, endSlot); err != nil {
		return input, err.Error()
	}
	ids, err := parseResourceIDs(r)
	if err != nil {
		return input, "Kies minimaal één geldig object."
	}
	input.ResourceIDs = ids
	if input.Grouping == "" {
		return input, "Vul een groepering in."
	}
	if len([]rune(input.Grouping)) > maxGroupingLength {
		return input, "De groepering mag maximaal 150 tekens bevatten."
	}
	if input.Title == "" {
		return input, "Vul een titel in."
	}
	if len([]rune(input.Title)) > maxTitleLength {
		return input, "De titel mag maximaal 150 tekens bevatten."
	}
	if len([]rune(input.Description)) > maxDescriptionLength {
		return input, "De beschrijving mag maximaal 1000 tekens bevatten."
	}
	if allowRecurrence {
		if _, err := afschrijfdomain.RecurrenceDates(input.Date, input.Recurrence, input.Until); err != nil {
			return input, err.Error()
		}
	}
	return input, ""
}

func (h *Handler) validateResourceSelection(ids []uint, requireActive bool) (map[uint]store.AfschrijfResource, string) {
	resources, err := h.store.ListResources()
	if err != nil {
		h.logger.Error("Afschrijfmap-objecten laden mislukt", slog.Any("err", err))
		return nil, "De objecten konden niet worden geladen."
	}
	byID := make(map[uint]store.AfschrijfResource, len(*resources))
	for _, resource := range *resources {
		byID[resource.ID] = resource
	}
	for _, id := range ids {
		resource, ok := byID[id]
		if !ok {
			return nil, "Kies geldige objecten."
		}
		if requireActive && !resource.Active {
			return nil, "Een gekozen object is niet meer beschikbaar."
		}
	}
	return byID, ""
}

func resourcesForIDs(ids []uint, byID map[uint]store.AfschrijfResource) []store.AfschrijfResource {
	resources := make([]store.AfschrijfResource, 0, len(ids))
	for _, id := range ids {
		if resource, ok := byID[id]; ok {
			resources = append(resources, resource)
		}
	}
	return resources
}

func (h *Handler) reservationDatesAndConflict(input reservationFormInput, resourcesByID map[uint]store.AfschrijfResource, excludeReservationID uint) ([]string, string, error) {
	dates, err := afschrijfdomain.RecurrenceDates(input.Date, input.Recurrence, input.Until)
	if err != nil {
		return nil, err.Error(), nil
	}
	for _, date := range dates {
		for _, resourceID := range input.ResourceIDs {
			resource := resourcesByID[resourceID]
			conflict, err := h.store.HasReservationConflict([]uint{resourceID}, date, input.StartSlot, input.EndSlot, excludeReservationID)
			if err != nil {
				return nil, "", err
			}
			if conflict {
				return nil, fmt.Sprintf("%s is op %s al gereserveerd of aangevraagd.", resource.Name, afschrijfdomain.DateShortLabel(date)), nil
			}
			blockConflict, err := h.store.HasBlockConflict([]uint{resourceID}, date, input.StartSlot, input.EndSlot)
			if err != nil {
				return nil, "", err
			}
			if blockConflict {
				return nil, fmt.Sprintf("%s is op %s geblokkeerd.", resource.Name, afschrijfdomain.DateShortLabel(date)), nil
			}
		}
	}
	return dates, "", nil
}

func (h *Handler) reservationFormView(input reservationFormInput, reservationID uint, isNew, isAdmin bool, seriesID, message string) (afschrijftemplates.ReservationFormView, error) {
	resources, err := h.store.ListActiveResources()
	if err != nil {
		return afschrijftemplates.ReservationFormView{}, err
	}
	selected := map[uint]bool{}
	for _, id := range input.ResourceIDs {
		selected[id] = true
	}
	options := make([]afschrijftemplates.ResourceOptionView, 0, len(*resources))
	for _, resource := range *resources {
		options = append(options, afschrijftemplates.ResourceOptionView{
			ID:      resource.ID,
			Name:    resource.Name,
			Checked: selected[resource.ID],
		})
	}
	startSlot := input.StartSlot
	if startSlot < 0 || startSlot >= afschrijfdomain.SlotsPerDay {
		startSlot = 12
	}
	endSlot := input.EndSlot
	if endSlot <= 0 || endSlot > afschrijfdomain.SlotsPerDay {
		endSlot = 14
	}
	preview, err := h.reservationPreviewView(input, reservationID)
	if err != nil {
		return afschrijftemplates.ReservationFormView{}, err
	}
	return afschrijftemplates.ReservationFormView{
		IsNew:             isNew,
		IsAdmin:           isAdmin,
		ReservationID:     reservationID,
		Date:              input.Date,
		StartSlot:         strconv.Itoa(startSlot),
		EndSlot:           strconv.Itoa(endSlot),
		StartOptions:      afschrijftemplates.StartTimeOptions(startSlot),
		EndOptions:        afschrijftemplates.EndTimeOptions(endSlot),
		Resources:         options,
		Grouping:          input.Grouping,
		Title:             input.Title,
		Description:       input.Description,
		Recurrence:        input.Recurrence,
		RecurrenceOptions: afschrijftemplates.RecurrenceOptionViews(input.Recurrence),
		RecurrenceUntil:   input.Until,
		SeriesID:          seriesID,
		ErrorMessage:      message,
		Preview:           preview,
	}, nil
}

func hasResource(reservation store.AfschrijfReservation, resourceID uint) bool {
	for _, resource := range reservation.Resources {
		if resource.ID == resourceID {
			return true
		}
	}
	return false
}

func reservationIDs(reservation store.AfschrijfReservation) []uint {
	ids := make([]uint, 0, len(reservation.Resources))
	for _, resource := range reservation.Resources {
		ids = append(ids, resource.ID)
	}
	return ids
}

func displayResourceNames(resources []store.AfschrijfResource) string {
	names := make([]string, 0, len(resources))
	for _, resource := range resources {
		names = append(names, resource.Name)
	}
	if len(names) == 0 {
		return "Geen objecten"
	}
	return strings.Join(names, ", ")
}

func blockDisplayTitle(block store.AfschrijfBlock) string {
	title := strings.TrimSpace(block.Title)
	if title == "" {
		return "Geblokkeerd"
	}
	return title
}

func reservationScheduleBlock(reservation store.AfschrijfReservation) afschrijftemplates.ScheduleBlockView {
	title := reservation.Title
	requester := afschrijftemplates.RequesterName(reservation.User)
	timeLabel := afschrijfdomain.SlotRangeLabel(reservation.StartSlot, reservation.EndSlot)
	return afschrijftemplates.ScheduleBlockView{
		Title:         title,
		RequesterName: requester,
		Status:        reservation.Status,
		DetailURL:     fmt.Sprintf("/leden/afschrijfmap/reservatie/%d", reservation.ID),
		Style:         afschrijftemplates.BlockStyle(reservation.StartSlot, reservation.EndSlot, false),
		Tooltip:       fmt.Sprintf("%s — %s — %s (%s)", title, requester, timeLabel, afschrijftemplates.StatusLabel(reservation.Status)),
		StartSlot:     reservation.StartSlot,
		EndSlot:       reservation.EndSlot,
	}
}

func blockScheduleBlock(block store.AfschrijfBlock) afschrijftemplates.ScheduleBlockView {
	title := blockDisplayTitle(block)
	timeLabel := afschrijfdomain.SlotRangeLabel(block.StartSlot, block.EndSlot)
	tooltip := fmt.Sprintf("Geblokkeerd: %s — %s", title, timeLabel)
	return afschrijftemplates.ScheduleBlockView{
		Title:     title,
		Status:    "blocked",
		DetailURL: fmt.Sprintf("/leden/afschrijfmap/blokkade/%d", block.ID),
		Style:     afschrijftemplates.BlockStyle(block.StartSlot, block.EndSlot, true),
		Tooltip:   tooltip,
		IsBlock:   true,
		StartSlot: block.StartSlot,
		EndSlot:   block.EndSlot,
	}
}

func previewScheduleBlock(startSlot, endSlot int) afschrijftemplates.ScheduleBlockView {
	timeLabel := afschrijfdomain.SlotRangeLabel(startSlot, endSlot)
	return afschrijftemplates.ScheduleBlockView{
		Title:         "Jouw afschrijving",
		RequesterName: timeLabel,
		Status:        "preview",
		Style:         afschrijftemplates.BlockStyle(startSlot, endSlot, false),
		Tooltip:       fmt.Sprintf("Jouw afschrijving — %s", timeLabel),
		StartSlot:     startSlot,
		EndSlot:       endSlot,
	}
}

type timedScheduleBlock struct {
	view      afschrijftemplates.ScheduleBlockView
	startSlot int
	endSlot   int
}

func resourceShortLabels(resources []store.AfschrijfResource) map[uint]string {
	names := make([]string, len(resources))
	for index, resource := range resources {
		names[index] = resource.Name
	}
	abbreviations := afschrijfdomain.AbbreviateNames(names)
	labels := make(map[uint]string, len(resources))
	for index, resource := range resources {
		labels[resource.ID] = abbreviations[index]
	}
	return labels
}

func sortScheduleBlocks(blocks []timedScheduleBlock) []afschrijftemplates.ScheduleBlockView {
	sort.SliceStable(blocks, func(i, j int) bool {
		if blocks[i].startSlot != blocks[j].startSlot {
			return blocks[i].startSlot < blocks[j].startSlot
		}
		if blocks[i].endSlot != blocks[j].endSlot {
			return blocks[i].endSlot < blocks[j].endSlot
		}
		return blocks[i].view.Title < blocks[j].view.Title
	})
	sorted := make([]afschrijftemplates.ScheduleBlockView, 0, len(blocks))
	for _, block := range blocks {
		sorted = append(sorted, block.view)
	}
	return sorted
}

func buildDaySchedule(resources []store.AfschrijfResource, reservations []store.AfschrijfReservation, blocks []store.AfschrijfBlock, date string) afschrijftemplates.ScheduleView {
	shortLabels := resourceShortLabels(resources)
	referenced := map[uint]bool{}
	for _, reservation := range reservations {
		if reservation.Date != date {
			continue
		}
		for _, resource := range reservation.Resources {
			referenced[resource.ID] = true
		}
	}
	for _, block := range blocks {
		if block.Date == date {
			referenced[block.ResourceID] = true
		}
	}
	rows := make([]afschrijftemplates.ScheduleRowView, 0, len(resources))
	for _, resource := range resources {
		if !resource.Active && !referenced[resource.ID] {
			continue
		}
		var timed []timedScheduleBlock
		for _, reservation := range reservations {
			if reservation.Date == date && hasResource(reservation, resource.ID) {
				timed = append(timed, timedScheduleBlock{
					view:      reservationScheduleBlock(reservation),
					startSlot: reservation.StartSlot,
					endSlot:   reservation.EndSlot,
				})
			}
		}
		for _, block := range blocks {
			if block.Date == date && block.ResourceID == resource.ID {
				timed = append(timed, timedScheduleBlock{
					view:      blockScheduleBlock(block),
					startSlot: block.StartSlot,
					endSlot:   block.EndSlot,
				})
			}
		}
		subLabel := ""
		if !resource.Active {
			subLabel = "Inactief"
		}
		row := afschrijftemplates.ScheduleRowView{
			Label:      resource.Name,
			ShortLabel: shortLabels[resource.ID],
			SubLabel:   subLabel,
			Link:       fmt.Sprintf("/leden/afschrijfmap/object/%d?start=%s", resource.ID, date),
			Blocks:     sortScheduleBlocks(timed),
		}
		if resource.Active {
			row.ReserveDate = date
			row.ReserveResourceID = resource.ID
		}
		rows = append(rows, row)
	}
	return afschrijftemplates.ScheduleView{
		Rows:      rows,
		EmptyText: "Er zijn nog geen actieve objecten om te reserveren.",
	}
}

func buildResourceSchedule(resource store.AfschrijfResource, dates []string, reservations []store.AfschrijfReservation, blocks []store.AfschrijfBlock, today string) afschrijftemplates.ScheduleView {
	rows := make([]afschrijftemplates.ScheduleRowView, 0, len(dates))
	for _, date := range dates {
		var timed []timedScheduleBlock
		for _, reservation := range reservations {
			if reservation.Date == date && hasResource(reservation, resource.ID) {
				timed = append(timed, timedScheduleBlock{
					view:      reservationScheduleBlock(reservation),
					startSlot: reservation.StartSlot,
					endSlot:   reservation.EndSlot,
				})
			}
		}
		for _, block := range blocks {
			if block.Date == date && block.ResourceID == resource.ID {
				timed = append(timed, timedScheduleBlock{
					view:      blockScheduleBlock(block),
					startSlot: block.StartSlot,
					endSlot:   block.EndSlot,
				})
			}
		}
		subLabel := ""
		if date == today {
			subLabel = "Vandaag"
		}
		row := afschrijftemplates.ScheduleRowView{
			Label:      afschrijfdomain.DateShortLabel(date),
			ShortLabel: afschrijfdomain.DateCompactLabel(date),
			SubLabel:   subLabel,
			Blocks:     sortScheduleBlocks(timed),
		}
		if resource.Active {
			row.ReserveDate = date
			row.ReserveResourceID = resource.ID
		}
		rows = append(rows, row)
	}
	return afschrijftemplates.ScheduleView{Rows: rows}
}

func (h *Handler) reservationPreviewView(input reservationFormInput, excludeReservationID uint) (afschrijftemplates.ReservationPreviewView, error) {
	view := afschrijftemplates.ReservationPreviewView{}
	if !afschrijfdomain.ValidDate(input.Date) {
		view.Message = "Kies een datum om een voorbeeld te zien."
		return view, nil
	}
	if err := afschrijfdomain.ValidateSlotRange(input.StartSlot, input.EndSlot); err != nil {
		view.Message = "Kies een geldige begintijd en eindtijd om een voorbeeld te zien."
		return view, nil
	}
	if len(input.ResourceIDs) == 0 {
		view.Message = "Kies minimaal één object om een voorbeeld te zien."
		return view, nil
	}
	activeResources, err := h.store.ListActiveResources()
	if err != nil {
		return view, err
	}
	allResources, err := h.store.ListResources()
	if err != nil {
		return view, err
	}
	shortLabels := resourceShortLabels(*allResources)
	selected := map[uint]bool{}
	for _, id := range input.ResourceIDs {
		selected[id] = true
	}
	selectedResources := make([]store.AfschrijfResource, 0, len(input.ResourceIDs))
	for _, resource := range *activeResources {
		if selected[resource.ID] {
			selectedResources = append(selectedResources, resource)
		}
	}
	if len(selectedResources) == 0 {
		view.Message = "Kies geldige objecten om een voorbeeld te zien."
		return view, nil
	}
	reservations, err := h.store.ListActiveReservationsBetween(input.Date, input.Date)
	if err != nil {
		return view, err
	}
	blocks, err := h.store.ListBlocksBetween(input.Date, input.Date)
	if err != nil {
		return view, err
	}
	rows := make([]afschrijftemplates.ScheduleRowView, 0, len(selectedResources))
	for _, resource := range selectedResources {
		var timed []timedScheduleBlock
		for _, reservation := range *reservations {
			if reservation.ID == excludeReservationID {
				continue
			}
			if reservation.Date == input.Date && hasResource(reservation, resource.ID) {
				timed = append(timed, timedScheduleBlock{
					view:      reservationScheduleBlock(reservation),
					startSlot: reservation.StartSlot,
					endSlot:   reservation.EndSlot,
				})
			}
		}
		for _, block := range *blocks {
			if block.Date == input.Date && block.ResourceID == resource.ID {
				timed = append(timed, timedScheduleBlock{
					view:      blockScheduleBlock(block),
					startSlot: block.StartSlot,
					endSlot:   block.EndSlot,
				})
			}
		}
		timed = append(timed, timedScheduleBlock{
			view:      previewScheduleBlock(input.StartSlot, input.EndSlot),
			startSlot: input.StartSlot,
			endSlot:   input.EndSlot,
		})
		rows = append(rows, afschrijftemplates.ScheduleRowView{
			Label:      resource.Name,
			ShortLabel: shortLabels[resource.ID],
			Blocks:     sortScheduleBlocks(timed),
		})
	}
	view.Summary = fmt.Sprintf("%s · %s", afschrijfdomain.DateLongLabel(input.Date), afschrijfdomain.SlotRangeLabel(input.StartSlot, input.EndSlot))
	view.Schedule = afschrijftemplates.ScheduleView{Rows: rows}
	return view, nil
}

func (h *Handler) ReservationPreview(w http.ResponseWriter, r *http.Request) {
	input := reservationFormInput{StartSlot: -1, EndSlot: -1}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Het formulier kon niet worden gelezen.", http.StatusBadRequest)
		return
	}
	input.Date = strings.TrimSpace(r.FormValue("datum"))
	if startSlot, err := afschrijfdomain.ParseSlot(r.FormValue("start")); err == nil {
		input.StartSlot = startSlot
	}
	if endSlot, err := afschrijfdomain.ParseSlot(r.FormValue("eind")); err == nil {
		input.EndSlot = endSlot
	}
	if ids, err := parseResourceIDs(r); err == nil {
		input.ResourceIDs = ids
	}
	excludeID := uint(0)
	if rawID := strings.TrimSpace(r.FormValue("reservation_id")); rawID != "" {
		if value, err := strconv.ParseUint(rawID, 10, 64); err == nil {
			excludeID = uint(value)
		}
	}
	preview, err := h.reservationPreviewView(input, excludeID)
	if err != nil {
		h.logger.Error("Reserveringsvoorbeeld laden mislukt", slog.Any("err", err))
		http.Error(w, "Het voorbeeld kon niet worden geladen.", http.StatusInternalServerError)
		return
	}
	handlers.RenderTemplate(w, r, afschrijftemplates.ReservationPreview(preview))
}

func reservationItemView(reservation store.AfschrijfReservation) afschrijftemplates.ReservationItemView {
	return afschrijftemplates.ReservationItemView{
		Reservation:   reservation,
		DateLabel:     afschrijfdomain.DateLongLabel(reservation.Date),
		TimeLabel:     afschrijfdomain.SlotRangeLabel(reservation.StartSlot, reservation.EndSlot),
		ResourceNames: displayResourceNames(reservation.Resources),
		StatusLabel:   afschrijftemplates.StatusLabel(reservation.Status),
		StatusClass:   afschrijftemplates.StatusBadgeClass(reservation.Status),
		RequesterName: afschrijftemplates.RequesterName(reservation.User),
	}
}

func (h *Handler) Day(w http.ResponseWriter, r *http.Request) {
	date := strings.TrimSpace(r.URL.Query().Get("datum"))
	if date == "" {
		date = h.currentOperationalDate()
	} else if !afschrijfdomain.ValidDate(date) {
		http.Error(w, "Ongeldige datum", http.StatusBadRequest)
		return
	}
	prevDate, _ := afschrijfdomain.AddDays(date, -1)
	nextDate, _ := afschrijfdomain.AddDays(date, 1)
	resources, err := h.store.ListResources()
	if err != nil {
		http.Error(w, "Error getting resources", http.StatusInternalServerError)
		return
	}
	reservations, err := h.store.ListActiveReservationsBetween(date, date)
	if err != nil {
		http.Error(w, "Error getting reservations", http.StatusInternalServerError)
		return
	}
	blocks, err := h.store.ListBlocksBetween(date, date)
	if err != nil {
		http.Error(w, "Error getting blocks", http.StatusInternalServerError)
		return
	}
	view := afschrijftemplates.DayPageView{
		Date:      date,
		DateLabel: afschrijfdomain.DateLongLabel(date),
		PrevDate:  prevDate,
		NextDate:  nextDate,
		TodayDate: h.currentOperationalDate(),
		Schedule:  buildDaySchedule(*resources, *reservations, *blocks, date),
		IsAdmin:   middleware.IsAdmin(r.Context()),
	}
	if handlers.IsHTMX(r) {
		handlers.RenderTemplate(w, r, afschrijftemplates.DayContent(view))
		return
	}
	h.renderPage(w, r, http.StatusOK, afschrijftemplates.DayPage(view))
}

func (h *Handler) Resource(w http.ResponseWriter, r *http.Request) {
	id, err := handlers.ParsePathID(r, "resourceId")
	if err != nil {
		http.NotFound(w, r)
		return
	}
	resource, err := h.store.GetResource(id)
	if err != nil {
		http.Error(w, "Error getting resource", http.StatusInternalServerError)
		return
	}
	if resource == nil {
		http.NotFound(w, r)
		return
	}
	startDate := strings.TrimSpace(r.URL.Query().Get("start"))
	today := h.currentOperationalDate()
	if startDate == "" {
		startDate = today
	} else if !afschrijfdomain.ValidDate(startDate) {
		http.Error(w, "Ongeldige datum", http.StatusBadRequest)
		return
	}
	newDate := startDate
	if newDate < today {
		newDate = today
	}
	dates, err := afschrijfdomain.DateRange(startDate, 14)
	if err != nil {
		http.Error(w, "Ongeldige datum", http.StatusBadRequest)
		return
	}
	endDate := dates[len(dates)-1]
	prevStart, _ := afschrijfdomain.AddDays(startDate, -14)
	nextStart, _ := afschrijfdomain.AddDays(startDate, 14)
	reservations, err := h.store.ListActiveReservationsBetween(startDate, endDate)
	if err != nil {
		http.Error(w, "Error getting reservations", http.StatusInternalServerError)
		return
	}
	blocks, err := h.store.ListBlocksBetween(startDate, endDate)
	if err != nil {
		http.Error(w, "Error getting blocks", http.StatusInternalServerError)
		return
	}
	view := afschrijftemplates.ResourcePageView{
		Resource:   *resource,
		StartDate:  startDate,
		EndDate:    endDate,
		RangeLabel: afschrijfdomain.DateRangeLabel(startDate, endDate),
		PrevStart:  prevStart,
		NextStart:  nextStart,
		NewDate:    newDate,
		Schedule:   buildResourceSchedule(*resource, dates, *reservations, *blocks, today),
		IsAdmin:    middleware.IsAdmin(r.Context()),
	}
	if handlers.IsHTMX(r) {
		handlers.RenderTemplate(w, r, afschrijftemplates.ResourceContent(view))
		return
	}
	h.renderPage(w, r, http.StatusOK, afschrijftemplates.ResourcePage(view))
}

func (h *Handler) ReservationPopup(w http.ResponseWriter, r *http.Request) {
	id, err := handlers.ParsePathID(r, "reservationId")
	if err != nil {
		http.NotFound(w, r)
		return
	}
	reservation, err := h.store.GetReservation(id)
	if err != nil {
		http.Error(w, "Error getting reservation", http.StatusInternalServerError)
		return
	}
	if reservation == nil {
		http.NotFound(w, r)
		return
	}
	user := middleware.GetUser(r.Context())
	view := afschrijftemplates.ReservationDetailView{
		ID:            reservation.ID,
		Title:         reservation.Title,
		Description:   reservation.Description,
		Grouping:      reservation.Grouping,
		RequesterName: afschrijftemplates.RequesterName(reservation.User),
		DateLabel:     afschrijfdomain.DateLongLabel(reservation.Date),
		TimeLabel:     afschrijfdomain.SlotRangeLabel(reservation.StartSlot, reservation.EndSlot),
		ResourceNames: displayResourceNames(reservation.Resources),
		StatusLabel:   afschrijftemplates.StatusLabel(reservation.Status),
		StatusClass:   afschrijftemplates.StatusBadgeClass(reservation.Status),
		CanEdit:       user != nil && reservation.UserID == user.ID && reservation.Status == store.ReservationStatusPending,
		IsSeries:      reservation.SeriesID != "",
	}
	handlers.RenderTemplate(w, r, components.Popup("Reservering", afschrijftemplates.ReservationPopup(view)))
}

func (h *Handler) BlockPopup(w http.ResponseWriter, r *http.Request) {
	id, err := handlers.ParsePathID(r, "blockId")
	if err != nil {
		http.NotFound(w, r)
		return
	}
	block, err := h.store.GetBlock(id)
	if err != nil {
		http.Error(w, "Error getting block", http.StatusInternalServerError)
		return
	}
	if block == nil {
		http.NotFound(w, r)
		return
	}
	resourceName := "Onbekend object"
	if resource, err := h.store.GetResource(block.ResourceID); err == nil && resource != nil {
		resourceName = resource.Name
	}
	timeLabel := afschrijfdomain.SlotRangeLabel(block.StartSlot, block.EndSlot)
	if block.StartSlot == 0 && block.EndSlot == afschrijfdomain.SlotsPerDay {
		timeLabel = "Hele dag"
	}
	view := afschrijftemplates.BlockDetailView{
		Title:        blockDisplayTitle(*block),
		DateLabel:    afschrijfdomain.DateLongLabel(block.Date),
		TimeLabel:    timeLabel,
		ResourceName: resourceName,
		IsSeries:     block.SeriesID != "",
	}
	handlers.RenderTemplate(w, r, components.Popup("Geblokkeerd", afschrijftemplates.BlockPopup(view)))
}

func (h *Handler) MyReservations(w http.ResponseWriter, r *http.Request) {
	user := middleware.GetUser(r.Context())
	if user == nil {
		http.Error(w, "Niet ingelogd", http.StatusUnauthorized)
		return
	}
	reservations, err := h.store.ListReservationsByUser(user.ID)
	if err != nil {
		http.Error(w, "Error getting reservations", http.StatusInternalServerError)
		return
	}
	view := afschrijftemplates.MyReservationsView{
		Pending:   []afschrijftemplates.ReservationItemView{},
		Approved:  []afschrijftemplates.ReservationItemView{},
		Archived:  []afschrijftemplates.ReservationItemView{},
		Saved:     r.URL.Query().Get("saved") == "1",
		Cancelled: r.URL.Query().Get("geannuleerd") == "1",
	}
	for _, reservation := range *reservations {
		item := reservationItemView(reservation)
		switch reservation.Status {
		case store.ReservationStatusPending:
			item.CanEdit = true
			item.CanCancel = true
			view.Pending = append(view.Pending, item)
		case store.ReservationStatusApproved:
			view.Approved = append(view.Approved, item)
		default:
			view.Archived = append(view.Archived, item)
		}
	}
	sort.SliceStable(view.Archived, func(i, j int) bool {
		left := view.Archived[i].Reservation
		right := view.Archived[j].Reservation
		if left.Date != right.Date {
			return left.Date > right.Date
		}
		return left.ID > right.ID
	})
	h.renderPage(w, r, http.StatusOK, afschrijftemplates.MyReservationsPage(view))
}

func (h *Handler) NewReservation(w http.ResponseWriter, r *http.Request) {
	user := middleware.GetUser(r.Context())
	if user == nil {
		http.Error(w, "Niet ingelogd", http.StatusUnauthorized)
		return
	}
	date := strings.TrimSpace(r.URL.Query().Get("datum"))
	if !afschrijfdomain.ValidDate(date) {
		date = h.currentOperationalDate()
	}
	input := reservationFormInput{
		Date:      date,
		StartSlot: 12,
		EndSlot:   14,
	}
	if rawStart := strings.TrimSpace(r.URL.Query().Get("start")); rawStart != "" {
		if startSlot, err := afschrijfdomain.ParseSlot(rawStart); err == nil && startSlot >= 0 && startSlot < afschrijfdomain.SlotsPerDay {
			input.StartSlot = startSlot
			input.EndSlot = startSlot + 1
		}
	}
	if rawEnd := strings.TrimSpace(r.URL.Query().Get("eind")); rawEnd != "" {
		if endSlot, err := afschrijfdomain.ParseSlot(rawEnd); err == nil && afschrijfdomain.ValidateSlotRange(input.StartSlot, endSlot) == nil {
			input.EndSlot = endSlot
		}
	}
	if rawObject := strings.TrimSpace(r.URL.Query().Get("object")); rawObject != "" {
		if id, err := strconv.ParseUint(rawObject, 10, 64); err == nil && id > 0 {
			input.ResourceIDs = []uint{uint(id)}
		}
	}
	view, err := h.reservationFormView(input, 0, true, middleware.IsAdmin(r.Context()), "", "")
	if err != nil {
		http.Error(w, "Error loading resources", http.StatusInternalServerError)
		return
	}
	h.renderPage(w, r, http.StatusOK, afschrijftemplates.ReservationFormPage(view))
}

func (h *Handler) CreateReservation(w http.ResponseWriter, r *http.Request) {
	user := middleware.GetUser(r.Context())
	if user == nil {
		http.Error(w, "Niet ingelogd", http.StatusUnauthorized)
		return
	}
	isAdmin := middleware.IsAdmin(r.Context())
	input, message := parseReservationForm(r, true)
	renderError := func(status int, message string) {
		view, viewErr := h.reservationFormView(input, 0, true, isAdmin, "", message)
		if viewErr != nil {
			http.Error(w, "Error loading resources", http.StatusInternalServerError)
			return
		}
		h.renderPage(w, r, status, afschrijftemplates.ReservationFormPage(view))
	}
	if message != "" {
		renderError(http.StatusBadRequest, message)
		return
	}
	resourcesByID, resourceMessage := h.validateResourceSelection(input.ResourceIDs, true)
	if resourceMessage != "" {
		renderError(http.StatusBadRequest, resourceMessage)
		return
	}
	dates, conflictMessage, err := h.reservationDatesAndConflict(input, resourcesByID, 0)
	if err != nil {
		h.logger.Error("Reserveringsconflict controleren mislukt", slog.Any("err", err))
		renderError(http.StatusInternalServerError, "De beschikbaarheid kon niet worden gecontroleerd.")
		return
	}
	if conflictMessage != "" {
		renderError(http.StatusBadRequest, conflictMessage)
		return
	}
	seriesID := ""
	if input.Recurrence != "" && len(dates) > 1 {
		seriesID, err = afschrijfdomain.NewSeriesID()
		if err != nil {
			h.logger.Error("Reeks-id genereren mislukt", slog.Any("err", err))
			renderError(http.StatusInternalServerError, "De reservering kon niet worden aangemaakt.")
			return
		}
	}
	status := store.ReservationStatusPending
	reservations := make([]*store.AfschrijfReservation, 0, len(dates))
	for _, date := range dates {
		reservations = append(reservations, &store.AfschrijfReservation{
			UserID:      user.ID,
			Grouping:    input.Grouping,
			Title:       input.Title,
			Description: input.Description,
			Date:        date,
			StartSlot:   input.StartSlot,
			EndSlot:     input.EndSlot,
			Status:      status,
			SeriesID:    seriesID,
		})
	}
	if err := h.store.CreateReservations(reservations, input.ResourceIDs); err != nil {
		h.logger.Error("Reservering opslaan mislukt", slog.Any("err", err))
		renderError(http.StatusInternalServerError, "De reservering kon niet worden opgeslagen.")
		return
	}
	resources := resourcesForIDs(input.ResourceIDs, resourcesByID)
	if len(reservations) > 0 {
		summary := fmt.Sprintf("Reservering “%s” aangemaakt", input.Title)
		if len(reservations) > 1 {
			summary = fmt.Sprintf("Reservering “%s” als reeks aangemaakt", input.Title)
		}
		handlers.RecordActivity(h.activityStore, r, "afschrijfmap", "reservation_created", reservations[0].ID, summary)
		h.sendReservationConfirmation(r, *user, *reservations[0], resources, dates)
	}
	http.Redirect(w, r, "/leden/afschrijfmap/mijn?saved=1", http.StatusSeeOther)
}

func (h *Handler) EditReservation(w http.ResponseWriter, r *http.Request) {
	id, err := handlers.ParsePathID(r, "reservationId")
	if err != nil {
		http.NotFound(w, r)
		return
	}
	reservation, err := h.store.GetReservation(id)
	if err != nil {
		http.Error(w, "Error getting reservation", http.StatusInternalServerError)
		return
	}
	if reservation == nil {
		http.NotFound(w, r)
		return
	}
	user := middleware.GetUser(r.Context())
	if user == nil || reservation.UserID != user.ID {
		http.NotFound(w, r)
		return
	}
	if reservation.Status != store.ReservationStatusPending {
		http.Error(w, "Deze reservering kan niet meer worden bewerkt.", http.StatusForbidden)
		return
	}
	input := reservationFormInput{
		Date:        reservation.Date,
		StartSlot:   reservation.StartSlot,
		EndSlot:     reservation.EndSlot,
		ResourceIDs: reservationIDs(*reservation),
		Grouping:    reservation.Grouping,
		Title:       reservation.Title,
		Description: reservation.Description,
	}
	view, err := h.reservationFormView(input, reservation.ID, false, middleware.IsAdmin(r.Context()), reservation.SeriesID, "")
	if err != nil {
		http.Error(w, "Error loading resources", http.StatusInternalServerError)
		return
	}
	h.renderPage(w, r, http.StatusOK, afschrijftemplates.ReservationFormPage(view))
}

func (h *Handler) UpdateReservation(w http.ResponseWriter, r *http.Request) {
	id, err := handlers.ParsePathID(r, "reservationId")
	if err != nil {
		http.NotFound(w, r)
		return
	}
	reservation, err := h.store.GetReservation(id)
	if err != nil {
		http.Error(w, "Error getting reservation", http.StatusInternalServerError)
		return
	}
	if reservation == nil {
		http.NotFound(w, r)
		return
	}
	user := middleware.GetUser(r.Context())
	if user == nil || reservation.UserID != user.ID {
		http.NotFound(w, r)
		return
	}
	if reservation.Status != store.ReservationStatusPending {
		http.Error(w, "Deze reservering kan niet meer worden bewerkt.", http.StatusForbidden)
		return
	}
	input, message := parseReservationForm(r, false)
	renderError := func(status int, message string) {
		view, viewErr := h.reservationFormView(input, reservation.ID, false, middleware.IsAdmin(r.Context()), reservation.SeriesID, message)
		if viewErr != nil {
			http.Error(w, "Error loading resources", http.StatusInternalServerError)
			return
		}
		h.renderPage(w, r, status, afschrijftemplates.ReservationFormPage(view))
	}
	if message != "" {
		renderError(http.StatusBadRequest, message)
		return
	}
	resourcesByID, resourceMessage := h.validateResourceSelection(input.ResourceIDs, true)
	if resourceMessage != "" {
		renderError(http.StatusBadRequest, resourceMessage)
		return
	}
	_, conflictMessage, err := h.reservationDatesAndConflict(input, resourcesByID, reservation.ID)
	if err != nil {
		h.logger.Error("Reserveringsconflict controleren mislukt", slog.Any("err", err))
		renderError(http.StatusInternalServerError, "De beschikbaarheid kon niet worden gecontroleerd.")
		return
	}
	if conflictMessage != "" {
		renderError(http.StatusBadRequest, conflictMessage)
		return
	}
	updated := *reservation
	updated.Grouping = input.Grouping
	updated.Title = input.Title
	updated.Description = input.Description
	updated.Date = input.Date
	updated.StartSlot = input.StartSlot
	updated.EndSlot = input.EndSlot
	if err := h.store.UpdateReservation(&updated, input.ResourceIDs); err != nil {
		h.logger.Error("Reservering bijwerken mislukt", slog.Any("err", err))
		renderError(http.StatusInternalServerError, "De reservering kon niet worden opgeslagen.")
		return
	}
	handlers.RecordActivity(h.activityStore, r, "afschrijfmap", "reservation_updated", updated.ID, fmt.Sprintf("Reservering “%s” aangepast", updated.Title))
	http.Redirect(w, r, "/leden/afschrijfmap/mijn?saved=1", http.StatusSeeOther)
}

func (h *Handler) CancelReservation(w http.ResponseWriter, r *http.Request) {
	id, err := handlers.ParsePathID(r, "reservationId")
	if err != nil {
		http.NotFound(w, r)
		return
	}
	reservation, err := h.store.GetReservation(id)
	if err != nil {
		http.Error(w, "Error getting reservation", http.StatusInternalServerError)
		return
	}
	if reservation == nil {
		http.NotFound(w, r)
		return
	}
	user := middleware.GetUser(r.Context())
	if user == nil || reservation.UserID != user.ID {
		http.NotFound(w, r)
		return
	}
	if reservation.Status != store.ReservationStatusPending {
		http.Error(w, "Alleen een openstaande aanvraag kan worden geannuleerd.", http.StatusForbidden)
		return
	}
	if err := h.store.UpdateReservationStatus(reservation.ID, store.ReservationStatusCancelled); err != nil {
		h.logger.Error("Reservering annuleren mislukt", slog.Any("err", err))
		http.Error(w, "Error cancelling reservation", http.StatusInternalServerError)
		return
	}
	reservation.Status = store.ReservationStatusCancelled
	handlers.RecordActivity(h.activityStore, r, "afschrijfmap", "reservation_cancelled", reservation.ID, fmt.Sprintf("Reservering “%s” geannuleerd", reservation.Title))
	h.sendReservationCancelled(r, *user, *reservation, reservation.Resources)
	http.Redirect(w, r, "/leden/afschrijfmap/mijn?geannuleerd=1", http.StatusSeeOther)
}

package afschrijfmap

import (
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	afschrijfdomain "sjb_site/internal/afschrijfmap"
	"sjb_site/internal/handlers"
	"sjb_site/internal/store"
	afschrijftemplates "sjb_site/internal/templates/afschrijfmap"
)

func (h *Handler) AdminIndex(w http.ResponseWriter, r *http.Request) {
	pending, err := h.store.ListPendingReservations()
	if err != nil {
		http.Error(w, "Error getting reservations", http.StatusInternalServerError)
		return
	}
	upcoming, err := h.store.ListApprovedReservationsFrom(h.currentOperationalDate())
	if err != nil {
		http.Error(w, "Error getting reservations", http.StatusInternalServerError)
		return
	}
	view := afschrijftemplates.AdminIndexView{
		Pending:  make([]afschrijftemplates.ReservationItemView, 0, len(*pending)),
		Upcoming: make([]afschrijftemplates.ReservationItemView, 0, len(*upcoming)),
	}
	for _, reservation := range *pending {
		view.Pending = append(view.Pending, reservationItemView(reservation))
	}
	for _, reservation := range *upcoming {
		view.Upcoming = append(view.Upcoming, reservationItemView(reservation))
	}
	query := r.URL.Query()
	switch {
	case query.Get("goedgekeurd") == "1":
		view.Notice = "Reservering goedgekeurd."
	case query.Get("afgewezen") == "1":
		view.Notice = "Reservering afgewezen."
	case query.Get("geannuleerd") == "1":
		view.Notice = "Reservering geannuleerd."
	case query.Get("fout") == "bezet":
		view.ErrorMessage = "De reservering kon niet worden goedgekeurd: het tijdslot is inmiddels bezet of geblokkeerd."
	}
	renderCardPage(w, r, http.StatusOK, "Sint Jansbrug - Afschrijfmap beheren", afschrijftemplates.AdminIndex(view))
}

func (h *Handler) loadReservationForAdmin(w http.ResponseWriter, r *http.Request) (*store.AfschrijfReservation, bool) {
	id, err := handlers.ParsePathID(r, "reservationId")
	if err != nil {
		http.NotFound(w, r)
		return nil, false
	}
	reservation, err := h.store.GetReservation(id)
	if err != nil {
		http.Error(w, "Error getting reservation", http.StatusInternalServerError)
		return nil, false
	}
	if reservation == nil {
		http.NotFound(w, r)
		return nil, false
	}
	return reservation, true
}

func (h *Handler) AdminApproveReservation(w http.ResponseWriter, r *http.Request) {
	reservation, ok := h.loadReservationForAdmin(w, r)
	if !ok {
		return
	}
	if reservation.Status != store.ReservationStatusPending {
		http.Redirect(w, r, "/admin/afschrijfmap", http.StatusSeeOther)
		return
	}
	ids := reservationIDs(*reservation)
	resourceConflict, err := h.store.HasReservationConflict(ids, reservation.Date, reservation.StartSlot, reservation.EndSlot, reservation.ID)
	if err != nil {
		h.logger.Error("Reserveringsconflict controleren mislukt", slog.Any("err", err))
		http.Error(w, "Error checking reservation conflict", http.StatusInternalServerError)
		return
	}
	blockConflict := false
	if !resourceConflict {
		blockConflict, err = h.store.HasBlockConflict(ids, reservation.Date, reservation.StartSlot, reservation.EndSlot)
		if err != nil {
			h.logger.Error("Blokkadeconflict controleren mislukt", slog.Any("err", err))
			http.Error(w, "Error checking block conflict", http.StatusInternalServerError)
			return
		}
	}
	if resourceConflict || blockConflict {
		http.Redirect(w, r, "/admin/afschrijfmap?fout=bezet", http.StatusSeeOther)
		return
	}
	if err := h.store.UpdateReservationStatus(reservation.ID, store.ReservationStatusApproved); err != nil {
		h.logger.Error("Reservering goedkeuren mislukt", slog.Any("err", err))
		http.Error(w, "Error approving reservation", http.StatusInternalServerError)
		return
	}
	reservation.Status = store.ReservationStatusApproved
	handlers.RecordActivity(h.activityStore, r, "afschrijfmap", "reservation_approved", reservation.ID, fmt.Sprintf("Reservering “%s” goedgekeurd", reservation.Title))
	h.sendReservationApproved(r, reservation.User, *reservation, reservation.Resources)
	http.Redirect(w, r, "/admin/afschrijfmap?goedgekeurd=1", http.StatusSeeOther)
}

func (h *Handler) AdminRejectReservation(w http.ResponseWriter, r *http.Request) {
	reservation, ok := h.loadReservationForAdmin(w, r)
	if !ok {
		return
	}
	if reservation.Status != store.ReservationStatusPending {
		http.Redirect(w, r, "/admin/afschrijfmap", http.StatusSeeOther)
		return
	}
	if err := h.store.UpdateReservationStatus(reservation.ID, store.ReservationStatusRejected); err != nil {
		h.logger.Error("Reservering afwijzen mislukt", slog.Any("err", err))
		http.Error(w, "Error rejecting reservation", http.StatusInternalServerError)
		return
	}
	reservation.Status = store.ReservationStatusRejected
	handlers.RecordActivity(h.activityStore, r, "afschrijfmap", "reservation_rejected", reservation.ID, fmt.Sprintf("Reservering “%s” afgewezen", reservation.Title))
	h.sendReservationRejected(r, reservation.User, *reservation, reservation.Resources)
	http.Redirect(w, r, "/admin/afschrijfmap?afgewezen=1", http.StatusSeeOther)
}

func (h *Handler) AdminCancelReservation(w http.ResponseWriter, r *http.Request) {
	reservation, ok := h.loadReservationForAdmin(w, r)
	if !ok {
		return
	}
	if reservation.Status != store.ReservationStatusPending && reservation.Status != store.ReservationStatusApproved {
		http.Redirect(w, r, "/admin/afschrijfmap", http.StatusSeeOther)
		return
	}
	if err := h.store.UpdateReservationStatus(reservation.ID, store.ReservationStatusCancelled); err != nil {
		h.logger.Error("Reservering annuleren mislukt", slog.Any("err", err))
		http.Error(w, "Error cancelling reservation", http.StatusInternalServerError)
		return
	}
	reservation.Status = store.ReservationStatusCancelled
	handlers.RecordActivity(h.activityStore, r, "afschrijfmap", "reservation_cancelled", reservation.ID, fmt.Sprintf("Reservering “%s” geannuleerd", reservation.Title))
	h.sendReservationCancelled(r, reservation.User, *reservation, reservation.Resources)
	http.Redirect(w, r, "/admin/afschrijfmap?geannuleerd=1", http.StatusSeeOther)
}

func validateResourceName(name string) string {
	if name == "" {
		return "Vul een naam in."
	}
	if len([]rune(name)) > maxResourceNameLen {
		return "De naam mag maximaal 255 tekens bevatten."
	}
	return ""
}

func (h *Handler) renderResourceForm(w http.ResponseWriter, r *http.Request, status int, view afschrijftemplates.ResourceFormView) {
	title := "Sint Jansbrug - Object bewerken"
	if view.IsNew {
		title = "Sint Jansbrug - Nieuw object"
	}
	renderCardPage(w, r, status, title, afschrijftemplates.AdminResourceForm(view))
}

func (h *Handler) AdminResources(w http.ResponseWriter, r *http.Request) {
	resources, err := h.store.ListResources()
	if err != nil {
		http.Error(w, "Error getting resources", http.StatusInternalServerError)
		return
	}
	renderCardPage(w, r, http.StatusOK, "Sint Jansbrug - Objecten beheren", afschrijftemplates.AdminResources(afschrijftemplates.AdminResourcesView{
		Resources: *resources,
		Saved:     r.URL.Query().Get("opgeslagen") == "1",
		Deleted:   r.URL.Query().Get("verwijderd") == "1",
	}))
}

func (h *Handler) AdminNewResource(w http.ResponseWriter, r *http.Request) {
	h.renderResourceForm(w, r, http.StatusOK, afschrijftemplates.ResourceFormView{
		IsNew:    true,
		Resource: store.AfschrijfResource{Active: true},
	})
}

func (h *Handler) AdminCreateResource(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		h.renderResourceForm(w, r, http.StatusBadRequest, afschrijftemplates.ResourceFormView{
			IsNew:        true,
			Resource:     store.AfschrijfResource{Active: true},
			ErrorMessage: "Het formulier kon niet worden gelezen.",
		})
		return
	}
	name := strings.TrimSpace(r.FormValue("name"))
	active := r.FormValue("active") == "1"
	view := afschrijftemplates.ResourceFormView{
		IsNew:    true,
		Resource: store.AfschrijfResource{Name: name, Active: active},
	}
	if message := validateResourceName(name); message != "" {
		view.ErrorMessage = message
		h.renderResourceForm(w, r, http.StatusBadRequest, view)
		return
	}
	resource := &store.AfschrijfResource{Name: name, Active: active}
	if err := h.store.CreateResource(resource); err != nil {
		h.logger.Error("Object aanmaken mislukt", slog.Any("err", err))
		view.ErrorMessage = "Het object kon niet worden opgeslagen."
		h.renderResourceForm(w, r, http.StatusInternalServerError, view)
		return
	}
	handlers.RecordActivity(h.activityStore, r, "afschrijfmap", "resource_created", resource.ID, fmt.Sprintf("Object “%s” aangemaakt", resource.Name))
	http.Redirect(w, r, "/admin/afschrijfmap/objecten?opgeslagen=1", http.StatusSeeOther)
}

func (h *Handler) loadResourceForAdmin(w http.ResponseWriter, r *http.Request) (*store.AfschrijfResource, bool) {
	id, err := handlers.ParsePathID(r, "resourceId")
	if err != nil {
		http.NotFound(w, r)
		return nil, false
	}
	resource, err := h.store.GetResource(id)
	if err != nil {
		http.Error(w, "Error getting resource", http.StatusInternalServerError)
		return nil, false
	}
	if resource == nil {
		http.NotFound(w, r)
		return nil, false
	}
	return resource, true
}

func (h *Handler) AdminEditResource(w http.ResponseWriter, r *http.Request) {
	resource, ok := h.loadResourceForAdmin(w, r)
	if !ok {
		return
	}
	h.renderResourceForm(w, r, http.StatusOK, afschrijftemplates.ResourceFormView{Resource: *resource})
}

func (h *Handler) AdminUpdateResource(w http.ResponseWriter, r *http.Request) {
	resource, ok := h.loadResourceForAdmin(w, r)
	if !ok {
		return
	}
	if err := r.ParseForm(); err != nil {
		h.renderResourceForm(w, r, http.StatusBadRequest, afschrijftemplates.ResourceFormView{
			Resource:     *resource,
			ErrorMessage: "Het formulier kon niet worden gelezen.",
		})
		return
	}
	name := strings.TrimSpace(r.FormValue("name"))
	active := r.FormValue("active") == "1"
	view := afschrijftemplates.ResourceFormView{
		Resource: store.AfschrijfResource{ID: resource.ID, Name: name, Active: active},
	}
	if message := validateResourceName(name); message != "" {
		view.ErrorMessage = message
		h.renderResourceForm(w, r, http.StatusBadRequest, view)
		return
	}
	updated := *resource
	updated.Name = name
	updated.Active = active
	if err := h.store.UpdateResource(&updated); err != nil {
		h.logger.Error("Object bijwerken mislukt", slog.Any("err", err))
		view.ErrorMessage = "Het object kon niet worden opgeslagen."
		h.renderResourceForm(w, r, http.StatusInternalServerError, view)
		return
	}
	handlers.RecordActivity(h.activityStore, r, "afschrijfmap", "resource_updated", updated.ID, fmt.Sprintf("Object “%s” aangepast", updated.Name))
	http.Redirect(w, r, "/admin/afschrijfmap/objecten?opgeslagen=1", http.StatusSeeOther)
}

func (h *Handler) AdminDeleteResource(w http.ResponseWriter, r *http.Request) {
	resource, ok := h.loadResourceForAdmin(w, r)
	if !ok {
		return
	}
	if err := h.store.DeleteResource(resource.ID); err != nil {
		h.logger.Error("Object verwijderen mislukt", slog.Any("err", err))
		http.Error(w, "Error deleting resource", http.StatusInternalServerError)
		return
	}
	handlers.RecordActivity(h.activityStore, r, "afschrijfmap", "resource_deleted", resource.ID, fmt.Sprintf("Object “%s” verwijderd", resource.Name))
	http.Redirect(w, r, "/admin/afschrijfmap/objecten?verwijderd=1", http.StatusSeeOther)
}

type blockFormInput struct {
	ResourceIDs []uint
	Date        string
	StartSlot   int
	EndSlot     int
	FullDay     bool
	Title       string
	Recurrence  string
	Until       string
}

func parseBlockForm(r *http.Request) (blockFormInput, string) {
	input := blockFormInput{StartSlot: -1, EndSlot: -1}
	if err := r.ParseForm(); err != nil {
		return input, "Het formulier kon niet worden gelezen."
	}
	input.Date = strings.TrimSpace(r.FormValue("datum"))
	input.Title = strings.TrimSpace(r.FormValue("titel"))
	input.Recurrence = strings.TrimSpace(r.FormValue("herhaling"))
	input.Until = strings.TrimSpace(r.FormValue("herhalen_tot"))
	input.FullDay = r.FormValue("hele_dag") == "1"
	if !afschrijfdomain.ValidDate(input.Date) {
		return input, "Kies een geldige datum."
	}
	ids, err := parseResourceIDs(r)
	if err != nil {
		return input, "Kies minimaal één geldig object."
	}
	input.ResourceIDs = ids
	if input.FullDay {
		input.StartSlot = 0
		input.EndSlot = afschrijfdomain.SlotsPerDay
	} else {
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
		if err := afschrijfdomain.ValidateSlotRange(input.StartSlot, input.EndSlot); err != nil {
			return input, err.Error()
		}
	}
	if len([]rune(input.Title)) > maxBlockTitleLength {
		return input, "De titel mag maximaal 150 tekens bevatten."
	}
	if _, err := afschrijfdomain.RecurrenceDates(input.Date, input.Recurrence, input.Until); err != nil {
		return input, err.Error()
	}
	return input, ""
}

func (h *Handler) blockFormView(input blockFormInput, message string) (afschrijftemplates.BlockFormView, error) {
	resources, err := h.store.ListActiveResources()
	if err != nil {
		return afschrijftemplates.BlockFormView{}, err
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
		startSlot = 0
	}
	endSlot := input.EndSlot
	if endSlot <= 0 || endSlot > afschrijfdomain.SlotsPerDay {
		endSlot = afschrijfdomain.SlotsPerDay
	}
	return afschrijftemplates.BlockFormView{
		Resources:         options,
		Date:              input.Date,
		StartSlot:         strconv.Itoa(startSlot),
		EndSlot:           strconv.Itoa(endSlot),
		StartOptions:      afschrijftemplates.StartTimeOptions(startSlot),
		EndOptions:        afschrijftemplates.EndTimeOptions(endSlot),
		FullDay:           input.FullDay,
		Title:             input.Title,
		Recurrence:        input.Recurrence,
		RecurrenceOptions: afschrijftemplates.RecurrenceOptionViews(input.Recurrence),
		RecurrenceUntil:   input.Until,
		ErrorMessage:      message,
	}, nil
}

func (h *Handler) renderBlockForm(w http.ResponseWriter, r *http.Request, status int, view afschrijftemplates.BlockFormView) {
	renderCardPage(w, r, status, "Sint Jansbrug - Blokkade toevoegen", afschrijftemplates.AdminBlockForm(view))
}

func (h *Handler) AdminBlocks(w http.ResponseWriter, r *http.Request) {
	blocks, err := h.store.ListAllBlocks()
	if err != nil {
		http.Error(w, "Error getting blocks", http.StatusInternalServerError)
		return
	}
	resources, err := h.store.ListResources()
	if err != nil {
		http.Error(w, "Error getting resources", http.StatusInternalServerError)
		return
	}
	resourceNames := map[uint]string{}
	for _, resource := range *resources {
		resourceNames[resource.ID] = resource.Name
	}
	view := afschrijftemplates.AdminBlocksView{
		Blocks:  make([]afschrijftemplates.AdminBlockView, 0, len(*blocks)),
		Saved:   r.URL.Query().Get("opgeslagen") == "1",
		Deleted: r.URL.Query().Get("verwijderd") == "1",
	}
	for _, block := range *blocks {
		resourceName := resourceNames[block.ResourceID]
		if resourceName == "" {
			resourceName = "Onbekend object"
		}
		timeLabel := afschrijfdomain.SlotRangeLabel(block.StartSlot, block.EndSlot)
		if block.StartSlot == 0 && block.EndSlot == afschrijfdomain.SlotsPerDay {
			timeLabel = "Hele dag"
		}
		view.Blocks = append(view.Blocks, afschrijftemplates.AdminBlockView{
			Block:        block,
			ResourceName: resourceName,
			Title:        blockDisplayTitle(block),
			DateLabel:    afschrijfdomain.DateShortLabel(block.Date),
			TimeLabel:    timeLabel,
			HasSeries:    block.SeriesID != "",
		})
	}
	renderCardPage(w, r, http.StatusOK, "Sint Jansbrug - Blokkades beheren", afschrijftemplates.AdminBlocks(view))
}

func (h *Handler) AdminNewBlock(w http.ResponseWriter, r *http.Request) {
	view, err := h.blockFormView(blockFormInput{
		Date:      h.currentOperationalDate(),
		StartSlot: 0,
		EndSlot:   afschrijfdomain.SlotsPerDay,
	}, "")
	if err != nil {
		http.Error(w, "Error loading resources", http.StatusInternalServerError)
		return
	}
	h.renderBlockForm(w, r, http.StatusOK, view)
}

func (h *Handler) AdminCreateBlock(w http.ResponseWriter, r *http.Request) {
	input, message := parseBlockForm(r)
	renderError := func(status int, message string) {
		view, err := h.blockFormView(input, message)
		if err != nil {
			http.Error(w, "Error loading resources", http.StatusInternalServerError)
			return
		}
		h.renderBlockForm(w, r, status, view)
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
	dates, err := afschrijfdomain.RecurrenceDates(input.Date, input.Recurrence, input.Until)
	if err != nil {
		renderError(http.StatusBadRequest, err.Error())
		return
	}
	for _, date := range dates {
		for _, resourceID := range input.ResourceIDs {
			resource := resourcesByID[resourceID]
			conflict, err := h.store.HasReservationConflict([]uint{resourceID}, date, input.StartSlot, input.EndSlot, 0)
			if err != nil {
				h.logger.Error("Reserveringsconflict controleren mislukt", slog.Any("err", err))
				renderError(http.StatusInternalServerError, "De beschikbaarheid kon niet worden gecontroleerd.")
				return
			}
			if conflict {
				renderError(http.StatusBadRequest, fmt.Sprintf("%s is op %s al gereserveerd of aangevraagd.", resource.Name, afschrijfdomain.DateShortLabel(date)))
				return
			}
			blockConflict, err := h.store.HasBlockConflict([]uint{resourceID}, date, input.StartSlot, input.EndSlot)
			if err != nil {
				h.logger.Error("Blokkadeconflict controleren mislukt", slog.Any("err", err))
				renderError(http.StatusInternalServerError, "De beschikbaarheid kon niet worden gecontroleerd.")
				return
			}
			if blockConflict {
				renderError(http.StatusBadRequest, fmt.Sprintf("%s is op %s al geblokkeerd.", resource.Name, afschrijfdomain.DateShortLabel(date)))
				return
			}
		}
	}
	seriesID := ""
	if input.Recurrence != "" && len(dates) > 1 {
		seriesID, err = afschrijfdomain.NewSeriesID()
		if err != nil {
			h.logger.Error("Reeks-id genereren mislukt", slog.Any("err", err))
			renderError(http.StatusInternalServerError, "De blokkade kon niet worden opgeslagen.")
			return
		}
	}
	blocks := make([]*store.AfschrijfBlock, 0, len(dates)*len(input.ResourceIDs))
	for _, date := range dates {
		for _, resourceID := range input.ResourceIDs {
			blocks = append(blocks, &store.AfschrijfBlock{
				ResourceID: resourceID,
				Title:      input.Title,
				Date:       date,
				StartSlot:  input.StartSlot,
				EndSlot:    input.EndSlot,
				SeriesID:   seriesID,
			})
		}
	}
	if err := h.store.CreateBlocks(blocks); err != nil {
		h.logger.Error("Blokkade opslaan mislukt", slog.Any("err", err))
		renderError(http.StatusInternalServerError, "De blokkade kon niet worden opgeslagen.")
		return
	}
	summary := fmt.Sprintf("Blokkade “%s” toegevoegd", blockDisplayTitle(store.AfschrijfBlock{Title: input.Title}))
	if len(blocks) > 1 {
		summary = fmt.Sprintf("Blokkade “%s” als reeks toegevoegd", blockDisplayTitle(store.AfschrijfBlock{Title: input.Title}))
	}
	entityID := uint(0)
	if len(blocks) > 0 {
		entityID = blocks[0].ID
	}
	handlers.RecordActivity(h.activityStore, r, "afschrijfmap", "block_created", entityID, summary)
	http.Redirect(w, r, "/admin/afschrijfmap/blokkades?opgeslagen=1", http.StatusSeeOther)
}

func (h *Handler) loadBlockForAdmin(w http.ResponseWriter, r *http.Request) (*store.AfschrijfBlock, bool) {
	id, err := handlers.ParsePathID(r, "blockId")
	if err != nil {
		http.NotFound(w, r)
		return nil, false
	}
	block, err := h.store.GetBlock(id)
	if err != nil {
		http.Error(w, "Error getting block", http.StatusInternalServerError)
		return nil, false
	}
	if block == nil {
		http.NotFound(w, r)
		return nil, false
	}
	return block, true
}

func (h *Handler) AdminDeleteBlock(w http.ResponseWriter, r *http.Request) {
	block, ok := h.loadBlockForAdmin(w, r)
	if !ok {
		return
	}
	if err := h.store.DeleteBlock(block.ID); err != nil {
		h.logger.Error("Blokkade verwijderen mislukt", slog.Any("err", err))
		http.Error(w, "Error deleting block", http.StatusInternalServerError)
		return
	}
	handlers.RecordActivity(h.activityStore, r, "afschrijfmap", "block_deleted", block.ID, "Blokkade verwijderd")
	http.Redirect(w, r, "/admin/afschrijfmap/blokkades?verwijderd=1", http.StatusSeeOther)
}

func (h *Handler) AdminDeleteBlockSeries(w http.ResponseWriter, r *http.Request) {
	block, ok := h.loadBlockForAdmin(w, r)
	if !ok {
		return
	}
	if strings.TrimSpace(block.SeriesID) == "" {
		if err := h.store.DeleteBlock(block.ID); err != nil {
			h.logger.Error("Blokkade verwijderen mislukt", slog.Any("err", err))
			http.Error(w, "Error deleting block", http.StatusInternalServerError)
			return
		}
		handlers.RecordActivity(h.activityStore, r, "afschrijfmap", "block_deleted", block.ID, "Blokkade verwijderd")
		http.Redirect(w, r, "/admin/afschrijfmap/blokkades?verwijderd=1", http.StatusSeeOther)
		return
	}
	if err := h.store.DeleteBlockSeries(block.SeriesID); err != nil {
		h.logger.Error("Blokkadereeks verwijderen mislukt", slog.Any("err", err))
		http.Error(w, "Error deleting block series", http.StatusInternalServerError)
		return
	}
	handlers.RecordActivity(h.activityStore, r, "afschrijfmap", "block_series_deleted", block.ID, "Blokkadereeks verwijderd")
	http.Redirect(w, r, "/admin/afschrijfmap/blokkades?verwijderd=1", http.StatusSeeOther)
}

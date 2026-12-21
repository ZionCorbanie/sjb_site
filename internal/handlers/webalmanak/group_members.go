package webalmanak

import (
	"errors"
	"net/http"
	"sjb_site/internal/store"
	"strconv"
	"strings"
)

type GroupMemberUpdate struct {
	UserID   uint
	Status   string
	Function string
	Title    string
}

type GroupMemberInputError struct {
	Message string
}

func (e *GroupMemberInputError) Error() string {
	return e.Message
}

func newGroupMemberInputError(message string) error {
	return &GroupMemberInputError{Message: message}
}

func validGroupMemberStatus(status string) bool {
	return status == "lid" || status == "oud_lid" || status == "meeloper"
}

func validGroupMemberFunction(function string) bool {
	return function == "" || function == "voorzitter" || function == "secretaris" || function == "penningmeester"
}

func ParseGroupMemberUpdates(r *http.Request) ([]GroupMemberUpdate, error) {
	if err := r.ParseForm(); err != nil {
		return nil, newGroupMemberInputError("Het formulier kon niet worden gelezen.")
	}

	rawIDs := r.Form["user_id"]
	if len(rawIDs) == 0 {
		return nil, newGroupMemberInputError("Er zijn geen leden om op te slaan.")
	}

	seen := make(map[uint]bool, len(rawIDs))
	updates := make([]GroupMemberUpdate, 0, len(rawIDs))
	for _, rawID := range rawIDs {
		parsedID, err := strconv.ParseUint(strings.TrimSpace(rawID), 10, 64)
		if err != nil || parsedID == 0 {
			return nil, newGroupMemberInputError("Kies een geldig lid.")
		}
		userID := uint(parsedID)
		if seen[userID] {
			continue
		}
		seen[userID] = true
		suffix := strconv.FormatUint(uint64(userID), 10)

		status := strings.TrimSpace(r.FormValue("status_" + suffix))
		if !validGroupMemberStatus(status) {
			return nil, newGroupMemberInputError("Kies een geldige status.")
		}

		function := strings.TrimSpace(r.FormValue("function_" + suffix))
		if !validGroupMemberFunction(function) {
			return nil, newGroupMemberInputError("Kies een geldige rol.")
		}

		title := strings.TrimSpace(r.FormValue("title_" + suffix))
		if len([]rune(title)) > 255 {
			return nil, newGroupMemberInputError("De titel mag maximaal 255 tekens bevatten.")
		}

		updates = append(updates, GroupMemberUpdate{
			UserID:   userID,
			Status:   status,
			Function: function,
			Title:    title,
		})
	}

	return updates, nil
}

// ApplyGroupMemberUpdates validates all submitted member changes against the
// group's current members and persists only rows that actually changed.
func ApplyGroupMemberUpdates(groupID uint, groupUserStore store.GroupUserStore, updates []GroupMemberUpdate) ([]store.GroupUser, error) {
	members, err := groupUserStore.GetGroupUserByGroup(strconv.FormatUint(uint64(groupID), 10))
	if err != nil {
		return nil, err
	}

	existing := make(map[uint]store.GroupUser)
	if members != nil {
		for _, member := range *members {
			existing[member.UserID] = member
		}
	}
	for _, update := range updates {
		if _, ok := existing[update.UserID]; !ok {
			return nil, newGroupMemberInputError("Lid niet gevonden.")
		}
	}

	changed := make([]store.GroupUser, 0, len(updates))
	for _, update := range updates {
		member := existing[update.UserID]
		if member.Status == update.Status && member.Function == update.Function && member.Title == update.Title {
			continue
		}
		member.Status = update.Status
		member.Function = update.Function
		member.Title = update.Title
		if err := groupUserStore.UpdateGroupUser(&member); err != nil {
			return changed, err
		}
		changed = append(changed, member)
	}
	return changed, nil
}

func GroupMemberInputMessage(err error) (string, bool) {
	inputErr, ok := errors.AsType[*GroupMemberInputError](err)
	if !ok {
		return "", false
	}
	return inputErr.Message, true
}

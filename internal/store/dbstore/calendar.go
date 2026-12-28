package dbstore

import (
	"errors"
	"sjb_site/internal/store"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type CalendarStore struct {
	db *gorm.DB
}

type NewCalendarStoreParams struct {
	DB *gorm.DB
}

func NewCalendarStore(params NewCalendarStoreParams) *CalendarStore {
	return &CalendarStore{
		db: params.DB,
	}
}

func (s *CalendarStore) CreateCalendarItem(event *store.CalendarItem) error {
	return s.db.Create(event).Error
}

func (s *CalendarStore) UpdateCalendarItem(event *store.CalendarItem) error {
	updates := map[string]any{
		"title":       event.Title,
		"description": event.Description,
		"start_date":  event.StartDate,
		"end_date":    event.EndDate,
		"location":    event.Location,
	}
	if event.GroupID != nil {
		updates["group_id"] = *event.GroupID
	} else {
		updates["group_id"] = nil
	}
	return s.db.Model(&store.CalendarItem{}).Where("id = ?", event.ID).Updates(updates).Error
}

func (s *CalendarStore) DeleteCalendarItem(id uint) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("calendar_item_id = ?", id).Delete(&store.CalendarAttendance{}).Error; err != nil {
			return err
		}
		if err := tx.Where("calendar_item_id = ?", id).Delete(&store.CalendarComment{}).Error; err != nil {
			return err
		}
		if err := tx.Where("calendar_item_id = ?", id).Delete(&store.CalendarReminder{}).Error; err != nil {
			return err
		}
		return tx.Delete(&store.CalendarItem{}, id).Error
	})
}

func (s *CalendarStore) ListCalendarItems(limit int) ([]store.CalendarItem, error) {
	var items []store.CalendarItem
	if limit <= 0 {
		limit = 100
	}
	err := s.db.Preload("Group").Order("start_date DESC, id DESC").Limit(limit).Find(&items).Error
	return items, err
}

func (s *CalendarStore) GetUpcomingCalendarItems(from time.Time, limit int) ([]store.CalendarItem, error) {
	var items []store.CalendarItem
	if limit <= 0 {
		limit = 5
	}
	err := s.db.Preload("Group").
		Where("start_date >= ?", from).
		Order("start_date ASC, id ASC").
		Limit(limit).
		Find(&items).Error
	return items, err
}

func (s *CalendarStore) GetCalendarItems(day int) (*[]store.CalendarItem, error) {
	var targetDate time.Time
	now := time.Now()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())

	err := s.db.
		Model(&store.CalendarItem{}).
		Select("start_date").
		Where("start_date >= ?", today).
		Group("DATE_FORMAT(start_date, '%Y-%m-%d')").
		Order("start_date ASC").
		Limit(1).
		Offset(day).
		Pluck("start_date", &targetDate).Error
	if err != nil {
		return nil, err
	}
	if targetDate.IsZero() {
		items := []store.CalendarItem{}
		return &items, nil
	}

	baseDate := time.Date(targetDate.Year(), targetDate.Month(), targetDate.Day(), 0, 0, 0, 0, targetDate.Location())
	endOfDay := baseDate.Add(24 * time.Hour)

	var items []store.CalendarItem
	err = s.db.Preload("Group").
		Where("start_date >= ? AND start_date < ?", baseDate, endOfDay).
		Order("start_date ASC, id ASC").
		Find(&items).Error
	if err != nil {
		return nil, err
	}
	return &items, nil
}

func (s *CalendarStore) GetCalendarItem(id string) (*store.CalendarItem, error) {
	var item store.CalendarItem
	err := s.db.Preload("Group").Where("id = ?", id).First(&item).Error
	return &item, err
}

func (s *CalendarStore) GetCalendarItemsOverlapping(from, to time.Time) ([]store.CalendarItem, error) {
	var items []store.CalendarItem
	err := s.db.Preload("Group").
		Where("start_date < ? AND (end_date > ? OR start_date >= ?)", to, from, from).
		Order("start_date ASC, id ASC").
		Find(&items).Error
	return items, err
}

func (s *CalendarStore) GetCalendarItemsStartingBetween(from, to time.Time) ([]store.CalendarItem, error) {
	var items []store.CalendarItem
	err := s.db.Preload("Group").
		Where("start_date > ? AND start_date <= ?", from, to).
		Order("start_date ASC, id ASC").
		Find(&items).Error
	return items, err
}

func (s *CalendarStore) SetCalendarAttendance(eventID, userID uint, status string) error {
	attendance := store.CalendarAttendance{
		CalendarItemID: eventID,
		UserID:         userID,
		Status:         status,
		UpdatedAt:      time.Now(),
	}
	return s.db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "calendar_item_id"}, {Name: "user_id"}},
		DoUpdates: clause.Assignments(map[string]any{"status": status, "updated_at": time.Now()}),
	}).Create(&attendance).Error
}

func (s *CalendarStore) GetCalendarAttendances(eventID uint) (*[]store.CalendarAttendance, error) {
	var attendances []store.CalendarAttendance
	err := s.db.Preload("User").
		Where("calendar_item_id = ?", eventID).
		Order("updated_at ASC, user_id ASC").
		Find(&attendances).Error
	return &attendances, err
}

func (s *CalendarStore) GetCalendarAttendanceCounts(eventIDs []uint) (map[uint]store.CalendarAttendanceCounts, error) {
	counts := make(map[uint]store.CalendarAttendanceCounts, len(eventIDs))
	if len(eventIDs) == 0 {
		return counts, nil
	}

	type row struct {
		CalendarItemID uint
		Status         string
		Count          int
	}
	var rows []row
	err := s.db.Model(&store.CalendarAttendance{}).
		Select("calendar_item_id, status, COUNT(*) AS count").
		Where("calendar_item_id IN ?", eventIDs).
		Group("calendar_item_id, status").
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		count := counts[row.CalendarItemID]
		switch row.Status {
		case store.AttendanceGoing:
			count.Going = row.Count
		case store.AttendanceMaybe:
			count.Maybe = row.Count
		case store.AttendanceNotGoing:
			count.NotGoing = row.Count
		}
		counts[row.CalendarItemID] = count
	}
	return counts, nil
}

func (s *CalendarStore) GetCalendarAttendees(eventID uint) ([]store.User, error) {
	var users []store.User
	err := s.db.Model(&store.User{}).
		Joins("JOIN calendar_attendances ON calendar_attendances.user_id = users.id").
		Where("calendar_attendances.calendar_item_id = ? AND calendar_attendances.status IN ?", eventID, []string{store.AttendanceGoing, store.AttendanceMaybe}).
		Order("users.first_name ASC, users.last_name ASC, users.id ASC").
		Find(&users).Error
	return users, err
}

func (s *CalendarStore) CreateCalendarComment(comment *store.CalendarComment) error {
	return s.db.Create(comment).Error
}

func (s *CalendarStore) GetCalendarComments(eventID string) (*[]store.CalendarComment, error) {
	var comments []store.CalendarComment
	err := s.db.Preload("Author").
		Where("calendar_item_id = ?", eventID).
		Order("date ASC, id ASC").
		Find(&comments).Error
	return &comments, err
}

func (s *CalendarStore) GetCalendarComment(commentID string) (*store.CalendarComment, error) {
	var comment store.CalendarComment
	err := s.db.Preload("Author").First(&comment, commentID).Error
	return &comment, err
}

func (s *CalendarStore) DeleteCalendarComment(commentID string) error {
	return s.db.Delete(&store.CalendarComment{}, commentID).Error
}

func (s *CalendarStore) HasCalendarReminder(eventID, userID uint, kind string) (bool, error) {
	var count int64
	err := s.db.Model(&store.CalendarReminder{}).
		Where("calendar_item_id = ? AND user_id = ? AND kind = ?", eventID, userID, kind).
		Count(&count).Error
	if err != nil {
		return false, err
	}
	return count > 0, nil
}

func (s *CalendarStore) RecordCalendarReminder(reminder *store.CalendarReminder) error {
	if reminder.SentAt.IsZero() {
		reminder.SentAt = time.Now()
	}
	err := s.db.Create(reminder).Error
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return nil
	}
	return err
}

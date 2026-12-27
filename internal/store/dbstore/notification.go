package dbstore

import (
	"errors"
	"time"

	"sjb_site/internal/store"

	"gorm.io/gorm"
)

type NotificationStore struct {
	db *gorm.DB
}

type NotificationStoreParams struct {
	DB *gorm.DB
}

func NewNotificationStore(params NotificationStoreParams) *NotificationStore {
	return &NotificationStore{db: params.DB}
}

func (s *NotificationStore) CreateNotification(notification *store.Notification) error {
	return s.db.Create(notification).Error
}

func (s *NotificationStore) GetNotification(notificationID uint, userID uint) (*store.Notification, error) {
	var notification store.Notification
	err := s.db.Where("id = ? AND user_id = ?", notificationID, userID).First(&notification).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &notification, nil
}

func (s *NotificationStore) GetNotifications(userID uint, limit int) ([]store.Notification, error) {
	if limit <= 0 {
		limit = 100
	}
	var notifications []store.Notification
	err := s.db.Where("user_id = ?", userID).
		Order("created_at DESC, id DESC").
		Limit(limit).
		Find(&notifications).Error
	return notifications, err
}

func (s *NotificationStore) CountUnreadNotifications(userID uint) (int64, error) {
	var count int64
	err := s.db.Model(&store.Notification{}).
		Where("user_id = ? AND read_at IS NULL", userID).
		Count(&count).Error
	return count, err
}

func (s *NotificationStore) MarkNotificationRead(userID uint, notificationID uint, at time.Time) error {
	return s.db.Model(&store.Notification{}).
		Where("id = ? AND user_id = ? AND read_at IS NULL", notificationID, userID).
		Update("read_at", at).Error
}

func (s *NotificationStore) MarkAllNotificationsRead(userID uint, at time.Time) error {
	return s.db.Model(&store.Notification{}).
		Where("user_id = ? AND read_at IS NULL", userID).
		Update("read_at", at).Error
}

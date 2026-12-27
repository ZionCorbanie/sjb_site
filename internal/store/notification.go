package store

import "time"

const (
	NotificationKindAgenda       = "agenda"
	NotificationKindAfschrijfmap = "afschrijfmap"
	NotificationKindComment      = "comment"
)

type Notification struct {
	ID        uint       `gorm:"primaryKey" json:"id"`
	UserID    uint       `gorm:"not null;index" json:"user_id"`
	User      User       `gorm:"foreignKey:UserID;constraint:OnDelete:CASCADE" json:"-"`
	Kind      string     `gorm:"type:varchar(32);not null;index" json:"kind"`
	Title     string     `gorm:"type:varchar(255);not null" json:"title"`
	Body      string     `gorm:"type:varchar(512)" json:"body"`
	URL       string     `gorm:"type:varchar(512)" json:"url"`
	ReadAt    *time.Time `gorm:"index" json:"read_at"`
	CreatedAt time.Time  `gorm:"index" json:"created_at"`
}

type NotificationStore interface {
	CreateNotification(notification *Notification) error
	GetNotification(notificationID uint, userID uint) (*Notification, error)
	GetNotifications(userID uint, limit int) ([]Notification, error)
	CountUnreadNotifications(userID uint) (int64, error)
	MarkNotificationRead(userID uint, notificationID uint, at time.Time) error
	MarkAllNotificationsRead(userID uint, at time.Time) error
}

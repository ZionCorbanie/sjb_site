package dbstore

import (
	"fmt"

	"sjb_site/internal/id"
	"sjb_site/internal/store"

	"gorm.io/gorm"
)

type SessionStore struct {
	db *gorm.DB
}

type NewSessionStoreParams struct {
	DB *gorm.DB
}

func NewSessionStore(params NewSessionStoreParams) *SessionStore {
	return &SessionStore{
		db: params.DB,
	}
}

func (s *SessionStore) CreateSession(session *store.Session) (*store.Session, error) {

	session.SessionID = id.NewUUID()

	result := s.db.Create(session)

	if result.Error != nil {
		return nil, result.Error
	}
	return session, nil
}

func (s *SessionStore) GetUserFromSession(sessionID string, userID string) (*store.User, error) {
	var session store.Session
	var user store.User

	err := s.db.Preload("User", func(db *gorm.DB) *gorm.DB {
		return db.First(&user)
	}).Where("session_id = ? AND user_id = ?", sessionID, userID).First(&session).Error

	if err != nil {
		return nil, err
	}

	if session.User.ID == 0 {
		return nil, fmt.Errorf("no user associated with the session")
	}

	return &session.User, nil
}

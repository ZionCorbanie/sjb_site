package dbstore

import (
	"errors"
	"time"

	"sjb_site/internal/store"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type PasswordResetStore struct {
	db *gorm.DB
}

type NewPasswordResetStoreParams struct {
	DB *gorm.DB
}

func NewPasswordResetStore(params NewPasswordResetStoreParams) *PasswordResetStore {
	return &PasswordResetStore{db: params.DB}
}

// CreatePasswordResetToken invalidates any previous unused tokens for the
// member and stores the new token hash in one transaction.
func (s *PasswordResetStore) CreatePasswordResetToken(userID uint, tokenHash string, expiresAt time.Time) error {
	now := time.Now()
	return s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&store.PasswordResetToken{}).
			Where("user_id = ? AND used_at IS NULL", userID).
			Update("used_at", now).Error; err != nil {
			return err
		}
		return tx.Omit("User").Create(&store.PasswordResetToken{
			UserID:    userID,
			TokenHash: tokenHash,
			ExpiresAt: expiresAt,
		}).Error
	})
}

func (s *PasswordResetStore) ValidatePasswordResetToken(tokenHash string) error {
	var count int64
	err := s.db.Model(&store.PasswordResetToken{}).
		Where("token_hash = ? AND used_at IS NULL AND expires_at > ?", tokenHash, time.Now()).
		Count(&count).Error
	if err != nil {
		return err
	}
	if count == 0 {
		return store.ErrPasswordResetTokenInvalid
	}
	return nil
}

// ConsumePasswordResetToken atomically checks the token, updates the member's
// password, marks the token as used and invalidates any other active tokens.
func (s *PasswordResetStore) ConsumePasswordResetToken(tokenHash string, newPasswordHash string) error {
	now := time.Now()
	return s.db.Transaction(func(tx *gorm.DB) error {
		var token store.PasswordResetToken
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("token_hash = ? AND used_at IS NULL AND expires_at > ?", tokenHash, now).
			First(&token).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return store.ErrPasswordResetTokenInvalid
		}
		if err != nil {
			return err
		}

		result := tx.Model(&store.PasswordResetToken{}).
			Where("id = ? AND used_at IS NULL", token.ID).
			Update("used_at", now)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return store.ErrPasswordResetTokenInvalid
		}

		var user store.User
		err = tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Select("id").
			First(&user, token.UserID).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return store.ErrPasswordResetTokenInvalid
		}
		if err != nil {
			return err
		}
		if err := tx.Model(&store.User{}).
			Where("id = ?", user.ID).
			Update("password", newPasswordHash).Error; err != nil {
			return err
		}

		return tx.Model(&store.PasswordResetToken{}).
			Where("user_id = ? AND id <> ? AND used_at IS NULL", token.UserID, token.ID).
			Update("used_at", now).Error
	})
}

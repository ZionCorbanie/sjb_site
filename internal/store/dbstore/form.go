package dbstore

import (
	"errors"
	"sjb_site/internal/store"
	"strings"

	"gorm.io/gorm"
)

type FormStore struct {
	db *gorm.DB
}

type FormStoreParams struct {
	DB *gorm.DB
}

func NewFormStore(params FormStoreParams) *FormStore {
	return &FormStore{db: params.DB}
}

func (s *FormStore) CreateForm(form *store.Form) error {
	return s.db.Create(form).Error
}

func (s *FormStore) UpdateForm(form *store.Form) error {
	return s.db.Save(form).Error
}

func (s *FormStore) DeleteForm(id uint) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("form_id = ?", id).Delete(&store.FormSubmission{}).Error; err != nil {
			return err
		}
		return tx.Delete(&store.Form{}, id).Error
	})
}

func (s *FormStore) GetForm(id uint) (*store.Form, error) {
	var form store.Form
	if err := s.db.First(&form, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &form, nil
}

func (s *FormStore) GetFormByToken(token string) (*store.Form, error) {
	var form store.Form
	if err := s.db.Where("token = ?", token).First(&form).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &form, nil
}

func (s *FormStore) ListForms() (*[]store.Form, error) {
	var forms []store.Form
	if err := s.db.Order("created_at DESC, id DESC").Find(&forms).Error; err != nil {
		return nil, err
	}
	return &forms, nil
}

func (s *FormStore) CountSubmissions(formID uint) (int64, error) {
	var count int64
	err := s.db.Model(&store.FormSubmission{}).Where("form_id = ?", formID).Count(&count).Error
	return count, err
}

func (s *FormStore) GetSubmissionByUser(formID uint, userID uint) (*store.FormSubmission, error) {
	var submission store.FormSubmission
	err := s.db.Where("form_id = ? AND user_id = ?", formID, userID).First(&submission).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &submission, nil
}

func (s *FormStore) GetSubmission(formID uint, submissionID uint) (*store.FormSubmission, error) {
	var submission store.FormSubmission
	err := s.db.Where("form_id = ? AND id = ?", formID, submissionID).First(&submission).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &submission, nil
}

func (s *FormStore) DeleteSubmission(formID uint, submissionID uint) error {
	return s.db.Where("form_id = ? AND id = ?", formID, submissionID).Delete(&store.FormSubmission{}).Error
}

func (s *FormStore) GetSubmissions(formID uint) (*[]store.FormSubmission, error) {
	var submissions []store.FormSubmission
	if err := s.db.Where("form_id = ?", formID).Order("created_at ASC, id ASC").Find(&submissions).Error; err != nil {
		return nil, err
	}
	return &submissions, nil
}

func isDuplicateKeyError(err error) bool {
	if err == nil {
		return false
	}
	message := strings.ToLower(err.Error())
	return strings.Contains(message, "duplicate entry") || strings.Contains(message, "duplicate key")
}

func (s *FormStore) CreateSubmission(submission *store.FormSubmission) error {
	err := s.db.Transaction(func(tx *gorm.DB) error {
		if submission.UserID != nil {
			var count int64
			if err := tx.Model(&store.FormSubmission{}).
				Where("form_id = ? AND user_id = ?", submission.FormID, *submission.UserID).
				Count(&count).Error; err != nil {
				return err
			}
			if count > 0 {
				return store.ErrFormAlreadySubmitted
			}
		}
		if submission.Email != nil && strings.TrimSpace(*submission.Email) != "" {
			var count int64
			if err := tx.Model(&store.FormSubmission{}).
				Where("form_id = ? AND email = ?", submission.FormID, *submission.Email).
				Count(&count).Error; err != nil {
				return err
			}
			if count > 0 {
				return store.ErrFormEmailAlreadyUsed
			}
		}
		if submission.Phone != nil && strings.TrimSpace(*submission.Phone) != "" {
			var count int64
			if err := tx.Model(&store.FormSubmission{}).
				Where("form_id = ? AND phone = ?", submission.FormID, *submission.Phone).
				Count(&count).Error; err != nil {
				return err
			}
			if count > 0 {
				return store.ErrFormPhoneAlreadyUsed
			}
		}
		if err := tx.Create(submission).Error; err != nil {
			if isDuplicateKeyError(err) {
				return store.ErrFormSubmissionExists
			}
			return err
		}
		return nil
	})
	return err
}

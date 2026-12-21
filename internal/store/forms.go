package store

import (
	"errors"
	"time"
)

var (
	ErrFormAlreadySubmitted = errors.New("form already submitted")
	ErrFormEmailAlreadyUsed = errors.New("email already used for this form")
	ErrFormPhoneAlreadyUsed = errors.New("phone already used for this form")
	ErrFormSubmissionExists = errors.New("duplicate form submission")
)

type Form struct {
	ID              uint      `gorm:"primaryKey" json:"id"`
	Title           string    `gorm:"type:varchar(255);not null" json:"title"`
	Description     string    `gorm:"type:varchar(2048)" json:"description"`
	Token           string    `gorm:"type:varchar(64);uniqueIndex;not null" json:"token"`
	Published       bool      `gorm:"not null;default:false" json:"published"`
	ExternalAllowed bool      `gorm:"not null;default:false" json:"external_allowed"`
	StartsAt        time.Time `gorm:"not null" json:"starts_at"`
	EndsAt          time.Time `gorm:"not null" json:"ends_at"`
	SchemaJSON      string    `gorm:"type:longtext;not null" json:"schema_json"`
	CreatedBy       uint      `json:"created_by"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

type FormSubmission struct {
	ID          uint      `gorm:"primaryKey" json:"id"`
	FormID      uint      `gorm:"not null;index;uniqueIndex:idx_form_submissions_user,priority:1;uniqueIndex:idx_form_submissions_email,priority:1;uniqueIndex:idx_form_submissions_phone,priority:1" json:"form_id"`
	UserID      *uint     `gorm:"uniqueIndex:idx_form_submissions_user,priority:2" json:"user_id,omitempty"`
	Name        string    `gorm:"type:varchar(255);not null" json:"name"`
	Email       *string   `gorm:"type:varchar(255);uniqueIndex:idx_form_submissions_email,priority:2" json:"email,omitempty"`
	Phone       *string   `gorm:"type:varchar(64);uniqueIndex:idx_form_submissions_phone,priority:2" json:"phone,omitempty"`
	AnswersJSON string    `gorm:"type:longtext;not null" json:"answers_json"`
	CreatedAt   time.Time `json:"created_at"`
}

type Role struct {
	ID          uint      `gorm:"primaryKey" json:"id"`
	Name        string    `gorm:"type:varchar(255);uniqueIndex;not null" json:"name"`
	Description string    `gorm:"type:varchar(512)" json:"description"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type RolePermission struct {
	RoleID     uint   `gorm:"primaryKey" json:"role_id"`
	Permission string `gorm:"type:varchar(64);primaryKey" json:"permission"`
}

type UserRole struct {
	UserID uint `gorm:"primaryKey" json:"user_id"`
	RoleID uint `gorm:"primaryKey" json:"role_id"`
}

type GroupRole struct {
	GroupID uint `gorm:"primaryKey" json:"group_id"`
	RoleID  uint `gorm:"primaryKey" json:"role_id"`
}

type RoleAssignments struct {
	Users  []User
	Groups []Group
}

type FormStore interface {
	CreateForm(form *Form) error
	UpdateForm(form *Form) error
	DeleteForm(id uint) error
	GetForm(id uint) (*Form, error)
	GetFormByToken(token string) (*Form, error)
	ListForms() (*[]Form, error)
	CountSubmissions(formID uint) (int64, error)
	GetSubmissionByUser(formID uint, userID uint) (*FormSubmission, error)
	GetSubmission(formID uint, submissionID uint) (*FormSubmission, error)
	GetSubmissions(formID uint) (*[]FormSubmission, error)
	CreateSubmission(submission *FormSubmission) error
	DeleteSubmission(formID uint, submissionID uint) error
}

type RoleStore interface {
	GetUserPermissions(userID uint) ([]string, error)
	ListRoles() (*[]Role, error)
	ListAllUsers() (*[]User, error)
	GetRole(id uint) (*Role, error)
	GetRolePermissions(roleID uint) ([]string, error)
	CreateRole(role *Role, permissions []string) error
	UpdateRole(role *Role, permissions []string) error
	DeleteRole(id uint) error
	GetRoleAssignments(roleID uint) (*RoleAssignments, error)
	SetRoleAssignments(role *Role, permissions []string, userIDs []uint, groupIDs []uint) error
}

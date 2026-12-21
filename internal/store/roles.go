package store

import "time"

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

type RoleGrant struct {
	Role        Role
	Permissions []string
}

type GroupRoleGrant struct {
	Group       Group
	Role        Role
	Permissions []string
}

type UserRoleAccess struct {
	DirectRoles []RoleGrant
	GroupRoles  []GroupRoleGrant
}

type RoleStore interface {
	GetUserPermissions(userID uint) ([]string, error)
	GetUserRoleAccess(userID uint) (*UserRoleAccess, error)
	SetUserDirectRoles(userID uint, roleIDs []uint) error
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

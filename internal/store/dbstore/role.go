package dbstore

import (
	"errors"
	"sjb_site/internal/store"
	"time"

	"gorm.io/gorm"
)

type RoleStore struct {
	db *gorm.DB
}

type RoleStoreParams struct {
	DB *gorm.DB
}

func NewRoleStore(params RoleStoreParams) *RoleStore {
	return &RoleStore{db: params.DB}
}

func (s *RoleStore) GetUserPermissions(userID uint) ([]string, error) {
	var permissions []string
	userQuery := s.db.Model(&store.RolePermission{}).
		Select("role_permissions.permission").
		Joins("JOIN user_roles ON user_roles.role_id = role_permissions.role_id").
		Where("user_roles.user_id = ?", userID)

	if err := userQuery.Pluck("permission", &permissions).Error; err != nil {
		return nil, err
	}

	var groupPermissions []string
	groupQuery := s.db.Model(&store.RolePermission{}).
		Select("role_permissions.permission").
		Joins("JOIN group_roles ON group_roles.role_id = role_permissions.role_id").
		Joins("JOIN group_users ON group_users.group_id = group_roles.group_id").
		Where("group_users.user_id = ?", userID).
		Where("(group_users.status IS NULL OR group_users.status = ?)", "lid")

	if err := groupQuery.Pluck("permission", &groupPermissions).Error; err != nil {
		return nil, err
	}

	seen := make(map[string]bool, len(permissions)+len(groupPermissions))
	result := make([]string, 0, len(permissions)+len(groupPermissions))
	for _, permission := range append(permissions, groupPermissions...) {
		if permission == "" || seen[permission] {
			continue
		}
		seen[permission] = true
		result = append(result, permission)
	}
	return result, nil
}

func (s *RoleStore) GetUserRoleAccess(userID uint) (*store.UserRoleAccess, error) {
	access := &store.UserRoleAccess{
		DirectRoles: []store.RoleGrant{},
		GroupRoles:  []store.GroupRoleGrant{},
	}

	var directRoles []store.Role
	if err := s.db.Model(&store.Role{}).
		Joins("JOIN user_roles ON user_roles.role_id = roles.id").
		Where("user_roles.user_id = ?", userID).
		Order("roles.name ASC, roles.id ASC").
		Find(&directRoles).Error; err != nil {
		return nil, err
	}

	type groupRoleRow struct {
		GroupID         uint
		GroupName       string
		GroupPrefix     string
		GroupType       string
		RoleID          uint
		RoleName        string
		RoleDescription string
		RoleCreatedAt   time.Time
		RoleUpdatedAt   time.Time
	}
	var groupRows []groupRoleRow
	if err := s.db.Table("group_roles").
		Select("groups.id AS group_id, groups.name AS group_name, groups.prefix AS group_prefix, groups.group_type AS group_type, roles.id AS role_id, roles.name AS role_name, roles.description AS role_description, roles.created_at AS role_created_at, roles.updated_at AS role_updated_at").
		Joins("JOIN groups ON groups.id = group_roles.group_id").
		Joins("JOIN roles ON roles.id = group_roles.role_id").
		Joins("JOIN group_users ON group_users.group_id = group_roles.group_id").
		Where("group_users.user_id = ?", userID).
		Where("(group_users.status IS NULL OR group_users.status = ?)", "lid").
		Order("groups.name ASC, groups.id ASC, roles.name ASC, roles.id ASC").
		Scan(&groupRows).Error; err != nil {
		return nil, err
	}

	roleIDSet := map[uint]bool{}
	for _, role := range directRoles {
		roleIDSet[role.ID] = true
	}
	for _, row := range groupRows {
		roleIDSet[row.RoleID] = true
	}
	roleIDs := make([]uint, 0, len(roleIDSet))
	for roleID := range roleIDSet {
		roleIDs = append(roleIDs, roleID)
	}
	permissionsByRole := map[uint][]string{}
	if len(roleIDs) > 0 {
		var permissions []store.RolePermission
		if err := s.db.Where("role_id IN ?", roleIDs).Order("permission ASC").Find(&permissions).Error; err != nil {
			return nil, err
		}
		for _, permission := range permissions {
			permissionsByRole[permission.RoleID] = append(permissionsByRole[permission.RoleID], permission.Permission)
		}
	}

	for _, role := range directRoles {
		access.DirectRoles = append(access.DirectRoles, store.RoleGrant{
			Role:        role,
			Permissions: permissionsByRole[role.ID],
		})
	}
	for _, row := range groupRows {
		access.GroupRoles = append(access.GroupRoles, store.GroupRoleGrant{
			Group: store.Group{
				ID:        row.GroupID,
				Name:      row.GroupName,
				Prefix:    row.GroupPrefix,
				GroupType: row.GroupType,
			},
			Role: store.Role{
				ID:          row.RoleID,
				Name:        row.RoleName,
				Description: row.RoleDescription,
				CreatedAt:   row.RoleCreatedAt,
				UpdatedAt:   row.RoleUpdatedAt,
			},
			Permissions: permissionsByRole[row.RoleID],
		})
	}
	return access, nil
}

func (s *RoleStore) SetUserDirectRoles(userID uint, roleIDs []uint) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("user_id = ?", userID).Delete(&store.UserRole{}).Error; err != nil {
			return err
		}
		seen := make(map[uint]bool, len(roleIDs))
		for _, roleID := range roleIDs {
			if roleID == 0 || seen[roleID] {
				continue
			}
			seen[roleID] = true
			var count int64
			if err := tx.Model(&store.Role{}).Where("id = ?", roleID).Count(&count).Error; err != nil {
				return err
			}
			if count == 0 {
				continue
			}
			if err := tx.Create(&store.UserRole{UserID: userID, RoleID: roleID}).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *RoleStore) ListRoles() (*[]store.Role, error) {
	var roles []store.Role
	if err := s.db.Order("name ASC, id ASC").Find(&roles).Error; err != nil {
		return nil, err
	}
	return &roles, nil
}

func (s *RoleStore) ListAllUsers() (*[]store.User, error) {
	var users []store.User
	if err := s.db.Order("first_name ASC, last_name ASC, id ASC").Find(&users).Error; err != nil {
		return nil, err
	}
	return &users, nil
}

func (s *RoleStore) GetRole(id uint) (*store.Role, error) {
	var role store.Role
	if err := s.db.First(&role, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &role, nil
}

func (s *RoleStore) GetRolePermissions(roleID uint) ([]string, error) {
	var permissions []string
	if err := s.db.Model(&store.RolePermission{}).
		Where("role_id = ?", roleID).
		Order("permission ASC").
		Pluck("permission", &permissions).Error; err != nil {
		return nil, err
	}
	return permissions, nil
}

func (s *RoleStore) CreateRole(role *store.Role, permissions []string) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(role).Error; err != nil {
			return err
		}
		return replaceRolePermissions(tx, role.ID, permissions)
	})
}

func (s *RoleStore) UpdateRole(role *store.Role, permissions []string) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Save(role).Error; err != nil {
			return err
		}
		return replaceRolePermissions(tx, role.ID, permissions)
	})
}

func replaceRolePermissions(tx *gorm.DB, roleID uint, permissions []string) error {
	if err := tx.Where("role_id = ?", roleID).Delete(&store.RolePermission{}).Error; err != nil {
		return err
	}
	seen := make(map[string]bool, len(permissions))
	for _, permission := range permissions {
		if permission == "" || seen[permission] {
			continue
		}
		seen[permission] = true
		if err := tx.Create(&store.RolePermission{RoleID: roleID, Permission: permission}).Error; err != nil {
			return err
		}
	}
	return nil
}

func (s *RoleStore) DeleteRole(id uint) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("role_id = ?", id).Delete(&store.RolePermission{}).Error; err != nil {
			return err
		}
		if err := tx.Where("role_id = ?", id).Delete(&store.UserRole{}).Error; err != nil {
			return err
		}
		if err := tx.Where("role_id = ?", id).Delete(&store.GroupRole{}).Error; err != nil {
			return err
		}
		return tx.Delete(&store.Role{}, id).Error
	})
}

func (s *RoleStore) GetRoleAssignments(roleID uint) (*store.RoleAssignments, error) {
	var userIDs []uint
	if err := s.db.Model(&store.UserRole{}).Where("role_id = ?", roleID).Pluck("user_id", &userIDs).Error; err != nil {
		return nil, err
	}
	var groupIDs []uint
	if err := s.db.Model(&store.GroupRole{}).Where("role_id = ?", roleID).Pluck("group_id", &groupIDs).Error; err != nil {
		return nil, err
	}

	assignments := &store.RoleAssignments{Users: []store.User{}, Groups: []store.Group{}}
	if len(userIDs) > 0 {
		if err := s.db.Where("id IN ?", userIDs).Order("first_name ASC, last_name ASC, id ASC").Find(&assignments.Users).Error; err != nil {
			return nil, err
		}
	}
	if len(groupIDs) > 0 {
		if err := s.db.Where("id IN ?", groupIDs).Order("name ASC, id ASC").Find(&assignments.Groups).Error; err != nil {
			return nil, err
		}
	}
	return assignments, nil
}

func (s *RoleStore) SetRoleAssignments(role *store.Role, permissions []string, userIDs []uint, groupIDs []uint) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Save(role).Error; err != nil {
			return err
		}
		if err := replaceRolePermissions(tx, role.ID, permissions); err != nil {
			return err
		}
		if err := tx.Where("role_id = ?", role.ID).Delete(&store.UserRole{}).Error; err != nil {
			return err
		}
		if err := tx.Where("role_id = ?", role.ID).Delete(&store.GroupRole{}).Error; err != nil {
			return err
		}
		seenUsers := make(map[uint]bool, len(userIDs))
		for _, userID := range userIDs {
			if userID == 0 || seenUsers[userID] {
				continue
			}
			seenUsers[userID] = true
			var count int64
			if err := tx.Model(&store.User{}).Where("id = ?", userID).Count(&count).Error; err != nil {
				return err
			}
			if count == 0 {
				continue
			}
			if err := tx.Create(&store.UserRole{UserID: userID, RoleID: role.ID}).Error; err != nil {
				return err
			}
		}
		seenGroups := make(map[uint]bool, len(groupIDs))
		for _, groupID := range groupIDs {
			if groupID == 0 || seenGroups[groupID] {
				continue
			}
			seenGroups[groupID] = true
			var count int64
			if err := tx.Model(&store.Group{}).Where("id = ?", groupID).Count(&count).Error; err != nil {
				return err
			}
			if count == 0 {
				continue
			}
			if err := tx.Create(&store.GroupRole{GroupID: groupID, RoleID: role.ID}).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

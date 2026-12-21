package dbstore

import (
	"sjb_site/internal/store"

	"gorm.io/gorm"
)

type GroupUserStore struct {
	db *gorm.DB
}

type NewGroupUserStoreParams struct {
	DB *gorm.DB
}

func NewGroupUserStore(params NewGroupUserStoreParams) *GroupUserStore {
	return &GroupUserStore{
		db: params.DB,
	}
}

func (s *GroupUserStore) AddUserToGroup(userId uint, groupId uint) error {
	return s.db.Create(&store.GroupUser{
		UserID:  userId,
		GroupID: groupId,
	}).Error
}

func (s *GroupUserStore) GetUsersByGroup(groupId string) (*[]store.User, error) {
	var users []store.User

	err := s.db.Joins("JOIN group_users ON group_users.user_id = users.id").
		Where("group_users.group_id = ?", groupId).
		Find(&users).Error

	return &users, err
}

func (s *GroupUserStore) GetGroupsByUser(userId string) (*[]store.Group, error) {
	var groups []store.Group

	err := s.db.Joins("JOIN group_users ON group_users.group_id = groups.id").
		Where("group_users.user_id = ?", userId).
		Order("groups.group_type").
		Find(&groups).Error

	return &groups, err
}

func (s *GroupUserStore) GetGroupUserByUser(userId string) (*[]store.GroupUser, error) {
	var groupUsers []store.GroupUser

	err := s.db.Preload("Group").Where("user_id = ?", userId).Find(&groupUsers).Error

	return &groupUsers, err
}

func (s *GroupUserStore) GetGroupUserByGroup(groupId string) (*[]store.GroupUser, error) {
	var groupUsers []store.GroupUser

	err := s.db.Preload("User").Where("group_id = ?", groupId).Find(&groupUsers).Error

	return &groupUsers, err
}

func (s *GroupUserStore) GetGroupUser(groupID uint, userID uint) (*store.GroupUser, error) {
	var member store.GroupUser
	err := s.db.Preload("User").
		Where("group_id = ? AND user_id = ?", groupID, userID).
		First(&member).Error
	if err != nil {
		return nil, err
	}
	return &member, nil
}

func (s *GroupUserStore) CreateGroupUser(member *store.GroupUser) error {
	query := s.db.Omit("Group", "User")
	if member.Function == "" {
		query = query.Omit("Function")
	}
	return query.Create(member).Error
}

func (s *GroupUserStore) UpdateGroupUser(member *store.GroupUser) error {
	updates := map[string]any{
		"status": member.Status,
		"title":  member.Title,
	}
	if member.Function == "" {
		updates["function"] = nil
	} else {
		updates["function"] = member.Function
	}
	return s.db.Model(&store.GroupUser{}).
		Where("group_id = ? AND user_id = ?", member.GroupID, member.UserID).
		Updates(updates).Error
}

func (s *GroupUserStore) DeleteGroupUser(groupID uint, userID uint) error {
	return s.db.Where("group_id = ? AND user_id = ?", groupID, userID).
		Delete(&store.GroupUser{}).Error
}

func (s *GroupUserStore) IsGroupChair(groupID uint, userID uint) (bool, error) {
	var count int64
	err := s.db.Model(&store.GroupUser{}).
		Where("group_id = ? AND user_id = ? AND function = ? AND status = ?", groupID, userID, "voorzitter", "lid").
		Count(&count).Error
	return count > 0, err
}

func (s *GroupUserStore) IsGroupTreasurer(groupID uint, userID uint) (bool, error) {
	var count int64
	err := s.db.Model(&store.GroupUser{}).
		Where("group_id = ? AND user_id = ? AND function = ? AND status = ?", groupID, userID, "penningmeester", "lid").
		Count(&count).Error
	return count > 0, err
}

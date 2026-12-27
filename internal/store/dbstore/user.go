package dbstore

import (
	"database/sql"
	"errors"
	"fmt"
	"sjb_site/internal/hash"
	"sjb_site/internal/store"
	"sort"
	"strings"
	"time"

	"gorm.io/gorm"
)

type UserStore struct {
	db           *gorm.DB
	passwordhash hash.PasswordHash
}

type NewUserStoreParams struct {
	DB           *gorm.DB
	PasswordHash hash.PasswordHash
}

func NewUserStore(params NewUserStoreParams) *UserStore {
	return &UserStore{
		db:           params.DB,
		passwordhash: params.PasswordHash,
	}
}

func (s *UserStore) CreateUser(username string, password string) error {

	hashedPassword, err := s.passwordhash.GenerateFromPassword(password)
	if err != nil {
		return err
	}

	return s.db.Create(&store.User{
		Username: username,
		Password: hashedPassword,
	}).Error
}

func (s *UserStore) GetUser(username string) (*store.User, error) {

	var user store.User
	err := s.db.Where("username = ?", username).First(&user).Error

	if err != nil {
		return nil, err
	}
	return &user, err
}

func (s *UserStore) GetUserById(userId string) (*store.User, error) {

	var user store.User
	err := s.db.Where("id = ?", userId).First(&user).Error

	if err != nil {
		return nil, err
	}
	return &user, err
}

func (s *UserStore) SearchUsers(search string) (*[]store.User, error) {
	pattern := fmt.Sprintf("%%%s%%", search)
	var users []store.User
	err := s.db.
		Where("username LIKE ? OR first_name LIKE ? OR last_name LIKE ? OR email LIKE ?", pattern, pattern, pattern, pattern).
		Order("first_name ASC, last_name ASC, username ASC").
		Find(&users).Error

	if err != nil {
		return nil, err
	}
	return &users, err
}

// GetUsersByJaarlaag returns the members of the index-th newest membership
// year. The index is zero-based and follows the same pattern as jaarclubs.
func (s *UserStore) GetUsersByJaarlaag(index int) (*store.UserCohort, error) {
	if index < 0 {
		return nil, nil
	}

	var year int
	err := s.db.Raw(
		"SELECT YEAR(start_date) AS year FROM users WHERE start_date IS NOT NULL GROUP BY YEAR(start_date) ORDER BY year DESC LIMIT 1 OFFSET ?",
		index,
	).Row().Scan(&year)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	var users []store.User
	if err := s.db.Where("YEAR(start_date) = ?", year).
		Order("last_name ASC, first_name ASC").
		Find(&users).Error; err != nil {
		return nil, err
	}

	return &store.UserCohort{Year: year, Users: users}, nil
}

// SearchDirectory combines person-field matches with matches on the names of
// current and historical groups. Group matches exclude meelopers and include
// child editions linked through parent_groups.
func (s *UserStore) SearchDirectory(search string) (*[]store.DirectoryEntry, error) {
	tokens := strings.Fields(strings.TrimSpace(search))
	if len(tokens) == 0 {
		return &[]store.DirectoryEntry{}, nil
	}

	entries := make(map[uint]*store.DirectoryEntry)
	directMatches := make(map[uint]bool)

	personSearch := "CONCAT_WS(' ', COALESCE(first_name, ''), COALESCE(last_name, ''), COALESCE(username, ''), COALESCE(email, ''), COALESCE(phone_number, ''), COALESCE(adres, ''), COALESCE(postal_code, ''), COALESCE(street, ''), COALESCE(house_number, ''))"
	personQuery := s.db.Model(&store.User{})
	for _, token := range tokens {
		personQuery = personQuery.Where("LOCATE(LOWER(?), LOWER("+personSearch+")) > 0", token)
	}

	var users []store.User
	if err := personQuery.Find(&users).Error; err != nil {
		return nil, err
	}
	for _, user := range users {
		u := user
		entries[u.ID] = &store.DirectoryEntry{User: u}
		directMatches[u.ID] = true
	}

	groupQuery := s.db.Model(&store.Group{}).
		Where("hidden = ? AND group_type <> ?", false, "extra")
	for _, token := range tokens {
		groupQuery = groupQuery.Where("LOCATE(LOWER(?), LOWER(REPLACE(name, ' ', ''))) > 0", token)
	}

	var matchedGroups []store.Group
	if err := groupQuery.Find(&matchedGroups).Error; err != nil {
		return nil, err
	}

	groupIDs, err := s.expandGroupIDs(matchedGroups)
	if err != nil {
		return nil, err
	}

	if len(groupIDs) > 0 {
		var groupUsers []store.GroupUser
		err := s.db.
			Preload("User").
			Preload("Group").
			Where("group_id IN ?", groupIDs).
			Where("(status IS NULL OR status <> ?)", "meeloper").
			Find(&groupUsers).Error
		if err != nil {
			return nil, err
		}

		for _, groupUser := range groupUsers {
			entry, exists := entries[groupUser.UserID]
			if !exists {
				entry = &store.DirectoryEntry{User: groupUser.User}
				entries[groupUser.UserID] = entry
			}
			if !containsGroup(entry.Groups, groupUser.Group.ID) {
				entry.Groups = append(entry.Groups, groupUser.Group)
			}
		}
	}

	result := make([]store.DirectoryEntry, 0, len(entries))
	for _, entry := range entries {
		sort.Slice(entry.Groups, func(i, j int) bool {
			return strings.ToLower(entry.Groups[i].Name) < strings.ToLower(entry.Groups[j].Name)
		})
		result = append(result, *entry)
	}

	sort.SliceStable(result, func(i, j int) bool {
		directI := directMatches[result[i].User.ID]
		directJ := directMatches[result[j].User.ID]
		if directI != directJ {
			return directI
		}
		lastI := strings.ToLower(result[i].User.LastName)
		lastJ := strings.ToLower(result[j].User.LastName)
		if lastI != lastJ {
			return lastI < lastJ
		}
		firstI := strings.ToLower(result[i].User.FirstName)
		firstJ := strings.ToLower(result[j].User.FirstName)
		if firstI != firstJ {
			return firstI < firstJ
		}
		return result[i].User.ID < result[j].User.ID
	})

	return &result, nil
}

func (s *UserStore) expandGroupIDs(groups []store.Group) ([]uint, error) {
	seen := make(map[uint]bool, len(groups))
	ids := make([]uint, 0, len(groups))
	queue := make([]uint, 0, len(groups))

	for _, group := range groups {
		if group.ID == 0 || seen[group.ID] || !group.IsPubliclyVisible() {
			continue
		}
		seen[group.ID] = true
		ids = append(ids, group.ID)
		queue = append(queue, group.ID)
	}

	for len(queue) > 0 {
		var childIDs []uint
		if err := s.db.Model(&store.Group{}).
			Joins("JOIN parent_groups ON parent_groups.child_id = groups.id").
			Where("parent_groups.parent_id IN ?", queue).
			Where("groups.hidden = ? AND groups.group_type <> ?", false, "extra").
			Pluck("groups.id", &childIDs).Error; err != nil {
			return nil, err
		}
		queue = queue[:0]
		for _, childID := range childIDs {
			if seen[childID] {
				continue
			}
			seen[childID] = true
			ids = append(ids, childID)
			queue = append(queue, childID)
		}
	}

	return ids, nil
}

func containsGroup(groups []store.Group, id uint) bool {
	for _, group := range groups {
		if group.ID == id {
			return true
		}
	}
	return false
}

// GetWoonkaartMembers returns all members who are not marked as old members.
// Ended memberships are filtered by the woonkaart view using EndDate.
func (s *UserStore) GetWoonkaartMembers() ([]store.User, error) {
	var users []store.User
	err := s.db.
		Where("user_type <> ?", "oud_lid").
		Order("first_name ASC, last_name ASC, id ASC").
		Find(&users).Error
	if err != nil {
		return nil, err
	}
	return users, nil
}

// ListUsersWithUploadedProfileImage returns the users whose profile image is
// an uploaded file below the uploads directory.
func (s *UserStore) ListUsersWithUploadedProfileImage() ([]store.User, error) {
	var users []store.User
	err := s.db.
		Select("id", "image").
		Where("image LIKE ?", "/static/uploads/user/%").
		Order("id ASC").
		Find(&users).Error
	if err != nil {
		return nil, err
	}
	return users, nil
}

// UpdateUserImage updates only the profile image path of a user.
func (s *UserStore) UpdateUserImage(userID uint, imagePath string) error {
	return s.db.Model(&store.User{}).Where("id = ?", userID).Update("image", imagePath).Error
}

func (s *UserStore) PatchUser(user store.User) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		if user.ClearDebtorNumber {
			user.DebtorNumber = nil
		}
		if user.DebtorNumber != nil {
			var count int64
			if err := tx.Model(&store.User{}).
				Where("debtor_number = ? AND id <> ?", *user.DebtorNumber, user.ID).
				Count(&count).Error; err != nil {
				return err
			}
			if count > 0 {
				return store.ErrDebtorNumberInUse
			}
			if err := tx.Model(&store.Group{}).
				Where("debtor_number = ?", *user.DebtorNumber).
				Count(&count).Error; err != nil {
				return err
			}
			if count > 0 {
				return store.ErrDebtorNumberInUse
			}
		}
		if user.ClearDebtorNumber {
			if err := tx.Model(&store.User{}).Where("id = ?", user.ID).Update("debtor_number", nil).Error; err != nil {
				return err
			}
		}
		if user.Password != "" {
			if err := tx.Model(&store.PasswordResetToken{}).
				Where("user_id = ? AND used_at IS NULL", user.ID).
				Update("used_at", time.Now()).Error; err != nil {
				return err
			}
		}
		if err := tx.Model(&store.User{}).Where("id = ?", user.ID).Updates(user).Error; err != nil {
			return err
		}
		if user.AddressPresent {
			return tx.Model(&store.User{}).Where("id = ?", user.ID).Updates(map[string]any{
				"adres":        user.Adres,
				"postal_code":  user.PostalCode,
				"street":       user.Street,
				"house_number": user.HouseNumber,
				"latitude":     user.Latitude,
				"longitude":    user.Longitude,
			}).Error
		}
		return nil
	})
}

func (s *UserStore) DeleteUser(userId string) error {
	return s.db.Delete(&store.User{}, userId).Error
}

// UpdateLastSeen records when a member last opened the home page.
func (s *UserStore) UpdateLastSeen(userID uint, at time.Time) error {
	return s.db.Model(&store.User{}).Where("id = ?", userID).Update("last_seen_at", at).Error
}

// GetRandomMembers returns a random sample of current members for the compact
// member sidebar. It is not part of store.UserStore so small test stubs do not
// need to implement it.
func (s *UserStore) GetRandomMembers(limit int) ([]store.User, error) {
	if limit <= 0 {
		limit = 6
	}
	var users []store.User
	err := s.db.Where("user_type = ?", "lid").Order("RAND()").Limit(limit).Find(&users).Error
	return users, err
}

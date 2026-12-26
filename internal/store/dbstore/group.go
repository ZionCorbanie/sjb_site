package dbstore

import (
	"errors"
	"sjb_site/internal/store"

	"gorm.io/gorm"
)

type GroupStore struct {
	db *gorm.DB
}

type NewGroupStoreParams struct {
	DB *gorm.DB
}

func NewGroupStore(params NewGroupStoreParams) *GroupStore {
	return &GroupStore{
		db: params.DB,
	}
}

func (s *GroupStore) CreateGroup(group *store.Group) error {
	return s.SaveGroup(group, 0)
}

func (s *GroupStore) GetGroup(groupId string) (*store.Group, error) {

	var group store.Group
	err := s.db.Preload("House").Where("id = ?", groupId).First(&group).Error

	if err != nil {
		return nil, err
	}
	return &group, err
}

func (s *GroupStore) publicGroups() *gorm.DB {
	return s.db.Where("hidden = ? AND group_type <> ?", false, "extra")
}

func (s *GroupStore) GetGroupsByType(groupType string) (*[]store.Group, error) {
	var groups []store.Group
	err := s.publicGroups().Preload("House").Where("group_type = ?", groupType).Find(&groups).Error

	if err != nil {
		return nil, err
	}
	return &groups, err
}

func (s *GroupStore) GetJaarclubs(jaarlaag int) (*[]store.Group, error) {
	var groups []store.Group
	subQuery := s.publicGroups().Table("groups").Select("YEAR(start_date) as year").Where("group_type = ?", "jaarclub").Group("year").Order("start_date DESC").Offset(jaarlaag).Limit(1)
	err := s.publicGroups().Where("group_type = ? AND YEAR(start_date) = (?)", "jaarclub", subQuery).Find(&groups).Error
	return &groups, err
}

func (s *GroupStore) GetCommissies() (*[]store.Group, error) {
	var commissies []store.Group

	query := `
		SELECT 
			g.id, 
			IF(p.name IS NOT NULL, p.name, g.name) AS name,
			g.image,
			g.group_type,
			g.start_date,
			g.end_date
		FROM groups g
		LEFT JOIN parent_groups pg ON pg.child_id = g.id
		LEFT JOIN groups p ON pg.parent_id = p.id AND p.hidden = 0 AND p.group_type <> 'extra'
		INNER JOIN (
			SELECT 
				COALESCE(pg.parent_id, g.id) AS group_key,
				MAX(g.start_date) AS max_start
			FROM groups g
			LEFT JOIN parent_groups pg ON pg.child_id = g.id
			WHERE g.group_type = ? AND g.hidden = 0 AND g.group_type <> 'extra'
			GROUP BY group_key
		) latest ON latest.max_start = g.start_date 
		         AND COALESCE(pg.parent_id, g.id) = latest.group_key
		WHERE g.group_type = ? AND g.hidden = 0 AND g.group_type <> 'extra'
		ORDER BY g.end_date ASC, name;
	`

	err := s.db.Raw(query, "commissie", "commissie").Scan(&commissies).Error
	if err != nil {
		return nil, err
	}
	return &commissies, nil
}

func (s *GroupStore) GetSimilarGroups(group *store.Group) (*[]store.Group, string, error) {
	var groups []store.Group
	var title string
	var err error
	const activeEndDate = "(end_date IS NULL OR end_date = '0000-00-00 00:00:00')"
	switch group.GroupType {
	case "jaarclub":
		err = s.publicGroups().Where("group_type = ? AND year(start_date) = year(?) AND id != ?", "jaarclub", group.StartDate, group.ID).Find(&groups).Error
		title = "Jaarclubs uit " + group.StartDate.Format("2006")
	case "barploeg":
		err = s.publicGroups().Where("group_type = ? AND "+activeEndDate+" AND id != ?", "barploeg", group.ID).Find(&groups).Error
		title = "Barploegen"
	case "ondervereniging":
		err = s.publicGroups().Where("group_type = ? AND "+activeEndDate+" AND id != ?", "ondervereniging", group.ID).Find(&groups).Error
		title = "Onderverenigingen"
	case "commissie":
		subquery := s.db.Select("parent_id").Table("parent_groups p").Where("p.child_id = ?", group.ID)
		err = s.publicGroups().Joins("JOIN parent_groups pg ON groups.id = pg.child_id").
			Where("pg.parent_id = (?) AND groups.id != ?", subquery, group.ID).
			Find(&groups).Error
		title = "Commissies"
	case "dispuut":
		err = s.publicGroups().Where("group_type = ? AND "+activeEndDate+" AND id != ?", "dispuut", group.ID).Find(&groups).Error
		title = "Disputen"
	case "bestuur":
		err = s.publicGroups().Where("group_type = ? AND id != ?", "bestuur", group.ID).Find(&groups).Error
		title = "Besturen"
	case "huis":
		err = s.publicGroups().Where("group_type = ? AND id != ?", "huis", group.ID).Find(&groups).Error
		title = "Huizen"
	case "gilde":
		err = s.publicGroups().Where("group_type = ? AND "+activeEndDate+" AND id != ?", "gilde", group.ID).Find(&groups).Error
		title = "Gilden"
	case "werkgroep":
		err = s.publicGroups().Where("group_type = ? AND "+activeEndDate+" AND id != ?", "werkgroep", group.ID).Find(&groups).Error
		title = "Werkgroepen"
	}

	if err != nil {
		return nil, "", err
	}

	return &groups, title, err
}

func (s *GroupStore) GetAllGroups() (*[]store.Group, error) {
	var groups []store.Group
	if err := s.db.Preload("House").Order("name ASC, id ASC").Find(&groups).Error; err != nil {
		return nil, err
	}
	return &groups, nil
}

// GetWoonkaartHouses returns all house groups, including ambassador houses
// and their separate house details.
func (s *GroupStore) GetWoonkaartHouses() ([]store.Group, error) {
	var groups []store.Group
	if err := s.db.Preload("House").Where("group_type = ?", "huis").Order("name ASC, id ASC").Find(&groups).Error; err != nil {
		return nil, err
	}
	return groups, nil
}

func (s *GroupStore) GetParentGroups() (*[]store.ParentGroup, error) {
	var parentGroups []store.ParentGroup
	if err := s.db.Find(&parentGroups).Error; err != nil {
		return nil, err
	}
	return &parentGroups, nil
}

func (s *GroupStore) GetParentGroup(childID uint) (*store.Group, error) {
	var parent store.Group
	err := s.db.Table("groups").
		Select("groups.*").
		Joins("JOIN parent_groups ON parent_groups.parent_id = groups.id").
		Where("parent_groups.child_id = ?", childID).
		First(&parent).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &parent, nil
}

func (s *GroupStore) GetChildGroups(parentID uint) (*[]store.Group, error) {
	var groups []store.Group
	err := s.db.Joins("JOIN parent_groups ON parent_groups.child_id = groups.id").
		Where("parent_groups.parent_id = ?", parentID).
		Order("groups.name ASC, groups.id ASC").
		Find(&groups).Error
	if err != nil {
		return nil, err
	}
	return &groups, nil
}

func (s *GroupStore) SaveGroup(group *store.Group, parentID uint) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		if group.DebtorNumber != nil {
			var count int64
			if err := tx.Model(&store.Group{}).
				Where("debtor_number = ? AND id <> ?", *group.DebtorNumber, group.ID).
				Count(&count).Error; err != nil {
				return err
			}
			if count > 0 {
				return store.ErrDebtorNumberInUse
			}
			if err := tx.Model(&store.User{}).
				Where("debtor_number = ?", *group.DebtorNumber).
				Count(&count).Error; err != nil {
				return err
			}
			if count > 0 {
				return store.ErrDebtorNumberInUse
			}
		}
		house := group.House
		if group.ID == 0 {
			if err := tx.Omit("House").Create(group).Error; err != nil {
				return err
			}
		} else if err := tx.Omit("House").Save(group).Error; err != nil {
			return err
		}

		if group.GroupType == "huis" {
			if house == nil {
				house = &store.House{}
			}
			house.GroupID = group.ID
			if err := tx.Omit("Group").Save(house).Error; err != nil {
				return err
			}
			group.House = house
		} else {
			if err := tx.Where("group_id = ?", group.ID).Delete(&store.House{}).Error; err != nil {
				return err
			}
			group.House = nil
		}

		if err := tx.Where("child_id = ?", group.ID).Delete(&store.ParentGroup{}).Error; err != nil {
			return err
		}
		if parentID != 0 && parentID != group.ID {
			if err := tx.Create(&store.ParentGroup{ParentID: parentID, ChildID: group.ID}).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *GroupStore) DeleteGroup(groupId string) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("parent_id = ? OR child_id = ?", groupId, groupId).Delete(&store.ParentGroup{}).Error; err != nil {
			return err
		}
		if err := tx.Where("group_id = ?", groupId).Delete(&store.GroupUser{}).Error; err != nil {
			return err
		}
		if err := tx.Where("group_id = ?", groupId).Delete(&store.House{}).Error; err != nil {
			return err
		}
		return tx.Delete(&store.Group{}, groupId).Error
	})
}

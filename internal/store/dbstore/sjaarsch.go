package dbstore

import (
	"encoding/json"
	"errors"
	"math/rand/v2"
	"sjb_site/internal/store"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const sjaarschStateID uint = 1

// SjaarschStore keeps a persisted shuffle bag for the daily first-year member.
// The bag is stored on a singleton row so the chosen sjaarsch stays stable for
// the whole day and the remaining order survives restarts.
type SjaarschStore struct {
	db      *gorm.DB
	shuffle func(n int, swap func(i, j int))
}

type SjaarschStoreParams struct {
	DB *gorm.DB
}

func NewSjaarschStore(params SjaarschStoreParams) *SjaarschStore {
	return &SjaarschStore{
		db:      params.DB,
		shuffle: rand.Shuffle,
	}
}

func (s *SjaarschStore) GetDailySjaarsch(day time.Time) (*store.DailySjaarsch, error) {
	return s.resolveDailySjaarsch(day, false)
}

func (s *SjaarschStore) ResetDailySjaarsch(day time.Time) (*store.DailySjaarsch, error) {
	return s.resolveDailySjaarsch(day, true)
}

func (s *SjaarschStore) resolveDailySjaarsch(day time.Time, reset bool) (*store.DailySjaarsch, error) {
	dayKey := day.Format("2006-01-02")

	if !reset {
		selected, found, err := s.getSameDaySjaarsch(day, dayKey)
		if err != nil {
			return nil, err
		}
		if found {
			return s.dailySjaarsch(selected)
		}
	}

	var selected *store.User
	err := s.db.Transaction(func(tx *gorm.DB) error {
		state, err := s.lockState(tx)
		if err != nil {
			return err
		}

		eligible, err := s.eligibleSjaarschen(tx, day)
		if err != nil {
			return err
		}

		user, changed := applySjaarschTransition(state, dayKey, eligible, reset, s.shuffle)
		if changed {
			if err := tx.Save(state).Error; err != nil {
				return err
			}
		}

		if user != nil {
			copied := *user
			selected = &copied
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if selected == nil {
		return nil, nil
	}
	return s.dailySjaarsch(selected)
}

func (s *SjaarschStore) dailySjaarsch(user *store.User) (*store.DailySjaarsch, error) {
	jaarclub, err := s.jaarclubForUser(user.ID)
	if err != nil {
		return nil, err
	}
	return &store.DailySjaarsch{
		User:     user,
		Jaarclub: jaarclub,
	}, nil
}

// jaarclubForUser returns the jaarclub of a member. Jaarclubs are groups of
// type "jaarclub" within a member's jaarlaag; a member belongs to one.
func (s *SjaarschStore) jaarclubForUser(userID uint) (*store.Group, error) {
	var group store.Group
	err := s.db.Model(&store.Group{}).
		Joins("JOIN group_users ON group_users.group_id = groups.id").
		Where("group_users.user_id = ?", userID).
		Where("groups.group_type = ?", "jaarclub").
		Where("(group_users.status IS NULL OR group_users.status <> ?)", "meeloper").
		Order("groups.start_date DESC, groups.id DESC").
		Take(&group).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &group, nil
}

// getSameDaySjaarsch serves the common case without locking or writing: once a
// day has been chosen, every request that day gets the same eligible member.
func (s *SjaarschStore) getSameDaySjaarsch(day time.Time, dayKey string) (*store.User, bool, error) {
	var state store.SjaarschState
	err := s.db.First(&state, sjaarschStateID).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	if state.Day != dayKey || state.CurrentUserID == 0 {
		return nil, false, nil
	}

	var user store.User
	err = s.db.First(&user, state.CurrentUserID).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	if !isEligibleSjaarschUser(user, day) {
		return nil, false, nil
	}

	return &user, true, nil
}

func (s *SjaarschStore) lockState(tx *gorm.DB) (*store.SjaarschState, error) {
	seed := store.SjaarschState{
		ID:           sjaarschStateID,
		RemainingIDs: "[]",
	}
	if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&seed).Error; err != nil {
		return nil, err
	}

	var state store.SjaarschState
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&state, sjaarschStateID).Error; err != nil {
		return nil, err
	}
	return &state, nil
}

func (s *SjaarschStore) eligibleSjaarschen(tx *gorm.DB, day time.Time) ([]store.User, error) {
	start, end := sjaarschAcademicYearRange(day)

	var users []store.User
	err := tx.
		Where("user_type = ?", "lid").
		Where("start_date >= ? AND start_date < ?", start, end).
		Order("id ASC").
		Find(&users).Error
	if err != nil {
		return nil, err
	}

	eligible := make([]store.User, 0, len(users))
	for _, user := range users {
		if isEligibleSjaarschUser(user, day) {
			eligible = append(eligible, user)
		}
	}
	return eligible, nil
}

func isEligibleSjaarschUser(user store.User, day time.Time) bool {
	if user.UserType != "lid" {
		return false
	}
	start, end := sjaarschAcademicYearRange(day)
	if user.StartDate.Before(start) || !user.StartDate.Before(end) {
		return false
	}
	if !user.EndDate.IsZero() && !user.EndDate.After(day) {
		return false
	}
	return true
}

func sjaarschAcademicYearRange(day time.Time) (time.Time, time.Time) {
	startYear := day.Year()
	if day.Month() < time.September {
		startYear--
	}
	start := time.Date(startYear, time.September, 1, 0, 0, 0, 0, day.Location())
	return start, start.AddDate(1, 0, 0)
}

// applySjaarschTransition advances the persisted shuffle bag for the given day.
// It returns the selected user and whether the state changed.
func applySjaarschTransition(state *store.SjaarschState, dayKey string, eligible []store.User, reset bool, shuffle func(n int, swap func(i, j int))) (*store.User, bool) {
	if shuffle == nil {
		shuffle = rand.Shuffle
	}

	byID := make(map[uint]store.User, len(eligible))
	for _, user := range eligible {
		byID[user.ID] = user
	}

	pick := func(id uint) *store.User {
		user, ok := byID[id]
		if !ok {
			return nil
		}
		return &user
	}

	previousCurrent := state.CurrentUserID

	if reset {
		ids := shuffledIDs(eligible, shuffle)
		if len(ids) == 0 {
			setSjaarschState(state, dayKey, 0, nil)
			return nil, true
		}
		avoidSameFirst(ids, previousCurrent)
		setSjaarschState(state, dayKey, ids[0], ids[1:])
		return pick(ids[0]), true
	}

	if state.Day == dayKey && previousCurrent != 0 {
		if user, ok := byID[previousCurrent]; ok {
			copied := user
			return &copied, false
		}
	}

	remaining := filterRemaining(parseRemainingIDs(state.RemainingIDs), byID, previousCurrent)
	if len(remaining) > 0 {
		chosen := remaining[0]
		setSjaarschState(state, dayKey, chosen, remaining[1:])
		return pick(chosen), true
	}

	ids := shuffledIDs(eligible, shuffle)
	if len(ids) == 0 {
		setSjaarschState(state, dayKey, 0, nil)
		return nil, true
	}
	avoidSameFirst(ids, previousCurrent)
	setSjaarschState(state, dayKey, ids[0], ids[1:])
	return pick(ids[0]), true
}

func shuffledIDs(users []store.User, shuffle func(n int, swap func(i, j int))) []uint {
	ids := make([]uint, len(users))
	for i, user := range users {
		ids[i] = user.ID
	}
	shuffle(len(ids), func(i, j int) {
		ids[i], ids[j] = ids[j], ids[i]
	})
	return ids
}

func avoidSameFirst(ids []uint, previous uint) {
	if len(ids) > 1 && ids[0] == previous {
		ids[0], ids[1] = ids[1], ids[0]
	}
}

func setSjaarschState(state *store.SjaarschState, dayKey string, currentID uint, remaining []uint) {
	state.Day = dayKey
	state.CurrentUserID = currentID
	state.RemainingIDs = encodeRemainingIDs(remaining)
}

func filterRemaining(ids []uint, byID map[uint]store.User, excludeID uint) []uint {
	result := make([]uint, 0, len(ids))
	seen := make(map[uint]bool, len(ids))
	for _, id := range ids {
		if id == 0 || id == excludeID || seen[id] {
			continue
		}
		if _, ok := byID[id]; !ok {
			continue
		}
		seen[id] = true
		result = append(result, id)
	}
	return result
}

func parseRemainingIDs(raw string) []uint {
	if raw == "" {
		return nil
	}
	var ids []uint
	if err := json.Unmarshal([]byte(raw), &ids); err != nil {
		return nil
	}
	return ids
}

func encodeRemainingIDs(ids []uint) string {
	if ids == nil {
		ids = []uint{}
	}
	data, err := json.Marshal(ids)
	if err != nil {
		return "[]"
	}
	return string(data)
}

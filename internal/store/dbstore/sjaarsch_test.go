package dbstore

import (
	"testing"
	"time"

	"sjb_site/internal/store"
)

func couldNotShuffle() func(n int, swap func(i, j int)) {
	return func(n int, swap func(i, j int)) {}
}

func reverseShuffle(n int, swap func(i, j int)) {
	for i := 0; i < n/2; i++ {
		swap(i, n-1-i)
	}
}

func rotateRightShuffle(n int, swap func(i, j int)) {
	for i := n - 1; i > 0; i-- {
		swap(i, i-1)
	}
}

func transitionUsers(ids ...uint) []store.User {
	users := make([]store.User, len(ids))
	for i, id := range ids {
		users[i] = store.User{
			ID:       id,
			Username: "lid",
			UserType: "lid",
		}
	}
	return users
}

func TestApplySjaarschTransitionCyclesWithoutRepeatsThenReshuffles(t *testing.T) {
	state := &store.SjaarschState{RemainingIDs: "[]"}
	eligible := transitionUsers(1, 2, 3)
	identity := couldNotShuffle()

	var seen []uint
	for _, day := range []string{"2026-12-20", "2026-12-21", "2026-12-22"} {
		user, changed := applySjaarschTransition(state, day, eligible, false, identity)
		if user == nil || !changed {
			t.Fatalf("expected selected user on %s, got user=%v changed=%v", day, user, changed)
		}
		seen = append(seen, user.ID)
	}
	want := []uint{1, 2, 3}
	for i := range want {
		if seen[i] != want[i] {
			t.Fatalf("expected cycle order %v, got %v", want, seen)
		}
	}
	if state.RemainingIDs != "[]" {
		t.Fatalf("expected empty queue after full cycle, got %q", state.RemainingIDs)
	}

	// Same day stays stable even if the shuffle would pick someone else.
	user, changed := applySjaarschTransition(state, "2026-12-22", eligible, false, reverseShuffle)
	if user == nil || user.ID != 3 || changed {
		t.Fatalf("expected stable same-day user 3 without state change, got user=%v changed=%v", user, changed)
	}

	// The next day reshuffles, but avoids repeating the previous day's member
	// as the first pick of the new round.
	user, changed = applySjaarschTransition(state, "2026-12-23", eligible, false, rotateRightShuffle)
	if user == nil || user.ID != 1 || !changed {
		t.Fatalf("expected rescheduled user 1 instead of consecutive 3, got user=%v changed=%v", user, changed)
	}
	if state.RemainingIDs != "[3,2]" {
		t.Fatalf("unexpected remaining queue after reshuffle: %q", state.RemainingIDs)
	}
}

func TestApplySjaarschTransitionResetStartsFreshRoundWithNewMembers(t *testing.T) {
	day := "2026-12-20"
	state := &store.SjaarschState{RemainingIDs: "[]"}
	eligible := transitionUsers(1, 2)
	identity := couldNotShuffle()

	user, _ := applySjaarschTransition(state, day, eligible, false, identity)
	if user == nil || user.ID != 1 {
		t.Fatalf("expected first user 1, got %v", user)
	}
	user, _ = applySjaarschTransition(state, "2026-12-21", eligible, false, identity)
	if user == nil || user.ID != 2 {
		t.Fatalf("expected second user 2, got %v", user)
	}

	// A new member was added; resetting replaces today's pick and starts a
	// fresh shuffled round containing everyone.
	eligible = transitionUsers(1, 2, 3)
	user, changed := applySjaarschTransition(state, "2026-12-21", eligible, true, identity)
	if user == nil || user.ID != 1 || !changed {
		t.Fatalf("expected reset to select a member from the new round, got user=%v changed=%v", user, changed)
	}
	if state.Day != "2026-12-21" || state.CurrentUserID != 1 {
		t.Fatalf("expected reset state for today, got %+v", state)
	}

	var round []uint
	round = append(round, user.ID)
	for _, nextDay := range []string{"2026-12-22", "2026-12-23"} {
		next, _ := applySjaarschTransition(state, nextDay, eligible, false, identity)
		if next == nil {
			t.Fatalf("expected selected user on %s", nextDay)
		}
		round = append(round, next.ID)
	}
	expected := map[uint]bool{1: true, 2: true, 3: true}
	if len(round) != 3 {
		t.Fatalf("expected 3 picks in reset round, got %v", round)
	}
	for _, id := range round {
		if !expected[id] {
			t.Fatalf("unexpected user %d in reset round %v", id, round)
		}
		delete(expected, id)
	}
	if len(expected) != 0 {
		t.Fatalf("expected every eligible user once in reset round, missing %v", expected)
	}
}

func TestApplySjaarschTransitionFiltersStaleAndIneligibleQueueEntries(t *testing.T) {
	eligible := transitionUsers(1, 2, 3)

	// Current member disappeared; same-day recovery takes the next valid queued member.
	state := &store.SjaarschState{
		Day:           "2026-12-20",
		CurrentUserID: 99,
		RemainingIDs:  "[2,99,3,2]",
	}
	user, changed := applySjaarschTransition(state, "2026-12-20", eligible, false, couldNotShuffle())
	if user == nil || user.ID != 2 || !changed {
		t.Fatalf("expected queued user 2 after stale current, got user=%v changed=%v", user, changed)
	}
	if state.CurrentUserID != 2 || state.RemainingIDs != "[3]" {
		t.Fatalf("unexpected recovered state %+v", state)
	}

	// Next day removes deleted users and the previously selected member from the queue.
	eligible = transitionUsers(1, 3)
	user, changed = applySjaarschTransition(state, "2026-12-21", eligible, false, couldNotShuffle())
	if user == nil || user.ID != 3 || !changed {
		t.Fatalf("expected queued user 3, got user=%v changed=%v", user, changed)
	}
	if state.CurrentUserID != 3 || state.RemainingIDs != "[]" {
		t.Fatalf("unexpected state after filtering queue %+v", state)
	}

	// Corrupt queue data falls back to a fresh shuffle.
	state = &store.SjaarschState{
		Day:           "2026-12-20",
		CurrentUserID: 1,
		RemainingIDs:  "not-json",
	}
	user, _ = applySjaarschTransition(state, "2026-12-21", transitionUsers(1, 2), false, couldNotShuffle())
	if user == nil || user.ID != 2 {
		t.Fatalf("expected fresh shuffle avoiding consecutive 1, got %v", user)
	}
}

func TestApplySjaarschTransitionHandlesEmptyAndSingleEligiblePools(t *testing.T) {
	state := &store.SjaarschState{Day: "2026-12-19", CurrentUserID: 1, RemainingIDs: "[2]"}
	user, changed := applySjaarschTransition(state, "2026-12-20", nil, false, couldNotShuffle())
	if user != nil || !changed {
		t.Fatalf("expected no user for empty pool, got user=%v changed=%v", user, changed)
	}
	if state.Day != "2026-12-20" || state.CurrentUserID != 0 || state.RemainingIDs != "[]" {
		t.Fatalf("expected cleared state, got %+v", state)
	}

	state = &store.SjaarschState{RemainingIDs: "[]"}
	single := transitionUsers(7)
	for _, day := range []string{"2026-12-20", "2026-12-21", "2026-12-22"} {
		user, _ := applySjaarschTransition(state, day, single, false, rotateRightShuffle)
		if user == nil || user.ID != 7 {
			t.Fatalf("expected single user 7 on %s, got %v", day, user)
		}
	}
	if state.CurrentUserID != 7 || state.RemainingIDs != "[]" {
		t.Fatalf("unexpected single-user state %+v", state)
	}
}

func TestSjaarschAcademicYearRange(t *testing.T) {
	cases := []struct {
		name      string
		day       time.Time
		wantStart string
		wantEnd   string
	}{
		{"december", time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC), "2026-09-01", "2027-09-01"},
		{"february", time.Date(2027, 2, 1, 0, 0, 0, 0, time.UTC), "2026-09-01", "2027-09-01"},
		{"september first", time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC), "2026-09-01", "2027-09-01"},
		{"end of august", time.Date(2026, 8, 31, 23, 59, 0, 0, time.UTC), "2025-09-01", "2026-09-01"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			start, end := sjaarschAcademicYearRange(tc.day)
			if start.Format("2006-01-02") != tc.wantStart || end.Format("2006-01-02") != tc.wantEnd {
				t.Fatalf("expected %s..%s, got %s..%s", tc.wantStart, tc.wantEnd, start.Format("2006-01-02"), end.Format("2006-01-02"))
			}
			if start.Location() != tc.day.Location() {
				t.Fatalf("expected academic year range to preserve location")
			}
		})
	}
}

func TestIsEligibleSjaarschUser(t *testing.T) {
	day := time.Date(2027, 2, 1, 12, 0, 0, 0, time.UTC)
	base := store.User{
		ID:        1,
		UserType:  "lid",
		StartDate: time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC),
	}

	cases := []struct {
		name string
		edit func(*store.User)
		want bool
	}{
		{"current first-year lid", func(user *store.User) {}, true},
		{"start on academic year boundary", func(user *store.User) {
			user.StartDate = time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)
		}, true},
		{"started before academic year", func(user *store.User) {
			user.StartDate = time.Date(2026, 8, 31, 23, 59, 0, 0, time.UTC)
		}, false},
		{"started next academic year", func(user *store.User) {
			user.StartDate = time.Date(2027, 9, 1, 0, 0, 0, 0, time.UTC)
		}, false},
		{"admin", func(user *store.User) { user.UserType = "admin" }, false},
		{"oud lid", func(user *store.User) { user.UserType = "oud_lid" }, false},
		{"ended before today", func(user *store.User) {
			user.EndDate = time.Date(2027, 1, 31, 0, 0, 0, 0, time.UTC)
		}, false},
		{"ends today", func(user *store.User) {
			user.EndDate = time.Date(2027, 2, 1, 0, 0, 0, 0, time.UTC)
		}, false},
		{"ends tomorrow", func(user *store.User) {
			user.EndDate = time.Date(2027, 2, 2, 0, 0, 0, 0, time.UTC)
		}, true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			user := base
			tc.edit(&user)
			if got := isEligibleSjaarschUser(user, day); got != tc.want {
				t.Fatalf("expected %v, got %v", tc.want, got)
			}
		})
	}
}

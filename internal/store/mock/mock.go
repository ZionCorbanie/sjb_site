package mock

import (
	"sjb_site/internal/store"

	"github.com/stretchr/testify/mock"
)

type UserStoreMock struct {
	mock.Mock
}

func (m *UserStoreMock) CreateUser(email string, password string) error {
	args := m.Called(email, password)

	return args.Error(0)
}

func (m *UserStoreMock) GetUser(username string) (*store.User, error) {
	args := m.Called(username)
	return args.Get(0).(*store.User), args.Error(1)
}

func (m *UserStoreMock) GetUserById(userId string) (*store.User, error) {
	args := m.Called(userId)
	user, _ := args.Get(0).(*store.User)
	return user, args.Error(1)
}

func (m *UserStoreMock) SearchUsers(search string) (*[]store.User, error) {
	args := m.Called(search)
	users, _ := args.Get(0).(*[]store.User)
	return users, args.Error(1)
}

func (m *UserStoreMock) SearchDirectory(search string) (*[]store.DirectoryEntry, error) {
	args := m.Called(search)
	entries, _ := args.Get(0).(*[]store.DirectoryEntry)
	return entries, args.Error(1)
}

func (m *UserStoreMock) GetUsersByJaarlaag(index int) (*store.UserCohort, error) {
	args := m.Called(index)
	cohort, _ := args.Get(0).(*store.UserCohort)
	return cohort, args.Error(1)
}

func (m *UserStoreMock) PatchUser(user store.User) error {
	args := m.Called(user)
	return args.Error(0)
}

func (m *UserStoreMock) DeleteUser(userId string) error {
	args := m.Called(userId)
	return args.Error(0)
}

type SessionStoreMock struct {
	mock.Mock
}

func (m *SessionStoreMock) CreateSession(session *store.Session) (*store.Session, error) {
	args := m.Called(session)
	return args.Get(0).(*store.Session), args.Error(1)
}

func (m *SessionStoreMock) GetUserFromSession(sessionID string, userID string) (*store.User, error) {
	args := m.Called(sessionID, userID)
	return args.Get(0).(*store.User), args.Error(1)
}

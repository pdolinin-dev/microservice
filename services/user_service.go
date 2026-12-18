package services

import (
	"cmp"
	"errors"
	"slices"
	"strings"
	"sync"

	"highload-service/models"
)

var (
	ErrUserNotFound = errors.New("user not found")
	ErrEmailExists  = errors.New("email already exists")
)

type UserService struct {
	mu       sync.RWMutex
	users    map[int]models.User
	emailIDs map[string]int
	lastID   int
}

func NewUserService() *UserService {
	return &UserService{
		users:    make(map[int]models.User),
		emailIDs: make(map[string]int),
	}
}

func (s *UserService) List() []models.User {
	s.mu.RLock()
	users := make([]models.User, 0, len(s.users))
	for _, user := range s.users {
		users = append(users, user)
	}
	s.mu.RUnlock()

	slices.SortFunc(users, func(a, b models.User) int {
		return cmp.Compare(a.ID, b.ID)
	})
	return users
}

func (s *UserService) Get(id int) (models.User, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	user, ok := s.users[id]
	if !ok {
		return models.User{}, ErrUserNotFound
	}
	return user, nil
}

func (s *UserService) Create(input models.UserInput) (models.User, error) {
	input, err := input.Validated()
	if err != nil {
		return models.User{}, err
	}
	emailKey := strings.ToLower(input.Email)

	s.mu.Lock()
	defer s.mu.Unlock()

	if _, exists := s.emailIDs[emailKey]; exists {
		return models.User{}, ErrEmailExists
	}
	s.lastID++
	user := models.User{ID: s.lastID, Name: input.Name, Email: input.Email}
	s.users[user.ID] = user
	s.emailIDs[emailKey] = user.ID
	return user, nil
}

func (s *UserService) Update(id int, input models.UserInput) (models.User, error) {
	input, err := input.Validated()
	if err != nil {
		return models.User{}, err
	}
	emailKey := strings.ToLower(input.Email)

	s.mu.Lock()
	defer s.mu.Unlock()

	user, exists := s.users[id]
	if !exists {
		return models.User{}, ErrUserNotFound
	}
	if owner, exists := s.emailIDs[emailKey]; exists && owner != id {
		return models.User{}, ErrEmailExists
	}

	delete(s.emailIDs, strings.ToLower(user.Email))
	user.Name = input.Name
	user.Email = input.Email
	s.users[id] = user
	s.emailIDs[emailKey] = id
	return user, nil
}

func (s *UserService) Delete(id int) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	user, exists := s.users[id]
	if !exists {
		return ErrUserNotFound
	}

	delete(s.emailIDs, strings.ToLower(user.Email))
	delete(s.users, id)
	return nil
}

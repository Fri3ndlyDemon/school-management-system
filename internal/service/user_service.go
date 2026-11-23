package service

import (
	"database/sql"
	"errors"
	"log"
	"net/mail"
	"strings"

	"school-management-system/internal/models"
	"school-management-system/internal/repository"

	"golang.org/x/crypto/bcrypt"
)

const minPasswordLen = 8

var ErrInvalidCredentials = errors.New("invalid credentials")

type UserService struct {
	userRepo *repository.UserRepository
}

func NewUserService(userRepo *repository.UserRepository) *UserService {
	return &UserService{userRepo: userRepo}
}

func validRole(role string) bool {
	return role == "student" || role == "teacher" || role == "admin"
}

// OnboardUser validates the input, hashes the password and creates the account.
func (s *UserService) OnboardUser(name, email, plainPassword, role string) error {
	name = strings.TrimSpace(name)
	email = strings.ToLower(strings.TrimSpace(email))

	if name == "" {
		return userErr("Name is required.")
	}
	if addr, err := mail.ParseAddress(email); err != nil || addr.Address != email {
		return userErr("Enter a valid email address.")
	}
	if len(plainPassword) < minPasswordLen {
		return userErr("Password must be at least %d characters.", minPasswordLen)
	}
	if !validRole(role) {
		return userErr("Choose a valid role.")
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(plainPassword), bcrypt.DefaultCost)
	if err != nil {
		return err
	}

	user := &models.User{Name: name, Email: email, Role: role}
	if err := s.userRepo.CreateUser(user, string(hash)); err != nil {
		if isUniqueViolation(err) {
			return userErr("A user with that email already exists.")
		}
		return err
	}
	return nil
}

func (s *UserService) Authenticate(email, password string) (*models.User, error) {
	u, err := s.userRepo.GetByEmail(strings.ToLower(strings.TrimSpace(email)))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrInvalidCredentials
	}
	if err != nil {
		return nil, err
	}
	if bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(password)) != nil {
		return nil, ErrInvalidCredentials
	}
	return u, nil
}

func (s *UserService) ChangePassword(userID int, current, next, confirm string) error {
	if next != confirm {
		return userErr("New password and confirmation do not match.")
	}
	if len(next) < minPasswordLen {
		return userErr("New password must be at least %d characters.", minPasswordLen)
	}
	u, err := s.userRepo.GetByID(userID)
	if err != nil {
		return err
	}
	if bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(current)) != nil {
		return userErr("Current password is incorrect.")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(next), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	return s.userRepo.UpdatePassword(userID, string(hash))
}

// EnsureAdmin creates the first admin from configuration when no admin exists yet.
func (s *UserService) EnsureAdmin(name, email, password string) error {
	n, err := s.userRepo.CountByRole("admin")
	if err != nil {
		return err
	}
	if n > 0 {
		return nil
	}
	if name == "" {
		name = "Administrator"
	}
	if err := s.OnboardUser(name, email, password, "admin"); err != nil {
		return err
	}
	log.Printf("Created initial admin account for %s", email)
	return nil
}

func (s *UserService) ListUsers() ([]models.UserLite, error) { return s.userRepo.List() }

func (s *UserService) ListByRole(role string) ([]models.UserLite, error) {
	return s.userRepo.ListByRole(role)
}

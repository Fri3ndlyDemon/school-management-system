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

var (
	ErrInvalidCredentials = errors.New("invalid credentials")
	ErrAccountDisabled    = errors.New("account disabled")
)

type SessionStatus struct {
	Active     bool
	MustChange bool
}

type UserService struct {
	userRepo *repository.UserRepository
}

func NewUserService(userRepo *repository.UserRepository) *UserService {
	return &UserService{userRepo: userRepo}
}

func validRole(role string) bool {
	return role == "student" || role == "teacher" || role == "admin"
}

func normalizeEmail(email string) (string, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	if addr, err := mail.ParseAddress(email); err != nil || addr.Address != email {
		return "", userErr("Enter a valid email address.")
	}
	return email, nil
}

func (s *UserService) createUser(name, email, plainPassword, role string, mustChange bool) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return userErr("Name is required.")
	}
	email, err := normalizeEmail(email)
	if err != nil {
		return err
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
	if err := s.userRepo.CreateUser(user, string(hash), mustChange); err != nil {
		if isUniqueViolation(err) {
			return userErr("A user with that email already exists.")
		}
		return err
	}
	return nil
}

// OnboardUser creates an account with a temporary password the person must change at first login.
func (s *UserService) OnboardUser(name, email, plainPassword, role string) error {
	return s.createUser(name, email, plainPassword, role, true)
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
	if !u.IsActive {
		return nil, ErrAccountDisabled
	}
	return u, nil
}

// SessionStatus tells the auth middleware whether this user may still use the app.
func (s *UserService) SessionStatus(userID int) (SessionStatus, error) {
	active, must, err := s.userRepo.SessionStatus(userID)
	return SessionStatus{Active: active, MustChange: must}, err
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
	if current == next {
		return userErr("Choose a password different from the current one.")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(next), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	return s.userRepo.SetPassword(userID, string(hash), false)
}

// ResetPassword lets an admin set a temporary password; the user must change it at the next login.
func (s *UserService) ResetPassword(userID int, temp string) error {
	if len(temp) < minPasswordLen {
		return userErr("The temporary password must be at least %d characters.", minPasswordLen)
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(temp), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	if err := s.userRepo.SetPassword(userID, string(hash), true); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return userErr("User not found.")
		}
		return err
	}
	return nil
}

func (s *UserService) UpdateUser(id int, name, email string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return userErr("Name is required.")
	}
	email, err := normalizeEmail(email)
	if err != nil {
		return err
	}
	if err := s.userRepo.UpdateProfile(id, name, email); err != nil {
		if isUniqueViolation(err) {
			return userErr("Another user already has that email.")
		}
		if errors.Is(err, sql.ErrNoRows) {
			return userErr("User not found.")
		}
		return err
	}
	return nil
}

// SetActive deactivates or reactivates an account. Deactivated users are logged out on their next request.
func (s *UserService) SetActive(actorID, targetID int, active bool) error {
	if !active {
		if actorID == targetID {
			return userErr("You can't deactivate your own account.")
		}
		target, err := s.userRepo.GetByID(targetID)
		if errors.Is(err, sql.ErrNoRows) {
			return userErr("User not found.")
		}
		if err != nil {
			return err
		}
		if target.Role == "admin" && target.IsActive {
			n, err := s.userRepo.CountActiveAdmins()
			if err != nil {
				return err
			}
			if n <= 1 {
				return userErr("At least one active admin is required.")
			}
		}
	}
	if err := s.userRepo.SetActive(targetID, active); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return userErr("User not found.")
		}
		return err
	}
	return nil
}

// EnsureAdmin creates the first admin from configuration when no admin exists yet.
func (s *UserService) EnsureAdmin(name, email, password string) error {
	n, err := s.userRepo.CountByRole("admin")
	if err != nil {
		return err
	}
	if n > 0 {
		log.Println("An admin account already exists: skipping initial admin creation")
		return nil
	}
	if name == "" {
		name = "Administrator"
	}
	if err := s.createUser(name, email, password, "admin", false); err != nil {
		return err
	}
	log.Printf("Created initial admin account for %s", email)
	return nil
}

func (s *UserService) ListUsers() ([]models.UserLite, error) { return s.userRepo.List() }

func (s *UserService) ListByRole(role string) ([]models.UserLite, error) {
	return s.userRepo.ListByRole(role)
}

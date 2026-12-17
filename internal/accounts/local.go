package accounts

import (
	"context"
	"errors"
	"strings"

	appkitauth "github.com/containeroo/appkit/auth"
	"github.com/containeroo/appkit/auth/local"
)

const (
	// minPasswordLength is the minimum local administrator password length.
	minPasswordLength = 12
	// maxPasswordLength is bcrypt's maximum byte length.
	maxPasswordLength = 72
	// maxUsernameLength bounds a local username.
	maxUsernameLength = 64
)

// validLocalPassword enforces the local credential policy before bcrypt hashing.
func validLocalPassword(password string) bool {
	return len(password) >= minPasswordLength &&
		len(password) <= maxPasswordLength &&
		strings.TrimSpace(password) != ""
}

// CanChangeLocalPassword allows password management for locally authenticated users while password sign-in is enabled.
func (s *Service) CanChangeLocalPassword(user User) bool {
	return s.localLogin && user.Local
}

// ChangeLocalPassword verifies the current password and revokes the user's local sessions.
func (s *Service) ChangeLocalPassword(ctx context.Context, user User, oldPassword, newPassword string) error {
	if !s.CanChangeLocalPassword(user) {
		return appkitauth.ErrForbidden
	}
	if !validLocalPassword(newPassword) {
		return ErrInvalidLocalInput
	}

	hash, err := s.repository.LookupCredential(ctx, user.Name)
	if errors.Is(err, ErrNotFound) {
		return appkitauth.ErrInvalidCredentials
	}

	if err != nil {
		return err
	}

	if err := local.VerifyPassword(hash, oldPassword); err != nil {
		return appkitauth.ErrInvalidCredentials
	}

	newHash, err := local.HashPassword(newPassword)
	if err != nil {
		return err
	}

	err = s.repository.ChangePassword(ctx, user.Name, hash, newHash)
	if errors.Is(err, ErrNotFound) {
		return appkitauth.ErrInvalidCredentials
	}

	return err
}

// LocalUsers returns the directory for an authenticated administrator.
func (s *Service) LocalUsers(ctx context.Context, actor User) ([]LocalUser, error) {
	if actor.Name == "" {
		return nil, appkitauth.ErrForbidden
	}

	return s.repository.LocalUsers(ctx)
}

// CreateLocalUser validates and hashes the new administrator's initial password.
func (s *Service) CreateLocalUser(ctx context.Context, actor User, name, password string) error {
	if actor.Name == "" || !s.localLogin {
		return appkitauth.ErrForbidden
	}

	name = strings.TrimSpace(name)
	if !validLocalCredentials(name, password) {
		return ErrInvalidLocalInput
	}

	hash, err := local.HashPassword(password)
	if err != nil {
		return err
	}

	return accountOperationError(s.repository.CreateLocalUser(ctx, name, hash))
}

// SetLocalAccess enables or disables another local administrator.
func (s *Service) SetLocalAccess(ctx context.Context, actor User, name string, enabled bool) error {
	if actor.Name == "" {
		return appkitauth.ErrForbidden
	}

	return accountOperationError(s.repository.SetLocalAccess(ctx, actor.Name, name, enabled))
}

// validLocalCredentials checks the username and password policy for new accounts.
func validLocalCredentials(name, password string) bool {
	return ValidUsername(name) && validLocalPassword(password)
}

// ValidUsername bounds an account name and excludes control characters.
func ValidUsername(name string) bool {
	return strings.TrimSpace(name) != "" && // Ensure the name isn't empty or only whitespace.
		len(name) <= maxUsernameLength && // Enforce the maximum allowed byte length.
		!strings.ContainsAny(name, "\x00\r\n\t") // Reject null bytes, newlines, and tabs.
}

// ValidateCredentials applies the local administrator credential limits.
func ValidateCredentials(name, password string) error {
	if !validLocalCredentials(name, password) {
		return ErrInvalidLocalInput
	}

	return nil
}

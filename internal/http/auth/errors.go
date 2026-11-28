package auth

import (
	"errors"

	"github.com/gi8lino/warden-webui/internal/sqlite"
)

var (
	// ErrIdentityLinked indicates a requested identity belongs to another administrator.
	ErrIdentityLinked = errors.New("identity already linked or account unavailable")
	// ErrUsernameTaken indicates a local username cannot be registered again.
	ErrUsernameTaken = errors.New("username already registered")
	// ErrAccountUnavailable indicates the target administrator cannot be modified.
	ErrAccountUnavailable = errors.New("administrator account unavailable")
)

// accountOperationError translates persistence-specific conflicts at the auth boundary.
func accountOperationError(err error) error {
	switch {
	case errors.Is(err, sqlite.ErrIdentityLinked):
		return ErrIdentityLinked
	case errors.Is(err, sqlite.ErrUsernameTaken):
		return ErrUsernameTaken
	case errors.Is(err, sqlite.ErrNotFound):
		return ErrAccountUnavailable
	default:
		return err
	}
}

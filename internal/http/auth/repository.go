package auth

import (
	"context"
	"time"

	"github.com/gi8lino/warden-webui/internal/accounts"
)

// Repository supplies persistence for browser authentication and account-service wiring.
type Repository interface {
	accounts.Repository
	// SetupRequired reports whether the founder account exists.
	SetupRequired(context.Context) (bool, error)
	// CreateInitialAdministrator atomically creates the first account and password hash.
	CreateInitialAdministrator(context.Context, string, string) error
	// CreateLocalSession persists a local session only if the verified credential remains current.
	CreateLocalSession(context.Context, string, string, string, time.Time) error
	// CreateSession persists an opaque external session hash with its identity and expiry.
	CreateSession(context.Context, string, accounts.User, time.Time) error
	// LookupSession resolves an unexpired session for an enabled account.
	LookupSession(context.Context, string) (accounts.User, error)
	// RevokeSession invalidates a stored session hash.
	RevokeSession(context.Context, string) error
}

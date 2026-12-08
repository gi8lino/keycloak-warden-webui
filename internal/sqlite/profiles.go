package sqlite

import (
	"context"
	"database/sql"
	"errors"

	"github.com/gi8lino/warden-webui/internal/accounts"
)

// AccountProfile reads the current presentation fields of an enabled account.
func (s *Store) AccountProfile(ctx context.Context, username string) (accounts.Profile, error) {
	var profile accounts.Profile
	err := s.db.QueryRowContext(ctx, `
SELECT email, display_name, display_name_override
FROM local_users WHERE username = ? AND enabled
`, username).Scan(&profile.Email, &profile.DisplayName, &profile.DisplayNameOverride)
	if errors.Is(err, sql.ErrNoRows) {
		return accounts.Profile{}, accounts.ErrNotFound
	}
	return profile, err
}

// SyncExternalProfile updates changed provider fields without overwriting the user's override.
func (s *Store) SyncExternalProfile(ctx context.Context, link accounts.IdentityLink, email, name string) error {
	// Avoid taking a SQLite write lock when the provider attributes are unchanged.
	profile, err := s.AccountProfile(ctx, link.Username)
	if err != nil {
		return err
	}
	if (email == "" || email == profile.Email) && (name == "" || name == profile.DisplayName) {
		return nil
	}
	_, err = s.db.ExecContext(ctx, `
UPDATE local_users
SET email = COALESCE(NULLIF(?4, ''), email),
    display_name = COALESCE(NULLIF(?5, ''), display_name)
WHERE username = ?1 AND enabled
  AND EXISTS (SELECT 1 FROM identity_links i WHERE i.username = local_users.username AND i.issuer = ?2 AND i.subject = ?3)
  AND ((?4 <> '' AND email <> ?4) OR (?5 <> '' AND display_name <> ?5))
`, link.Username, link.Issuer, link.Subject, email, name)
	return err
}

// SaveDisplayNameOverride changes only the account's optional presentation preference.
func (s *Store) SaveDisplayNameOverride(ctx context.Context, username, name string) error {
	result, err := s.db.ExecContext(ctx, `
UPDATE local_users SET display_name_override = ? WHERE username = ? AND enabled
`, name, username)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err == nil && count == 0 {
		return accounts.ErrNotFound
	}
	return err
}

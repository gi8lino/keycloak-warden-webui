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
FROM local_users
WHERE username = ? AND enabled
`, username).Scan(&profile.Email, &profile.DisplayName, &profile.DisplayNameOverride)
	if errors.Is(err, sql.ErrNoRows) {
		return accounts.Profile{}, accounts.ErrNotFound
	}
	return profile, err
}

// SyncExternalProfile updates changed provider fields without overwriting the user's override.
func (s *Store) SyncExternalProfile(ctx context.Context, link accounts.IdentityLink, email, name string) error {
	// Check the mapping and apply changed fields in the same transaction, including no-op updates.
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}

	defer tx.Rollback() // nolint:errcheck

	var profile accounts.Profile
	err = tx.QueryRowContext(ctx, `
SELECT u.email, u.display_name
FROM local_users u JOIN identity_links i USING (username)
WHERE u.username = ?
    AND u.enabled
    AND i.issuer = ?
    AND i.subject = ?
`, link.Username, link.Issuer, link.Subject).Scan(&profile.Email, &profile.DisplayName)
	if errors.Is(err, sql.ErrNoRows) {
		return accounts.ErrNotFound
	}

	if err != nil {
		return err
	}

	if profileUnchanged(profile, email, name) {
		return nil
	}

	if _, err := tx.ExecContext(ctx, `
UPDATE local_users
SET email = COALESCE(NULLIF(?, ''), email),
    display_name = COALESCE(NULLIF(?, ''), display_name)
WHERE username = ?
`, email, name, link.Username); err != nil {
		return err
	}

	return tx.Commit()
}

// profileUnchanged reports whether nonblank provider attributes already match the stored profile.
func profileUnchanged(profile accounts.Profile, email, name string) bool {
	return (email == "" || email == profile.Email) && (name == "" || name == profile.DisplayName)
}

// SaveDisplayNameOverride changes only the account's optional presentation preference.
func (s *Store) SaveDisplayNameOverride(ctx context.Context, username, name string) error {
	result, err := s.db.ExecContext(ctx, `
UPDATE local_users
SET display_name_override = ?
WHERE username = ?
    AND enabled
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

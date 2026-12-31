package sqlite

import (
	"context"
	"database/sql"

	"github.com/gi8lino/warden-webui/internal/accounts"
)

// LocalUsers lists accounts without exposing credential material.
func (s *Store) LocalUsers(ctx context.Context) ([]accounts.LocalUser, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT
    u.username,
    u.email,
    u.display_name,
    u.display_name_override,
    u.enabled,
    u.id = 1,
    c.username IS NOT NULL,
    EXISTS (
        SELECT 1
        FROM identity_links i
        WHERE i.username = u.username
    )
FROM local_users u
LEFT JOIN local_credentials c USING (username)
ORDER BY username
`)
	if err != nil {
		return nil, err
	}

	defer rows.Close() // nolint:errcheck

	var users []accounts.LocalUser
	for rows.Next() {
		var u accounts.LocalUser

		if err := rows.Scan(&u.Username, &u.Profile.Email, &u.Profile.DisplayName, &u.Profile.DisplayNameOverride, &u.Enabled, &u.Founder, &u.HasLocalCredentials, &u.HasExternalIdentity); err != nil {
			return nil, err
		}

		users = append(users, u)
	}

	return users, rows.Err()
}

// CreateLocalUser persists an additional administrator after initial setup.
func (s *Store) CreateLocalUser(ctx context.Context, name, hash string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}

	defer tx.Rollback() // nolint:errcheck

	result, err := tx.ExecContext(ctx, `
INSERT INTO local_users (username)
SELECT ?
WHERE EXISTS (
    SELECT 1
    FROM local_users
    WHERE id = 1
)
ON CONFLICT (username) DO NOTHING
`, name)
	if err != nil {
		return err
	}

	count, err := result.RowsAffected()
	if err != nil {
		return err
	}

	if count == 0 {
		return accounts.ErrUsernameTaken
	}

	if _, err := tx.ExecContext(ctx, `
INSERT INTO local_credentials (username, password_hash)
VALUES (?, ?)
`, name, hash); err != nil {
		return err
	}

	return tx.Commit()
}

// SetLocalAccess updates an additional account and invalidates its sessions when disabled.
func (s *Store) SetLocalAccess(ctx context.Context, actor, name string, enabled bool) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}

	defer tx.Rollback() // nolint:errcheck

	result, err := tx.ExecContext(ctx, `
UPDATE local_users
SET enabled = ?
WHERE username = ?
    AND id <> 1
    AND username <> ?
`, enabled, name, actor)
	if err != nil {
		return err
	}

	count, err := result.RowsAffected()
	if err != nil {
		return err
	}

	if count == 0 {
		return accounts.ErrNotFound
	}

	if !enabled {
		if _, err := tx.ExecContext(ctx, `
DELETE FROM sessions
WHERE username = ?
`, name); err != nil {
			return err
		}
	}

	return tx.Commit()
}

// revokeUserSessions removes sessions for one local identity in the credential transaction.
func revokeUserSessions(ctx context.Context, tx *sql.Tx, name string) error {
	_, err := tx.ExecContext(ctx, `
DELETE FROM sessions
WHERE is_local = 1
    AND username = ?
`, name)

	return err
}

package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/gi8lino/warden-webui/internal/accounts"
)

// CreateLocalSession atomically persists a local session only for the verified, current credential.
func (s *Store) CreateLocalSession(ctx context.Context, hash, username, credentialHash string, expires time.Time) error {
	if err := s.pruneExpiredSessions(ctx); err != nil {
		return err
	}

	// The conditional write serializes with password rotation: either the session
	// is created first and revoked by rotation, or the stale hash cannot insert it.
	result, err := s.db.ExecContext(ctx, `
INSERT INTO sessions (token_hash, username, is_local, expires_at)
SELECT ?, u.username, 1, ?
FROM local_users u
JOIN local_credentials c USING (username)
WHERE u.username = ? AND u.enabled = 1 AND c.password_hash = ?
`, hash, expires.UnixNano(), username, credentialHash)
	if err != nil {
		return err
	}

	return requireSessionCreated(result)
}

// CreateSession stores only Appkit's purpose-separated token hash for an external identity.
func (s *Store) CreateSession(ctx context.Context, hash string, user accounts.User, expires time.Time) error {
	if user.Local {
		return accounts.ErrNotFound
	}

	if err := s.pruneExpiredSessions(ctx); err != nil {
		return err
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}

	defer tx.Rollback() // nolint:errcheck

	result, err := tx.ExecContext(ctx, `
INSERT INTO sessions (token_hash, username, is_local, expires_at)
SELECT ?, username, 0, ?
FROM identity_links
JOIN local_users USING (username)
WHERE username = ? AND issuer = ? AND subject = ? AND enabled = 1
`, hash, expires.UnixNano(), user.Name, user.Issuer, user.Subject)
	if err != nil {
		return err
	}

	if err := requireSessionCreated(result); err != nil {
		return err
	}

	if _, err := tx.ExecContext(ctx, `
INSERT INTO session_links (token_hash, issuer, subject)
VALUES (?, ?, ?)
`, hash, user.Issuer, user.Subject); err != nil {
		return err
	}

	return tx.Commit()
}

// requireSessionCreated reports when the verified identity no longer qualifies for a session.
func requireSessionCreated(result sql.Result) error {
	created, err := result.RowsAffected()
	if err != nil {
		return err
	}

	if created == 0 {
		return accounts.ErrNotFound
	}

	return nil
}

// LookupSession resolves an unexpired session; local users must still exist.
func (s *Store) LookupSession(ctx context.Context, hash string) (accounts.User, error) {
	var user accounts.User
	var local int
	err := s.db.QueryRowContext(ctx, `
SELECT
    s.username,
    s.is_local,
    COALESCE(l.issuer, ''),
    COALESCE(l.subject, '')
FROM sessions s
JOIN local_users u ON u.username = s.username
    AND u.enabled = 1
LEFT JOIN session_links l ON l.token_hash = s.token_hash
LEFT JOIN identity_links i ON i.issuer = l.issuer
    AND i.subject = l.subject
    AND i.username = s.username
WHERE s.token_hash = ?
    AND s.expires_at > ?
    AND (
        (
            s.is_local = 1
            AND EXISTS (
                SELECT 1
                FROM local_credentials c
                WHERE c.username = s.username
            )
        )
        OR (
            s.is_local = 0
            AND i.username IS NOT NULL
        )
    )
`, hash, time.Now().UnixNano()).Scan(&user.Name, &local, &user.Issuer, &user.Subject)
	if errors.Is(err, sql.ErrNoRows) {
		return accounts.User{}, accounts.ErrNotFound
	}

	if err != nil {
		return accounts.User{}, fmt.Errorf("lookup session: %w", err)
	}

	user.Local = local == 1

	return user, nil
}

// RevokeSession deletes the stored hash, making that bearer token invalid.
func (s *Store) RevokeSession(ctx context.Context, hash string) error {
	_, err := s.db.ExecContext(ctx, `
DELETE FROM sessions
WHERE token_hash = ?
`, hash)

	return err
}

// pruneExpiredSessions removes expired bearer tokens before issuing a new session.
func (s *Store) pruneExpiredSessions(ctx context.Context) error {
	if _, err := s.db.ExecContext(ctx, `
DELETE FROM sessions
WHERE expires_at <= ?
`, time.Now().UnixNano()); err != nil {
		return fmt.Errorf("prune expired sessions: %w", err)
	}

	return nil
}

package sqlite

import (
	"context"
	"database/sql"
	"errors"

	"github.com/gi8lino/warden-webui/internal/accounts"
)

// UnlinkIdentity atomically revokes the mapping, its sessions and automatic registration.
func (s *Store) UnlinkIdentity(ctx context.Context, link accounts.IdentityLink) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}

	defer tx.Rollback() // nolint:errcheck

	// Delete only sessions bound to this exact mapping before its cascade removes their links.
	if _, err := tx.ExecContext(ctx, `
DELETE FROM sessions
WHERE username = ? AND is_local = 0
    AND token_hash IN (SELECT token_hash FROM session_links WHERE issuer = ? AND subject = ?)
`, link.Username, link.Issuer, link.Subject); err != nil {
		return err
	}

	result, err := tx.ExecContext(ctx, `
DELETE FROM identity_links
WHERE issuer = ?
    AND subject = ?
    AND username = ?
`, link.Issuer, link.Subject, link.Username)
	if err != nil {
		return err
	}

	n, err := result.RowsAffected()
	if err != nil {
		return err
	}

	if n == 0 {
		return accounts.ErrNotFound
	}

	if _, err := tx.ExecContext(ctx, `
INSERT INTO revoked_identities (issuer, subject)
VALUES (?, ?)
ON CONFLICT DO NOTHING
`, link.Issuer, link.Subject); err != nil {
		return err
	}

	return tx.Commit()
}

// ResolveIdentity finds the enabled local administrator owning a verified identity.
func (s *Store) ResolveIdentity(ctx context.Context, issuer, subject string) (string, error) {
	var name string
	err := s.db.QueryRowContext(ctx, `
SELECT username
FROM identity_links
JOIN local_users USING (username)
WHERE issuer = ?
    AND subject = ?
    AND enabled = 1
`, issuer, subject).Scan(&name)
	if errors.Is(err, sql.ErrNoRows) {
		return "", accounts.ErrNotFound
	}

	return name, err
}

// IdentityLinks lists the explicit mappings displayed in the administration directory.
func (s *Store) IdentityLinks(ctx context.Context, issuer string) ([]accounts.IdentityLink, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT username, issuer, subject
FROM identity_links
WHERE issuer = ?
ORDER BY username, subject
`, issuer)
	if err != nil {
		return nil, err
	}

	defer rows.Close() // nolint:errcheck

	var links []accounts.IdentityLink
	for rows.Next() {
		var link accounts.IdentityLink

		if err := rows.Scan(&link.Username, &link.Issuer, &link.Subject); err != nil {
			return nil, err
		}

		links = append(links, link)
	}

	return links, rows.Err()
}

// PendingIdentities lists unresolved sign-ins scoped to a single provider.
func (s *Store) PendingIdentities(ctx context.Context, issuer string) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT subject
FROM pending_identities
WHERE issuer = ?
ORDER BY subject
`, issuer)
	if err != nil {
		return nil, err
	}

	defer rows.Close() // nolint:errcheck

	var subjects []string
	for rows.Next() {
		var subject string

		if err := rows.Scan(&subject); err != nil {
			return nil, err
		}

		subjects = append(subjects, subject)
	}

	return subjects, rows.Err()
}

// ApproveIdentity links a pending verified subject to an enabled account and consumes its request atomically.
func (s *Store) ApproveIdentity(ctx context.Context, link accounts.IdentityLink) error {
	result, err := s.db.ExecContext(ctx, `
INSERT INTO identity_links (issuer, subject, username)
SELECT p.issuer, p.subject, u.username
FROM pending_identities p
CROSS JOIN local_users u
WHERE p.issuer = ?
    AND p.subject = ?
    AND u.username = ?
    AND u.enabled = 1
`, link.Issuer, link.Subject, link.Username)
	if err != nil {
		return err
	}

	count, err := result.RowsAffected()
	if err == nil && count == 0 {
		return accounts.ErrNotFound
	}

	return err
}

// ResolveExternalAccount resolves an existing enabled account or atomically provisions
// a new passwordless account. Revoked identities require explicit approval again.
func (s *Store) ResolveExternalAccount(
	ctx context.Context,
	link accounts.IdentityLink,
	fallback string,
	registration bool,
) (string, error) {
	// Existing linked users take the read-only path on every proxy request.
	name, err := s.ResolveIdentity(ctx, link.Issuer, link.Subject)
	if err == nil {
		return name, nil
	}
	if !errors.Is(err, accounts.ErrNotFound) {
		return "", err
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}

	defer tx.Rollback() // nolint:errcheck

	name, found, err := resolveLinkedAccount(ctx, tx, link)
	if err != nil || found {
		return name, err
	}

	name, err = registerOrQueueIdentity(ctx, tx, link, fallback, registration)
	if err != nil {
		return "", err
	}

	if err := tx.Commit(); err != nil {
		return "", err
	}

	// A successfully queued approval request has no account yet, but must be committed.
	if name == "" {
		return "", accounts.ErrNotFound
	}

	return name, nil
}

// provisionExternalAccount tries the preferred name, falling back without adopting an existing account.
func provisionExternalAccount(ctx context.Context, tx *sql.Tx, link accounts.IdentityLink, fallback string) (string, error) {
	err := insertExternalAccount(ctx, tx, link)
	if !errors.Is(err, accounts.ErrUsernameTaken) || link.Username == fallback {
		return link.Username, err
	}

	link.Username = fallback

	if err := insertExternalAccount(ctx, tx, link); err != nil {
		return "", err
	}

	return fallback, nil
}

// ApproveExternalAccount creates a passwordless account for a previously verified pending subject.
func (s *Store) ApproveExternalAccount(ctx context.Context, link accounts.IdentityLink) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}

	defer tx.Rollback() // nolint:errcheck

	var pending bool

	if err := tx.QueryRowContext(ctx, `
SELECT EXISTS (SELECT 1 FROM pending_identities WHERE issuer = ? AND subject = ?)
   AND EXISTS (SELECT 1 FROM local_users WHERE id = 1)
`, link.Issuer, link.Subject).Scan(&pending); err != nil {
		return err
	}

	if !pending {
		return accounts.ErrNotFound
	}

	if err := insertExternalAccount(ctx, tx, link); err != nil {
		return err
	}

	return tx.Commit()
}

// insertExternalAccount creates the account and mapping in the caller's transaction.
func insertExternalAccount(ctx context.Context, tx *sql.Tx, link accounts.IdentityLink) error {
	result, err := tx.ExecContext(ctx, `
INSERT INTO local_users (username)
VALUES (?)
ON CONFLICT (username) DO NOTHING
`, link.Username)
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

	_, err = tx.ExecContext(ctx, `
INSERT INTO identity_links (issuer, subject, username)
VALUES (?, ?, ?)
`, link.Issuer, link.Subject, link.Username)

	return err
}

// resolveLinkedAccount rechecks ownership under the write transaction, including disabled accounts.
func resolveLinkedAccount(ctx context.Context, tx *sql.Tx, link accounts.IdentityLink) (string, bool, error) {
	var name string
	var enabled bool
	err := tx.QueryRowContext(ctx, `
SELECT username, enabled
FROM identity_links JOIN local_users USING (username)
WHERE issuer = ? AND subject = ?
`, link.Issuer, link.Subject).Scan(&name, &enabled)
	if err == nil {
		if !enabled {
			return "", true, accounts.ErrNotFound
		}
		return name, true, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return "", false, err
	}

	return "", false, nil
}

// registerOrQueueIdentity provisions an eligible account or queues approval, returning an empty name for pending identities.
func registerOrQueueIdentity(ctx context.Context, tx *sql.Tx, link accounts.IdentityLink, fallback string, registration bool) (string, error) {
	eligible, err := registrationEligible(ctx, tx, link)
	if err != nil {
		return "", err
	}

	if registration && eligible {
		name, err := provisionExternalAccount(ctx, tx, link, fallback)
		if err == nil {
			return name, nil
		}
		if !errors.Is(err, accounts.ErrUsernameTaken) {
			return "", err
		}
	}

	if err := queuePendingIdentity(ctx, tx, link); err != nil {
		return "", err
	}

	return "", nil
}

// registrationEligible checks initialization and identity revocation in the current transaction.
func registrationEligible(ctx context.Context, tx *sql.Tx, link accounts.IdentityLink) (bool, error) {
	var eligible bool

	if err := tx.QueryRowContext(ctx, `
SELECT EXISTS (SELECT 1 FROM local_users WHERE id = 1)
   AND NOT EXISTS (SELECT 1 FROM revoked_identities WHERE issuer = ? AND subject = ?)
`, link.Issuer, link.Subject).Scan(&eligible); err != nil {
		return false, err
	}

	return eligible, nil
}

// queuePendingIdentity records a verified subject only after initial setup.
func queuePendingIdentity(ctx context.Context, tx *sql.Tx, link accounts.IdentityLink) error {
	if _, err := tx.ExecContext(ctx, `
INSERT INTO pending_identities (issuer, subject)
SELECT ?, ?
WHERE EXISTS (SELECT 1 FROM local_users WHERE id = 1)
ON CONFLICT DO NOTHING
`, link.Issuer, link.Subject); err != nil {
		return err
	}

	return nil
}

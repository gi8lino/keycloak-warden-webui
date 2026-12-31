package sqlite

import (
	"testing"
	"time"

	"github.com/gi8lino/warden-webui/internal/accounts"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestIdentityOwnership checks issuer isolation, uniqueness and revocation across relinking.
func TestIdentityOwnership(t *testing.T) {
	t.Parallel()

	store := testStore(t)
	link := accounts.IdentityLink{
		Issuer:   "https://identity.example",
		Subject:  "123",
		Username: "admin",
	}
	require.NoError(t, store.CreateInitialAdministrator(t.Context(), "admin", "hash"))
	linkTestIdentity(t, store, link)
	require.ErrorIs(t, store.ApproveIdentity(t.Context(), link), accounts.ErrNotFound)

	_, err := store.ResolveIdentity(t.Context(), "https://other.example", "123")

	require.ErrorIs(t, err, accounts.ErrNotFound)
	require.NoError(t, store.CreateSession(t.Context(), "token", accounts.User{
		Name:    "admin",
		Issuer:  link.Issuer,
		Subject: link.Subject,
	}, time.Now().Add(time.Hour)))
	require.NoError(t, store.CreateLocalSession(t.Context(), "local", "admin", "hash", time.Now().Add(time.Hour)))
	require.NoError(t, store.UnlinkIdentity(t.Context(), link))

	var count int
	require.NoError(t, store.db.QueryRowContext(t.Context(), `
SELECT COUNT(*)
FROM sessions
WHERE token_hash = ?
`, "token").Scan(&count))
	assert.Zero(t, count)
	_, err = store.LookupSession(t.Context(), "local")
	require.NoError(t, err)

	linkTestIdentity(t, store, link)

	_, err = store.LookupSession(t.Context(), "token")

	require.ErrorIs(t, err, accounts.ErrNotFound)
}

func TestResolveExternalAccount(t *testing.T) {
	t.Parallel()

	t.Run("provisions a passwordless account and reuses its stable identity", func(t *testing.T) {
		t.Parallel()

		store := testStore(t)
		require.NoError(t, store.CreateInitialAdministrator(t.Context(), "founder", "hash"))
		link := accounts.IdentityLink{
			Issuer:   "issuer",
			Subject:  "subject",
			Username: "alice",
		}
		name, err := store.ResolveExternalAccount(t.Context(), link, "fallback", true)
		require.NoError(t, err)
		assert.Equal(t, "alice", name)
		_, err = store.LookupCredential(t.Context(), name)
		require.ErrorIs(t, err, accounts.ErrNotFound)

		link.Username = "renamed"
		name, err = store.ResolveExternalAccount(t.Context(), link, "fallback", false)
		require.NoError(t, err)
		assert.Equal(t, "alice", name)
		users, err := store.LocalUsers(t.Context())
		require.NoError(t, err)
		require.Len(t, users, 2)
		assert.False(t, users[0].HasLocalCredentials)
		assert.True(t, users[1].HasLocalCredentials)
	})

	t.Run("does not adopt a local account with a matching name", func(t *testing.T) {
		t.Parallel()

		store := testStore(t)
		require.NoError(t, store.CreateInitialAdministrator(t.Context(), "admin", "hash"))
		link := accounts.IdentityLink{
			Issuer:   "issuer",
			Subject:  "subject",
			Username: "admin",
		}
		name, err := store.ResolveExternalAccount(t.Context(), link, "external-name", true)

		require.NoError(t, err)
		assert.Equal(t, "external-name", name)
		hash, err := store.LookupCredential(t.Context(), "admin")
		require.NoError(t, err)
		assert.Equal(t, "hash", hash)
	})

	t.Run("disabled identities cannot register a replacement", func(t *testing.T) {
		t.Parallel()

		store := testStore(t)
		require.NoError(t, store.CreateInitialAdministrator(t.Context(), "founder", "hash"))
		link := accounts.IdentityLink{
			Issuer:   "issuer",
			Subject:  "subject",
			Username: "alice",
		}
		_, err := store.ResolveExternalAccount(t.Context(), link, "fallback", true)
		require.NoError(t, err)
		require.NoError(t, store.SetLocalAccess(t.Context(), "founder", "alice", false))

		_, err = store.ResolveExternalAccount(t.Context(), link, "fallback", true)
		require.ErrorIs(t, err, accounts.ErrNotFound)
		pending, err := store.PendingIdentities(t.Context(), link.Issuer)
		require.NoError(t, err)
		assert.Empty(t, pending)
		users, err := store.LocalUsers(t.Context())
		require.NoError(t, err)
		require.Len(t, users, 2)
		assert.False(t, users[0].Enabled)
	})

	t.Run("unlink requires explicit approval even with registration enabled", func(t *testing.T) {
		t.Parallel()

		store := testStore(t)
		require.NoError(t, store.CreateInitialAdministrator(t.Context(), "founder", "hash"))
		link := accounts.IdentityLink{
			Issuer:   "issuer",
			Subject:  "subject",
			Username: "alice",
		}
		_, err := store.ResolveExternalAccount(t.Context(), link, "fallback", true)
		require.NoError(t, err)
		require.NoError(t, store.UnlinkIdentity(t.Context(), link))

		_, err = store.ResolveExternalAccount(t.Context(), link, "fallback", true)
		require.ErrorIs(t, err, accounts.ErrNotFound)
		pending, err := store.PendingIdentities(t.Context(), link.Issuer)
		require.NoError(t, err)
		assert.Equal(t, []string{link.Subject}, pending)
		require.NoError(t, store.ApproveIdentity(t.Context(), link))
		name, err := store.ResolveExternalAccount(t.Context(), link, "fallback", true)
		require.NoError(t, err)
		assert.Equal(t, "alice", name)
	})

	t.Run("concurrent first sign ins create a single account", func(t *testing.T) {
		t.Parallel()

		store := testStore(t)
		require.NoError(t, store.CreateInitialAdministrator(t.Context(), "founder", "hash"))
		link := accounts.IdentityLink{
			Issuer:   "issuer",
			Subject:  "subject",
			Username: "alice",
		}
		start := make(chan struct{})
		// result captures one concurrent account lookup.
		type result struct {
			// name identifies the account selected for the external identity.
			name string
			// err reports any failure resolving the identity.
			err error
		}
		results := make(chan result, 2)
		for range 2 {
			go func() {
				<-start
				name, err := store.ResolveExternalAccount(t.Context(), link, "fallback", true)
				results <- result{
					name: name,
					err:  err,
				}
			}()
		}
		close(start)
		for range 2 {
			got := <-results
			require.NoError(t, got.err)
			assert.Equal(t, "alice", got.name)
		}
		users, err := store.LocalUsers(t.Context())
		require.NoError(t, err)
		assert.Len(t, users, 2)
	})
}

func TestApproveExternalAccount(t *testing.T) {
	t.Parallel()

	t.Run("requires a pending identity and creates no local credentials", func(t *testing.T) {
		t.Parallel()

		store := testStore(t)
		require.NoError(t, store.CreateInitialAdministrator(t.Context(), "founder", "hash"))
		link := accounts.IdentityLink{
			Issuer:   "issuer",
			Subject:  "subject",
			Username: "alice",
		}
		require.ErrorIs(t, store.ApproveExternalAccount(t.Context(), link), accounts.ErrNotFound)
		_, err := store.ResolveExternalAccount(t.Context(), link, "fallback", false)
		require.ErrorIs(t, err, accounts.ErrNotFound)

		require.NoError(t, store.ApproveExternalAccount(t.Context(), link))
		name, err := store.ResolveIdentity(t.Context(), link.Issuer, link.Subject)
		require.NoError(t, err)
		assert.Equal(t, "alice", name)
		_, err = store.LookupCredential(t.Context(), name)
		require.ErrorIs(t, err, accounts.ErrNotFound)
		pending, err := store.PendingIdentities(t.Context(), link.Issuer)
		require.NoError(t, err)
		assert.Empty(t, pending)
	})

	t.Run("username collision preserves the pending identity", func(t *testing.T) {
		t.Parallel()

		store := testStore(t)
		require.NoError(t, store.CreateInitialAdministrator(t.Context(), "founder", "hash"))
		link := accounts.IdentityLink{
			Issuer:   "issuer",
			Subject:  "subject",
			Username: "founder",
		}
		_, err := store.ResolveExternalAccount(t.Context(), link, "fallback", false)
		require.ErrorIs(t, err, accounts.ErrNotFound)

		require.ErrorIs(t, store.ApproveExternalAccount(t.Context(), link), accounts.ErrUsernameTaken)
		pending, err := store.PendingIdentities(t.Context(), link.Issuer)
		require.NoError(t, err)
		assert.Equal(t, []string{link.Subject}, pending)
	})
}

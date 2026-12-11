package sqlite

import (
	"testing"
	"time"

	"github.com/gi8lino/warden-webui/internal/accounts"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestStoredSessions(t *testing.T) {
	t.Parallel()

	t.Run("rejects expired and missing sessions", func(t *testing.T) {
		t.Parallel()

		store := testStore(t)
		require.NoError(t, store.CreateInitialAdministrator(t.Context(), "admin", "hash"))
		require.NoError(t, store.CreateLocalSession(t.Context(), "expired", "admin", "hash", time.Now().Add(-time.Second)))

		_, err := store.LookupSession(t.Context(), "expired")

		require.ErrorIs(t, err, accounts.ErrNotFound)

		_, err = store.LookupSession(t.Context(), "unknown")

		require.ErrorIs(t, err, accounts.ErrNotFound)
	})

	t.Run("persists and revokes externally verified session", func(t *testing.T) {
		t.Parallel()

		store := testStore(t)
		require.NoError(t, store.CreateInitialAdministrator(t.Context(), "oidc-admin", "hash"))
		linkTestIdentity(t, store, accounts.IdentityLink{
			Username: "oidc-admin",
			Issuer:   "issuer",
			Subject:  "sub",
		})
		require.NoError(t, store.CreateSession(t.Context(), "hash", accounts.User{
			Name:    "oidc-admin",
			Issuer:  "issuer",
			Subject: "sub",
		}, time.Now().Add(time.Hour)))

		identity, err := store.LookupSession(t.Context(), "hash")
		require.NoError(t, err)
		assert.Equal(t, "oidc-admin", identity.Name)
		assert.False(t, identity.Local)

		require.NoError(t, store.RevokeSession(t.Context(), "hash"))

		_, err = store.LookupSession(t.Context(), "hash")

		require.ErrorIs(t, err, accounts.ErrNotFound)
	})

	t.Run("rejects an identity belonging to another enabled account", func(t *testing.T) {
		t.Parallel()

		store := testStore(t)
		ctx := t.Context()
		require.NoError(t, store.CreateInitialAdministrator(ctx, "founder", "hash"))
		require.NoError(t, store.CreateLocalUser(ctx, "operator", "hash"))
		linkTestIdentity(t, store, accounts.IdentityLink{
			Username: "operator",
			Issuer:   "issuer",
			Subject:  "subject",
		})

		err := store.CreateSession(ctx, "mismatched", accounts.User{
			Name:    "founder",
			Issuer:  "issuer",
			Subject: "subject",
		}, time.Now().Add(time.Hour))
		require.ErrorIs(t, err, accounts.ErrNotFound)
	})

	t.Run("rejects a session when the verified mapping is gone", func(t *testing.T) {
		t.Parallel()

		store := testStore(t)
		require.NoError(t, store.CreateInitialAdministrator(t.Context(), "admin", "hash"))
		link := accounts.IdentityLink{
			Username: "admin",
			Issuer:   "issuer",
			Subject:  "sub",
		}
		linkTestIdentity(t, store, link)
		require.NoError(t, store.UnlinkIdentity(t.Context(), link))

		user := accounts.User{
			Name:    link.Username,
			Issuer:  link.Issuer,
			Subject: link.Subject,
		}
		err := store.CreateSession(t.Context(), "stale", user, time.Now().Add(time.Hour))
		require.ErrorIs(t, err, accounts.ErrNotFound)
	})

	t.Run("password update atomically revokes only local sessions", func(t *testing.T) {
		t.Parallel()

		store := testStore(t)
		require.NoError(t, store.CreateInitialAdministrator(t.Context(), "admin", "old-hash"))
		require.NoError(t, store.CreateLocalSession(t.Context(), "local", "admin", "old-hash", time.Now().Add(time.Hour)))
		linkTestIdentity(t, store, accounts.IdentityLink{
			Username: "admin",
			Issuer:   "issuer",
			Subject:  "sub",
		})
		require.NoError(t, store.CreateSession(t.Context(), "oidc", accounts.User{
			Name:    "admin",
			Issuer:  "issuer",
			Subject: "sub",
		}, time.Now().Add(time.Hour)))

		require.NoError(t, store.ChangePassword(t.Context(), "admin", "old-hash", "new-hash"))

		hash, err := store.LookupCredential(t.Context(), "admin")
		require.NoError(t, err)
		assert.Equal(t, "new-hash", hash)

		_, err = store.LookupSession(t.Context(), "local")

		require.ErrorIs(t, err, accounts.ErrNotFound)

		_, err = store.LookupSession(t.Context(), "oidc")
		require.NoError(t, err)
	})

	t.Run("stale password update does not revoke valid sessions", func(t *testing.T) {
		t.Parallel()

		store := testStore(t)
		require.NoError(t, store.CreateInitialAdministrator(t.Context(), "admin", "old-hash"))
		require.NoError(t, store.CreateLocalSession(t.Context(), "live", "admin", "old-hash", time.Now().Add(time.Hour)))
		require.ErrorIs(t, store.ChangePassword(t.Context(), "admin", "wrong-hash", "new-hash"), accounts.ErrNotFound)

		hash, err := store.LookupCredential(t.Context(), "admin")
		require.NoError(t, err)
		assert.Equal(t, "old-hash", hash)

		_, err = store.LookupSession(t.Context(), "live")
		require.NoError(t, err)
	})

	t.Run("local session requires a stored administrator", func(t *testing.T) {
		t.Parallel()

		store := testStore(t)
		require.ErrorIs(t, store.CreateLocalSession(t.Context(), "orphan", "admin", "hash", time.Now().Add(time.Hour)), accounts.ErrNotFound)

		_, err := store.LookupSession(t.Context(), "orphan")

		require.ErrorIs(t, err, accounts.ErrNotFound)
	})
}

func TestLocalSessionCredentialFence(t *testing.T) {
	t.Parallel()

	t.Run("rejects a verified credential after rotation", func(t *testing.T) {
		t.Parallel()

		store := testStore(t)
		require.NoError(t, store.CreateInitialAdministrator(t.Context(), "admin", "old-hash"))
		verifiedHash, err := store.LookupCredential(t.Context(), "admin")
		require.NoError(t, err)

		require.NoError(t, store.ChangePassword(t.Context(), "admin", verifiedHash, "new-hash"))
		require.ErrorIs(t, store.CreateLocalSession(t.Context(), "stale", "admin", verifiedHash, time.Now().Add(time.Hour)), accounts.ErrNotFound)
		_, err = store.LookupSession(t.Context(), "stale")
		require.ErrorIs(t, err, accounts.ErrNotFound)

		require.NoError(t, store.CreateLocalSession(t.Context(), "fresh", "admin", "new-hash", time.Now().Add(time.Hour)))
		user, err := store.LookupSession(t.Context(), "fresh")
		require.NoError(t, err)
		assert.True(t, user.Local)
	})

	t.Run("rejects local sessions without a credential proof", func(t *testing.T) {
		t.Parallel()

		store := testStore(t)
		require.NoError(t, store.CreateInitialAdministrator(t.Context(), "admin", "hash"))
		err := store.CreateSession(t.Context(), "unverified", accounts.User{
			Name:  "admin",
			Local: true,
		}, time.Now().Add(time.Hour))
		require.ErrorIs(t, err, accounts.ErrNotFound)
	})
}

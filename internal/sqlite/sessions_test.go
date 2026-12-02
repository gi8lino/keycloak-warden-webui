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
		require.NoError(t, store.CreateSession(t.Context(), "expired", accounts.User{Name: "admin", Local: true}, time.Now().Add(-time.Second)))

		_, err := store.LookupSession(t.Context(), "expired")

		require.ErrorIs(t, err, accounts.ErrNotFound)

		_, err = store.LookupSession(t.Context(), "unknown")

		require.ErrorIs(t, err, accounts.ErrNotFound)
	})

	t.Run("persists and revokes externally verified session", func(t *testing.T) {
		t.Parallel()

		store := testStore(t)
		require.NoError(t, store.CreateInitialAdministrator(t.Context(), "oidc-admin", "hash"))
		linkTestIdentity(t, store, accounts.IdentityLink{Username: "oidc-admin", Issuer: "issuer", Subject: "sub"})
		require.NoError(t, store.CreateSession(t.Context(), "hash", accounts.User{Name: "oidc-admin", Issuer: "issuer", Subject: "sub"}, time.Now().Add(time.Hour)))

		identity, err := store.LookupSession(t.Context(), "hash")
		require.NoError(t, err)
		assert.Equal(t, "oidc-admin", identity.Name)
		assert.False(t, identity.Local)

		require.NoError(t, store.RevokeSession(t.Context(), "hash"))

		_, err = store.LookupSession(t.Context(), "hash")

		require.ErrorIs(t, err, accounts.ErrNotFound)
	})

	t.Run("password update atomically revokes only local sessions", func(t *testing.T) {
		t.Parallel()

		store := testStore(t)
		require.NoError(t, store.CreateInitialAdministrator(t.Context(), "admin", "old-hash"))
		require.NoError(t, store.CreateSession(t.Context(), "local", accounts.User{Name: "admin", Local: true}, time.Now().Add(time.Hour)))
		linkTestIdentity(t, store, accounts.IdentityLink{Username: "admin", Issuer: "issuer", Subject: "sub"})
		require.NoError(t, store.CreateSession(t.Context(), "oidc", accounts.User{Name: "admin", Issuer: "issuer", Subject: "sub"}, time.Now().Add(time.Hour)))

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
		require.NoError(t, store.CreateSession(t.Context(), "live", accounts.User{Name: "admin", Local: true}, time.Now().Add(time.Hour)))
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
		require.NoError(t, store.CreateSession(t.Context(), "orphan", accounts.User{Name: "admin", Local: true}, time.Now().Add(time.Hour)))

		_, err := store.LookupSession(t.Context(), "orphan")

		require.ErrorIs(t, err, accounts.ErrNotFound)
	})
}

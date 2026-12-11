package sqlite

import (
	"testing"
	"time"

	"github.com/gi8lino/warden-webui/internal/accounts"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAccountAccessPersistence(t *testing.T) {
	t.Parallel()

	t.Run("disabling an account revokes both session types without revoking other users", func(t *testing.T) {
		t.Parallel()

		store := testStore(t)
		ctx := t.Context()
		require.NoError(t, store.CreateInitialAdministrator(ctx, "founder", "founder-hash"))
		require.NoError(t, store.CreateLocalUser(ctx, "operator", "operator-hash"))
		linkTestIdentity(t, store, accounts.IdentityLink{
			Username: "operator",
			Issuer:   "issuer",
			Subject:  "subject",
		})
		expiry := time.Now().Add(time.Hour)
		require.NoError(t, store.CreateLocalSession(ctx, "founder-token", "founder", "founder-hash", expiry))
		require.NoError(t, store.CreateLocalSession(ctx, "local-token", "operator", "operator-hash", expiry))
		require.NoError(t, store.CreateSession(ctx, "external-token", accounts.User{
			Name:    "operator",
			Issuer:  "issuer",
			Subject: "subject",
		}, expiry))

		require.NoError(t, store.SetLocalAccess(ctx, "founder", "operator", false))
		_, err := store.LookupCredential(ctx, "operator")
		require.ErrorIs(t, err, accounts.ErrNotFound)
		require.ErrorIs(t, store.CreateLocalSession(ctx, "new-token", "operator", "operator-hash", expiry), accounts.ErrNotFound)
		err = store.CreateSession(ctx, "stale-external", accounts.User{
			Name:    "operator",
			Issuer:  "issuer",
			Subject: "subject",
		}, expiry)
		require.ErrorIs(t, err, accounts.ErrNotFound)
		_, err = store.LookupSession(ctx, "founder-token")
		require.NoError(t, err)

		require.NoError(t, store.SetLocalAccess(ctx, "founder", "operator", true))
		_, err = store.LookupSession(ctx, "local-token")
		require.ErrorIs(t, err, accounts.ErrNotFound)
		_, err = store.LookupSession(ctx, "external-token")
		require.ErrorIs(t, err, accounts.ErrNotFound)
		require.NoError(t, store.CreateLocalSession(ctx, "fresh-token", "operator", "operator-hash", expiry))
	})

	t.Run("protects the founder and prevents disabling oneself", func(t *testing.T) {
		t.Parallel()

		store := testStore(t)
		ctx := t.Context()
		require.NoError(t, store.CreateInitialAdministrator(ctx, "founder", "hash"))
		require.NoError(t, store.CreateLocalUser(ctx, "operator", "operator-hash"))

		require.ErrorIs(t, store.SetLocalAccess(ctx, "operator", "founder", false), accounts.ErrNotFound)
		require.ErrorIs(t, store.SetLocalAccess(ctx, "operator", "operator", false), accounts.ErrNotFound)
		users, err := store.LocalUsers(ctx)
		require.NoError(t, err)
		require.Len(t, users, 2)
		assert.Equal(t, "founder", users[0].Username)
		assert.True(t, users[0].Founder)
		assert.True(t, users[0].Enabled)
		assert.True(t, users[1].Enabled)
	})

	t.Run("duplicate account creation preserves existing credentials", func(t *testing.T) {
		t.Parallel()

		store := testStore(t)
		ctx := t.Context()
		require.NoError(t, store.CreateInitialAdministrator(ctx, "founder", "hash"))
		require.NoError(t, store.CreateLocalUser(ctx, "operator", "original"))

		require.ErrorIs(t, store.CreateLocalUser(ctx, "operator", "replacement"), accounts.ErrUsernameTaken)
		hash, err := store.LookupCredential(ctx, "operator")
		require.NoError(t, err)
		assert.Equal(t, "original", hash)
	})
}

func TestThemePersistence(t *testing.T) {
	t.Parallel()

	t.Run("updates only the selected user's preference", func(t *testing.T) {
		t.Parallel()

		store := testStore(t)
		ctx := t.Context()
		require.NoError(t, store.CreateInitialAdministrator(ctx, "founder", "hash"))
		require.NoError(t, store.CreateLocalUser(ctx, "operator", "hash"))

		title, err := store.Theme(ctx, "operator")
		require.NoError(t, err)
		assert.Empty(t, title)
		require.NoError(t, store.SaveTheme(ctx, "founder", "Dark"))
		require.NoError(t, store.SaveTheme(ctx, "operator", "Light"))
		require.NoError(t, store.SaveTheme(ctx, "operator", "Custom"))

		title, err = store.Theme(ctx, "operator")
		require.NoError(t, err)
		assert.Equal(t, "Custom", title)
		title, err = store.Theme(ctx, "founder")
		require.NoError(t, err)
		assert.Equal(t, "Dark", title)
	})

	t.Run("rejects a preference for a nonexistent account", func(t *testing.T) {
		t.Parallel()

		store := testStore(t)
		require.Error(t, store.SaveTheme(t.Context(), "missing", "Dark"))
	})
}

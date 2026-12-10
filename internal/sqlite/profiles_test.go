package sqlite

import (
	"testing"

	"github.com/gi8lino/warden-webui/internal/accounts"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSyncExternalProfile(t *testing.T) {
	t.Parallel()

	t.Run("rejects missing and revoked mappings even when fields are unchanged", func(t *testing.T) {
		t.Parallel()

		store := testStore(t)
		require.NoError(t, store.CreateInitialAdministrator(t.Context(), "admin", "hash"))
		link := accounts.IdentityLink{
			Issuer:   "issuer",
			Subject:  "subject",
			Username: "admin",
		}

		require.ErrorIs(t, store.SyncExternalProfile(t.Context(), link, "", ""), accounts.ErrNotFound)
		linkTestIdentity(t, store, link)
		require.NoError(t, store.SyncExternalProfile(t.Context(), link, "admin@example.com", "Admin"))
		require.NoError(t, store.UnlinkIdentity(t.Context(), link))

		require.ErrorIs(t, store.SyncExternalProfile(t.Context(), link, "admin@example.com", "Admin"), accounts.ErrNotFound)
	})

	t.Run("preserves blank provider fields and the user override", func(t *testing.T) {
		t.Parallel()

		store := testStore(t)
		require.NoError(t, store.CreateInitialAdministrator(t.Context(), "admin", "hash"))
		link := accounts.IdentityLink{
			Issuer:   "issuer",
			Subject:  "subject",
			Username: "admin",
		}
		linkTestIdentity(t, store, link)
		require.NoError(t, store.SyncExternalProfile(t.Context(), link, "admin@example.com", "Admin"))
		require.NoError(t, store.SaveDisplayNameOverride(t.Context(), "admin", "Operator"))
		require.NoError(t, store.SyncExternalProfile(t.Context(), link, "", "New Name"))

		profile, err := store.AccountProfile(t.Context(), "admin")
		require.NoError(t, err)
		assert.Equal(t, accounts.Profile{
			Email:               "admin@example.com",
			DisplayName:         "New Name",
			DisplayNameOverride: "Operator",
		}, profile)
	})
}

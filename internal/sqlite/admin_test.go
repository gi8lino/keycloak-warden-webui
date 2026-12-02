package sqlite

import (
	"path/filepath"
	"testing"

	"github.com/gi8lino/warden-webui/internal/accounts"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestInitialSetup(t *testing.T) {
	t.Parallel()

	t.Run("creates only one initial administrator", func(t *testing.T) {
		t.Parallel()

		store := testStore(t)
		required, err := store.SetupRequired(t.Context())
		require.NoError(t, err)
		assert.True(t, required)

		require.NoError(t, store.CreateInitialAdministrator(t.Context(), "admin", "bcrypt-hash"))
		require.ErrorIs(t, store.CreateInitialAdministrator(t.Context(), "second", "other-hash"), accounts.ErrSetupComplete)

		required, err = store.SetupRequired(t.Context())
		require.NoError(t, err)
		assert.False(t, required)

		hash, err := store.LookupCredential(t.Context(), "admin")
		require.NoError(t, err)
		assert.Equal(t, "bcrypt-hash", hash)

		_, err = store.LookupCredential(t.Context(), "second")

		require.ErrorIs(t, err, accounts.ErrNotFound)
	})

	t.Run("persists administrator after database reopen", func(t *testing.T) {
		t.Parallel()

		path := filepath.Join(t.TempDir(), "warden-webui.db")
		store, err := Open(t.Context(), path)
		require.NoError(t, err)
		require.NoError(t, store.CreateInitialAdministrator(t.Context(), "operator", "hash"))
		require.NoError(t, store.Close())

		reopened, err := Open(t.Context(), path)
		require.NoError(t, err)
		defer func() { require.NoError(t, reopened.Close()) }()

		required, err := reopened.SetupRequired(t.Context())
		require.NoError(t, err)
		assert.False(t, required)
	})

	t.Run("refuses concurrent setup requests", func(t *testing.T) {
		t.Parallel()

		store := testStore(t)
		started := make(chan struct{})
		results := make(chan error, 2)
		go func() {
			<-started
			results <- store.CreateInitialAdministrator(t.Context(), "one", "first-hash")
		}()
		go func() {
			<-started
			results <- store.CreateInitialAdministrator(t.Context(), "two", "second-hash")
		}()
		close(started)

		err1, err2 := <-results, <-results

		assert.True(t, (err1 == nil && err2 == accounts.ErrSetupComplete) || (err2 == nil && err1 == accounts.ErrSetupComplete), "setup must succeed exactly once: %v / %v", err1, err2)
	})
}

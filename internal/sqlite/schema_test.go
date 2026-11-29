package sqlite

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSchema(t *testing.T) {
	t.Parallel()

	t.Run("reopening preserves current accounts", func(t *testing.T) {
		t.Parallel()
		path := filepath.Join(t.TempDir(), "webui.db")
		store, err := Open(t.Context(), path)
		require.NoError(t, err)
		require.NoError(t, store.CreateInitialAdministrator(t.Context(), "owner", "hash"))
		require.NoError(t, store.Close())

		store, err = Open(t.Context(), path)
		require.NoError(t, err)
		t.Cleanup(func() { assert.NoError(t, store.Close()) })
		hash, err := store.LookupCredential(t.Context(), "owner")
		require.NoError(t, err)
		assert.Equal(t, "hash", hash)
	})
}

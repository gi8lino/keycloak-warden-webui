package sqlite

import (
	"path/filepath"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMigrations(t *testing.T) {
	t.Parallel()
	t.Run("records each migration only once", func(t *testing.T) {
		t.Parallel()
		db := baselineDatabase(t)
		require.NoError(t, migrate(t.Context(), db))
		require.NoError(t, migrate(t.Context(), db))
		var count int
		require.NoError(t, db.QueryRow("SELECT COUNT(*) FROM schema_migrations").Scan(&count))
		assert.Equal(t, 1, count)
	})
	t.Run("rolls back schema and history together", func(t *testing.T) {
		t.Parallel()
		db := baselineDatabase(t)
		files := fstest.MapFS{
			"migrations/0001_first.sql":  {Data: []byte("CREATE TABLE first (id INTEGER);")},
			"migrations/0002_broken.sql": {Data: []byte("INVALID SQL")},
		}
		require.Error(t, migrateFrom(t.Context(), db, files))
		var count int
		require.NoError(t, db.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE type = 'table'").Scan(&count))
		assert.Zero(t, count)
	})
	t.Run("rejects duplicate versions without changing the database", func(t *testing.T) {
		t.Parallel()
		db := baselineDatabase(t)
		files := fstest.MapFS{
			"migrations/0001_first.sql":  {Data: []byte("CREATE TABLE first (id INTEGER);")},
			"migrations/0001_second.sql": {Data: []byte("CREATE TABLE second (id INTEGER);")},
		}
		require.ErrorContains(t, migrateFrom(t.Context(), db, files), "duplicate migration")
		var count int
		require.NoError(t, db.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE type = 'table'").Scan(&count))
		assert.Zero(t, count)
	})
	t.Run("rejects a newer schema", func(t *testing.T) {
		t.Parallel()
		db := baselineDatabase(t)
		require.NoError(t, migrate(t.Context(), db))
		_, err := db.Exec("INSERT INTO schema_migrations VALUES (999, 1)")
		require.NoError(t, err)
		require.ErrorContains(t, migrate(t.Context(), db), "newer than supported")
	})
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

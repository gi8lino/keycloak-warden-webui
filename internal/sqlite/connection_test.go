package sqlite

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestConnectionReplacementPreservesPragmas(t *testing.T) {
	t.Parallel()

	store := testStore(t)
	store.db.SetMaxIdleConns(0)

	var foreignKeys, busyTimeout int
	require.NoError(t, store.db.QueryRow("PRAGMA foreign_keys").Scan(&foreignKeys))
	require.Equal(t, 1, foreignKeys)
	require.NoError(t, store.db.QueryRow("PRAGMA busy_timeout").Scan(&busyTimeout))
	require.Equal(t, 5000, busyTimeout)
}

func TestDatabaseFilenameEscapesQueryCharacters(t *testing.T) {
	t.Parallel()

	filename := filepath.Join(t.TempDir(), "webui?mode=ro.db")
	store, err := Open(t.Context(), filename)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, store.Close()) })
	require.NoError(t, store.CreateInitialAdministrator(t.Context(), "admin", "hash"))
}

// TestConnectionConfiguration verifies the same WAL and single-connection policy as Warden.
func TestConnectionConfiguration(t *testing.T) {
	t.Parallel()

	store := testStore(t)

	var journalMode string
	require.NoError(t, store.db.QueryRowContext(t.Context(), "PRAGMA journal_mode").Scan(&journalMode))
	require.Equal(t, "wal", journalMode)
	require.Equal(t, 1, store.db.Stats().MaxOpenConnections)
}

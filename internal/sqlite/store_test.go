package sqlite

import (
	"bufio"
	"context"
	"database/sql"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// testStore opens an isolated SQLite store and registers cleanup.
func testStore(t *testing.T) *Store {
	t.Helper()

	store, err := Open(t.Context(), filepath.Join(t.TempDir(), "state.db"))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, store.Close()) })

	return store
}

func TestOpen(t *testing.T) {
	t.Parallel()

	t.Run("rejects an empty database path", func(t *testing.T) {
		t.Parallel()

		store, err := Open(t.Context(), "")
		require.ErrorContains(t, err, "database path is required")
		assert.Nil(t, store)
	})

	t.Run("rejects another store until the owner closes", func(t *testing.T) {
		t.Parallel()

		path := filepath.Join(t.TempDir(), "state.db")
		first, err := Open(t.Context(), path)
		require.NoError(t, err)
		t.Cleanup(func() { _ = first.Close() })

		second, err := Open(t.Context(), path)
		require.ErrorContains(t, err, "another instance owns database")
		assert.Nil(t, second)
		require.NoError(t, first.Close())

		second, err = Open(t.Context(), path)
		require.NoError(t, err)
		t.Cleanup(func() { require.NoError(t, second.Close()) })

		// A second Close on the old store must not affect the new owner's lock.
		require.NoError(t, first.Close())
		third, err := Open(t.Context(), path)
		require.ErrorContains(t, err, "another instance owns database")
		assert.Nil(t, third)
	})

	t.Run("rejects a symlink alias of the owned database", func(t *testing.T) {
		t.Parallel()

		root := t.TempDir()
		path := filepath.Join(root, "state.db")
		store, err := Open(t.Context(), path)
		require.NoError(t, err)
		t.Cleanup(func() { require.NoError(t, store.Close()) })

		alias := filepath.Join(root, "alias.db")
		require.NoError(t, os.Symlink(path, alias))

		second, err := Open(t.Context(), alias)
		require.ErrorContains(t, err, "another instance owns database")
		assert.Nil(t, second)
	})

	t.Run("rejects a hard-link alias of the owned database", func(t *testing.T) {
		t.Parallel()

		root := t.TempDir()
		path := filepath.Join(root, "state.db")
		store, err := Open(t.Context(), path)
		require.NoError(t, err)
		t.Cleanup(func() { require.NoError(t, store.Close()) })

		alias := filepath.Join(root, "alias.db")
		require.NoError(t, os.Link(path, alias))

		second, err := Open(t.Context(), alias)
		require.ErrorContains(t, err, "multiple hard links")
		assert.Nil(t, second)
		require.NoError(t, store.Ping(t.Context()))
	})

	t.Run("rejects hard-linked databases even without an active owner", func(t *testing.T) {
		t.Parallel()

		root := t.TempDir()
		path := filepath.Join(root, "state.db")
		alias := filepath.Join(root, "alias.db")
		require.NoError(t, os.WriteFile(path, nil, 0o600))
		require.NoError(t, os.Link(path, alias))

		store, err := Open(t.Context(), path)
		require.ErrorContains(t, err, "multiple hard links")
		assert.Nil(t, store)

		store, err = Open(t.Context(), alias)
		require.ErrorContains(t, err, "multiple hard links")
		assert.Nil(t, store)

		require.NoError(t, os.Remove(alias))
		store, err = Open(t.Context(), path)
		require.NoError(t, err)
		t.Cleanup(func() { require.NoError(t, store.Close()) })
	})

	t.Run("allows independent database files", func(t *testing.T) {
		t.Parallel()

		root := t.TempDir()
		first, err := Open(t.Context(), filepath.Join(root, "first.db"))
		require.NoError(t, err)
		t.Cleanup(func() { require.NoError(t, first.Close()) })

		second, err := Open(t.Context(), filepath.Join(root, "second.db"))
		require.NoError(t, err)
		t.Cleanup(func() { require.NoError(t, second.Close()) })
	})

	t.Run("releases ownership after a failed migration", func(t *testing.T) {
		t.Parallel()

		path := filepath.Join(t.TempDir(), "state.db")
		store, err := Open(t.Context(), path)
		require.NoError(t, err)
		futureVersion := latestMigrationVersion(t) + 1
		_, err = store.db.ExecContext(t.Context(), `
INSERT INTO schema_migrations (version, applied_at)
VALUES (?, 1)
`, futureVersion)
		require.NoError(t, err)
		require.NoError(t, store.Close())

		failed, err := Open(t.Context(), path)
		require.ErrorContains(t, err, "newer than supported")
		assert.Nil(t, failed)

		db, err := sql.Open("sqlite", path)
		require.NoError(t, err)
		_, err = db.ExecContext(t.Context(), "DELETE FROM schema_migrations WHERE version = ?", futureVersion)
		require.NoError(t, err)
		require.NoError(t, db.Close())

		store, err = Open(t.Context(), path)
		require.NoError(t, err)
		t.Cleanup(func() { require.NoError(t, store.Close()) })
	})

	t.Run("releases ownership after canceled startup", func(t *testing.T) {
		t.Parallel()

		path := filepath.Join(t.TempDir(), "state.db")
		ctx, cancel := context.WithCancel(t.Context())
		cancel()

		failed, err := Open(ctx, path)
		require.ErrorIs(t, err, context.Canceled)
		assert.Nil(t, failed)

		store, err := Open(t.Context(), path)
		require.NoError(t, err)
		t.Cleanup(func() { require.NoError(t, store.Close()) })
	})

	t.Run("creates the database directory and retains the lock file", func(t *testing.T) {
		t.Parallel()

		path := filepath.Join(t.TempDir(), "nested", "state.db")
		store, err := Open(t.Context(), path)
		require.NoError(t, err)
		require.NoError(t, store.Close())

		assert.FileExists(t, path)
		assert.FileExists(t, path+".lock")
	})
}

func TestConnectionReplacementPreservesPragmas(t *testing.T) {
	t.Parallel()

	store := testStore(t)
	store.db.SetMaxIdleConns(0)

	var foreignKeys, busyTimeout int
	require.NoError(t, store.db.QueryRowContext(t.Context(), "PRAGMA foreign_keys").Scan(&foreignKeys))
	require.Equal(t, 1, foreignKeys)
	require.NoError(t, store.db.QueryRowContext(t.Context(), "PRAGMA busy_timeout").Scan(&busyTimeout))
	require.Equal(t, 5000, busyTimeout)
}

func TestDatabaseFilenameEscapesQueryCharacters(t *testing.T) {
	t.Parallel()

	filename := filepath.Join(t.TempDir(), "state?mode=ro.db")
	store, err := Open(t.Context(), filename)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, store.Close()) })
	var actual string
	require.NoError(t, store.db.QueryRowContext(t.Context(), `
SELECT file
FROM pragma_database_list
WHERE name = 'main'
`).Scan(&actual))
	canonical, err := filepath.EvalSymlinks(filename)
	require.NoError(t, err)
	require.Equal(t, canonical, actual)
}

// TestConnectionConfiguration verifies the WAL and single-connection policy.
func TestConnectionConfiguration(t *testing.T) {
	t.Parallel()

	store := testStore(t)

	var journalMode string
	require.NoError(t, store.db.QueryRowContext(t.Context(), "PRAGMA journal_mode").Scan(&journalMode))
	require.Equal(t, "wal", journalMode)
	require.Equal(t, 1, store.db.Stats().MaxOpenConnections)
}

func TestDatabaseOwnership(t *testing.T) {
	const childPath = "WARDEN_WEBUI_TEST_LOCK_OWNER_PATH"
	if path := os.Getenv(childPath); path != "" {
		store, err := Open(t.Context(), path)
		require.NoError(t, err)
		defer func() { _ = store.Close() }()

		fmt.Println("locked")
		time.Sleep(time.Minute)
		return
	}

	t.Parallel()

	path := filepath.Join(t.TempDir(), "state.db")
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestDatabaseOwnership$")
	cmd.Env = append(os.Environ(), childPath+"="+path)
	stdout, err := cmd.StdoutPipe()
	require.NoError(t, err)
	require.NoError(t, cmd.Start())
	t.Cleanup(func() {
		if cmd.ProcessState == nil {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
		}
	})

	ready := bufio.NewScanner(stdout)
	require.True(t, ready.Scan())
	require.Equal(t, "locked", ready.Text())

	store, err := Open(ctx, path)
	require.ErrorContains(t, err, "another instance owns database")
	assert.Nil(t, store)

	require.NoError(t, cmd.Process.Kill())
	require.Error(t, cmd.Wait())

	store, err = Open(t.Context(), path)
	require.NoError(t, err)
	require.NoError(t, store.Close())

	store, err = Open(t.Context(), path)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, store.Close()) })
}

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

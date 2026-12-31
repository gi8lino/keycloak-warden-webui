package sqlite

import (
	"database/sql"
	"io/fs"
	"path"
	"path/filepath"
	"testing"
	"testing/fstest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMigrate(t *testing.T) {
	t.Parallel()

	t.Run("applies every embedded migration exactly once", func(t *testing.T) {
		t.Parallel()

		db := baselineDatabase(t)
		planned, err := planMigrations(migrationFiles)
		require.NoError(t, err)
		require.NoError(t, migrate(t.Context(), db))

		_, err = db.ExecContext(t.Context(), "UPDATE schema_migrations SET applied_at = 1")
		require.NoError(t, err)

		before := migrationHistory(t, db)
		require.Len(t, before, len(planned))
		for _, item := range planned {
			assert.Contains(t, before, item.version)
		}

		require.NoError(t, migrate(t.Context(), db))
		assert.Equal(t, before, migrationHistory(t, db))
	})

	t.Run("preserves migration history across reopen", func(t *testing.T) {
		t.Parallel()

		path := filepath.Join(t.TempDir(), "state.db")
		store, err := Open(t.Context(), path)
		require.NoError(t, err)
		_, err = store.db.ExecContext(t.Context(), "UPDATE schema_migrations SET applied_at = 1")
		require.NoError(t, err)

		before := migrationHistory(t, store.db)
		require.NoError(t, store.Close())

		store, err = Open(t.Context(), path)
		require.NoError(t, err)
		t.Cleanup(func() { require.NoError(t, store.Close()) })

		assert.Equal(t, before, migrationHistory(t, store.db))
	})

	t.Run("preserves legacy password credentials and account state", func(t *testing.T) {
		t.Parallel()

		// Discover the initial migration rather than depending on its filename or version.
		db := baselineDatabase(t)
		planned, err := planMigrations(migrationFiles)
		require.NoError(t, err)
		name := path.Join("migrations", planned[0].name)
		body, err := fs.ReadFile(migrationFiles, name)
		require.NoError(t, err)
		require.NoError(t, migrateFrom(t.Context(), db, fstest.MapFS{name: {Data: body}}))

		var legacy bool
		require.NoError(t, db.QueryRowContext(t.Context(), `
SELECT
    EXISTS (
        SELECT 1
        FROM pragma_table_info('local_users')
        WHERE name = 'password_hash'
    )
`).Scan(&legacy))
		if !legacy {
			t.Skip("legacy credential schema has been consolidated")
		}

		_, err = db.ExecContext(t.Context(), `
INSERT INTO local_users (id, username, password_hash)
VALUES (1, 'founder', 'old-hash');

INSERT INTO identity_links (issuer, subject, username)
VALUES ('issuer', 'subject', 'founder');

INSERT INTO user_themes (username, theme)
VALUES ('founder', 'Dark');
`)
		require.NoError(t, err)
		_, err = db.ExecContext(t.Context(), `
INSERT INTO sessions (token_hash, username, is_local, expires_at)
VALUES ('local-token', 'founder', 1, ?),
    ('external-token', 'founder', 0, ?)
`, time.Now().Add(time.Hour).UnixNano(), time.Now().Add(time.Hour).UnixNano())
		require.NoError(t, err)
		_, err = db.ExecContext(t.Context(), `
INSERT INTO session_links (token_hash, issuer, subject)
VALUES ('external-token', 'issuer', 'subject')
`)
		require.NoError(t, err)

		require.NoError(t, migrate(t.Context(), db))
		store := &Store{db: db}
		hash, err := store.LookupCredential(t.Context(), "founder")
		require.NoError(t, err)
		assert.Equal(t, "old-hash", hash)
		name, err = store.ResolveIdentity(t.Context(), "issuer", "subject")
		require.NoError(t, err)
		assert.Equal(t, "founder", name)
		theme, err := store.Theme(t.Context(), "founder")
		require.NoError(t, err)
		assert.Equal(t, "Dark", theme)
		localSession, err := store.LookupSession(t.Context(), "local-token")
		require.NoError(t, err)
		assert.True(t, localSession.Local)
		externalSession, err := store.LookupSession(t.Context(), "external-token")
		require.NoError(t, err)
		assert.Equal(t, "subject", externalSession.Subject)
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
		require.NoError(t, db.QueryRowContext(t.Context(), `
SELECT COUNT(*)
FROM sqlite_master
WHERE type = 'table'
`).Scan(&count))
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
		require.NoError(t, db.QueryRowContext(t.Context(), `
SELECT COUNT(*)
FROM sqlite_master
WHERE type = 'table'
`).Scan(&count))
		assert.Zero(t, count)
	})

	t.Run("rejects a newer schema", func(t *testing.T) {
		t.Parallel()

		db := baselineDatabase(t)
		require.NoError(t, migrate(t.Context(), db))
		_, err := db.ExecContext(t.Context(), `
INSERT INTO schema_migrations (version, applied_at)
SELECT MAX(version) + 1, 1 FROM schema_migrations
`)
		require.NoError(t, err)
		require.ErrorContains(t, migrate(t.Context(), db), "newer than supported")
	})
}

// latestMigrationVersion returns the latest supported embedded migration version.
func latestMigrationVersion(t *testing.T) int {
	t.Helper()

	planned, err := planMigrations(migrationFiles)
	require.NoError(t, err)

	return planned[len(planned)-1].version
}

// migrationHistory reads the recorded migration versions and timestamps.
func migrationHistory(t *testing.T, db *sql.DB) map[int]int64 {
	t.Helper()

	rows, err := db.QueryContext(t.Context(), "SELECT version, applied_at FROM schema_migrations")
	require.NoError(t, err)
	defer func() { _ = rows.Close() }()

	history := make(map[int]int64)
	for rows.Next() {
		var version int
		var appliedAt int64
		require.NoError(t, rows.Scan(&version, &appliedAt))
		history[version] = appliedAt
	}
	require.NoError(t, rows.Err())

	return history
}

// baselineFixture returns historical migrations for exercising baseline upgrades.
func baselineFixture() fstest.MapFS {
	return fstest.MapFS{
		"migrations/0001_initial.sql": {Data: []byte(`
CREATE TABLE samples (
    id INTEGER PRIMARY KEY,
    value TEXT NOT NULL
);
INSERT INTO samples (id, value)
VALUES (1, 'first');
`)},
		"migrations/0002_index.sql": {Data: []byte(`
CREATE INDEX samples_by_value ON samples (value);
`)},
	}
}

// replacementFixture returns the equivalent baseline plus a later migration.
func replacementFixture() fstest.MapFS {
	return fstest.MapFS{
		"migrations/0003_baseline.sql": {Data: []byte(`
-- Consolidated schema and initial rows.
` + baselineMarker + `2
CREATE TABLE samples (id INTEGER PRIMARY KEY, value TEXT NOT NULL);
INSERT INTO samples (id, value) VALUES (1, 'first');
CREATE INDEX samples_by_value ON samples(value);
`)},
		"migrations/0004_extra.sql": {Data: []byte(`
CREATE TABLE extra (
    id INTEGER PRIMARY KEY
);
`)},
	}
}

// baselineDatabase opens a single-connection SQLite test database.
func baselineDatabase(t *testing.T) *sql.DB {
	t.Helper()

	db, err := sql.Open("sqlite", ":memory:")
	require.NoError(t, err)

	db.SetMaxOpenConns(1)
	_, err = db.ExecContext(t.Context(), "PRAGMA foreign_keys = ON")
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, db.Close()) })

	return db
}

func TestMigrationBaseline(t *testing.T) {
	t.Parallel()

	t.Run("fresh database applies consolidated baseline and later migration", func(t *testing.T) {
		t.Parallel()

		db := baselineDatabase(t)
		require.NoError(t, migrateFrom(t.Context(), db, replacementFixture()))

		var value string
		require.NoError(t, db.QueryRowContext(t.Context(), "SELECT value FROM samples WHERE id = 1").Scan(&value))
		assert.Equal(t, "first", value)

		var count int
		require.NoError(t, db.QueryRowContext(t.Context(), "SELECT COUNT(*) FROM schema_migrations").Scan(&count))
		assert.Equal(t, 2, count) // versions 3 and 4
	})

	t.Run("existing database skips baseline SQL but preserves its records", func(t *testing.T) {
		t.Parallel()

		db := baselineDatabase(t)
		require.NoError(t, migrateFrom(t.Context(), db, baselineFixture()))

		_, err := db.ExecContext(t.Context(), "INSERT INTO samples (id, value) VALUES (2, 'live data')")
		require.NoError(t, err)

		require.NoError(t, migrateFrom(t.Context(), db, replacementFixture()))
		require.NoError(t, migrateFrom(t.Context(), db, replacementFixture())) // idempotent

		var value string
		require.NoError(t, db.QueryRowContext(t.Context(), "SELECT value FROM samples WHERE id = 2").Scan(&value))
		assert.Equal(t, "live data", value)

		var count int
		require.NoError(t, db.QueryRowContext(t.Context(), "SELECT COUNT(*) FROM schema_migrations").Scan(&count))
		assert.Equal(t, 4, count) // historical 1, 2, adopted 3, and newer 4
	})

	t.Run("incomplete historical database cannot silently adopt baseline", func(t *testing.T) {
		t.Parallel()

		db := baselineDatabase(t)
		old := baselineFixture()
		delete(old, "migrations/0002_index.sql")
		require.NoError(t, migrateFrom(t.Context(), db, old))

		err := migrateFrom(t.Context(), db, replacementFixture())

		require.ErrorContains(t, err, "must be upgraded to 2")

		var count int
		require.NoError(t, db.QueryRowContext(t.Context(), "SELECT COUNT(*) FROM schema_migrations").Scan(&count))
		assert.Equal(t, 1, count)
	})

	t.Run("invalid baseline marker fails before touching database", func(t *testing.T) {
		t.Parallel()

		db := baselineDatabase(t)
		bad := replacementFixture()
		bad["migrations/0003_baseline.sql"] = &fstest.MapFile{Data: []byte(baselineMarker + `1
CREATE TABLE samples (id INTEGER PRIMARY KEY);
`)}
		err := migrateFrom(t.Context(), db, bad)

		require.ErrorContains(t, err, "baseline must replace through version 2")

		var count int
		require.NoError(t, db.QueryRowContext(t.Context(), `
SELECT COUNT(*)
FROM sqlite_master
WHERE type = 'table'
`).Scan(&count))
		assert.Zero(t, count)
	})

	t.Run("rejects a baseline after an ordinary migration", func(t *testing.T) {
		t.Parallel()

		db := baselineDatabase(t)
		files := replacementFixture()
		files["migrations/0001_initial.sql"] = &fstest.MapFile{Data: []byte("SELECT 1;")}

		require.ErrorContains(t, migrateFrom(t.Context(), db, files), "baseline must be the earliest migration")
	})

	t.Run("rejects multiple baselines", func(t *testing.T) {
		t.Parallel()

		db := baselineDatabase(t)
		files := replacementFixture()
		files["migrations/0005_baseline.sql"] = &fstest.MapFile{Data: []byte(baselineMarker + "4\nSELECT 1;")}

		require.ErrorContains(t, migrateFrom(t.Context(), db, files), "baseline must be the earliest migration")
	})
}

// TestEmbeddedBaseline checks the current baseline without knowing its filename or schema.
func TestEmbeddedBaseline(t *testing.T) {
	t.Parallel()

	files, err := fs.Glob(migrationFiles, "migrations/*_baseline.sql")
	require.NoError(t, err)
	if len(files) == 0 {
		t.Skip("migrations have not been consolidated")
	}
	require.Len(t, files, 1, "expected exactly one embedded baseline")

	filename := files[0]
	baseline, err := parseMigration(migrationFiles, path.Base(filename))
	require.NoError(t, err)
	body, err := fs.ReadFile(migrationFiles, filename)
	require.NoError(t, err)

	db := baselineDatabase(t)
	require.NoError(t, migrateFrom(t.Context(), db, fstest.MapFS{
		filename: {Data: body},
	}))

	// A consolidated schema represents the historical version it replaces.
	_, err = db.ExecContext(t.Context(), `
UPDATE schema_migrations
SET version = ?,
    applied_at = 1
WHERE version = ?
`, baseline.replacesThrough, baseline.version)
	require.NoError(t, err)

	require.NoError(t, migrate(t.Context(), db))
	history := migrationHistory(t, db)
	assert.EqualValues(t, 1, history[baseline.replacesThrough])
	assert.Contains(t, history, baseline.version)

	require.NoError(t, migrate(t.Context(), db))
	assert.Equal(t, history, migrationHistory(t, db))

	// Compare the adopted schema to a fresh installation of the same release.
	fresh := baselineDatabase(t)
	require.NoError(t, migrate(t.Context(), fresh))
	assert.Equal(t, databaseSchema(t, fresh), databaseSchema(t, db))

	var count int
	require.NoError(t, db.QueryRowContext(t.Context(), "SELECT COUNT(*) FROM pragma_foreign_key_check").Scan(&count))
	assert.Zero(t, count)
}

// databaseSchema captures persistent schema objects for comparison after adoption.
func databaseSchema(t *testing.T, db *sql.DB) map[string]string {
	t.Helper()

	rows, err := db.QueryContext(t.Context(), `
SELECT
    type || ':' || name,
    sql
FROM sqlite_schema
WHERE sql IS NOT NULL
    AND name NOT LIKE 'sqlite_%'
`)
	require.NoError(t, err)
	defer func() { _ = rows.Close() }()

	schema := make(map[string]string)
	for rows.Next() {
		var name, definition string
		require.NoError(t, rows.Scan(&name, &definition))
		schema[name] = definition
	}
	require.NoError(t, rows.Err())

	return schema
}

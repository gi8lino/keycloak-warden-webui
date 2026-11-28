-- One-time, offline upgrade from the unversioned Web UI schema to version 1.
-- Run with sqlite3 -bail against a backed-up Web UI database, not Warden's database.
-- Keep this script outside the embedded migrations directory.

PRAGMA foreign_keys = ON;
BEGIN IMMEDIATE;

-- Initial Web UI account and session schema.
CREATE TABLE IF NOT EXISTS sessions (
    token_hash TEXT PRIMARY KEY,
    username TEXT NOT NULL,
    is_local INTEGER NOT NULL CHECK (is_local IN (0, 1)),
    expires_at INTEGER NOT NULL
);

CREATE INDEX IF NOT EXISTS sessions_expires_at ON sessions(expires_at);

CREATE TABLE IF NOT EXISTS local_users (
    id INTEGER PRIMARY KEY,
    username TEXT NOT NULL UNIQUE,
    password_hash TEXT NOT NULL,
    enabled INTEGER NOT NULL DEFAULT 1 CHECK (enabled IN (0, 1))
);

CREATE TABLE IF NOT EXISTS user_themes (
    username TEXT PRIMARY KEY REFERENCES local_users(username) ON DELETE CASCADE,
    theme TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS identity_links (
    issuer TEXT NOT NULL,
    subject TEXT NOT NULL,
    username TEXT NOT NULL REFERENCES local_users(username),
    PRIMARY KEY (issuer, subject)
);

CREATE TABLE IF NOT EXISTS pending_identities (
    issuer TEXT NOT NULL,
    subject TEXT NOT NULL,
    PRIMARY KEY (issuer, subject)
);

CREATE TRIGGER IF NOT EXISTS clear_pending_identity
AFTER INSERT ON identity_links
BEGIN
    DELETE FROM pending_identities
    WHERE issuer = NEW.issuer AND subject = NEW.subject;
END;

CREATE TABLE IF NOT EXISTS session_links (
    token_hash TEXT PRIMARY KEY REFERENCES sessions(token_hash) ON DELETE CASCADE,
    issuer TEXT NOT NULL,
    subject TEXT NOT NULL,
    FOREIGN KEY (issuer, subject) REFERENCES identity_links(issuer, subject) ON DELETE CASCADE
);

CREATE TABLE IF NOT EXISTS schema_migrations (
    version INTEGER PRIMARY KEY,
    applied_at INTEGER NOT NULL
);

-- Reject an already-versioned or incompatible database before recording the version.
-- The expected definitions are frozen to 0001_initial.sql, including constraints.
CREATE TEMP TABLE upgrade_checks (
    unversioned INTEGER NOT NULL CONSTRAINT database_must_be_unversioned CHECK (unversioned = 1),
    schema_matches INTEGER NOT NULL CONSTRAINT initial_schema_must_match CHECK (schema_matches = 1),
    foreign_keys_valid INTEGER NOT NULL CONSTRAINT no_foreign_key_violations CHECK (foreign_keys_valid = 1)
);

WITH RECURSIVE expected(type, name, definition) AS (
    VALUES
        ('index', 'sessions_expires_at', 'CREATE INDEX sessions_expires_at ON sessions(expires_at)'),
        ('table', 'identity_links', 'CREATE TABLE identity_links ( issuer TEXT NOT NULL, subject TEXT NOT NULL, username TEXT NOT NULL REFERENCES local_users(username), PRIMARY KEY (issuer, subject) )'),
        ('table', 'local_users', 'CREATE TABLE local_users ( id INTEGER PRIMARY KEY, username TEXT NOT NULL UNIQUE, password_hash TEXT NOT NULL, enabled INTEGER NOT NULL DEFAULT 1 CHECK (enabled IN (0, 1)) )'),
        ('table', 'pending_identities', 'CREATE TABLE pending_identities ( issuer TEXT NOT NULL, subject TEXT NOT NULL, PRIMARY KEY (issuer, subject) )'),
        ('table', 'schema_migrations', 'CREATE TABLE schema_migrations ( version INTEGER PRIMARY KEY, applied_at INTEGER NOT NULL )'),
        ('table', 'session_links', 'CREATE TABLE session_links ( token_hash TEXT PRIMARY KEY REFERENCES sessions(token_hash) ON DELETE CASCADE, issuer TEXT NOT NULL, subject TEXT NOT NULL, FOREIGN KEY (issuer, subject) REFERENCES identity_links(issuer, subject) ON DELETE CASCADE )'),
        ('table', 'sessions', 'CREATE TABLE sessions ( token_hash TEXT PRIMARY KEY, username TEXT NOT NULL, is_local INTEGER NOT NULL CHECK (is_local IN (0, 1)), expires_at INTEGER NOT NULL )'),
        ('table', 'user_themes', 'CREATE TABLE user_themes ( username TEXT PRIMARY KEY REFERENCES local_users(username) ON DELETE CASCADE, theme TEXT NOT NULL )'),
        ('trigger', 'clear_pending_identity', 'CREATE TRIGGER clear_pending_identity AFTER INSERT ON identity_links BEGIN DELETE FROM pending_identities WHERE issuer = NEW.issuer AND subject = NEW.subject; END')
), definitions(type, name, definition) AS (
    SELECT type, name,
        trim(replace(replace(replace(sql, char(9), ' '), char(10), ' '), char(13), ' '))
    FROM main.sqlite_schema
    WHERE sql IS NOT NULL
      AND name NOT GLOB 'sqlite_*'
    UNION ALL
    SELECT type, name, replace(definition, '  ', ' ')
    FROM definitions
    WHERE instr(definition, '  ') > 0
), actual AS (
    SELECT type, name, definition
    FROM definitions
    WHERE instr(definition, '  ') = 0
), missing AS (
    SELECT * FROM expected
    EXCEPT
    SELECT * FROM actual
), unexpected AS (
    SELECT * FROM actual
    EXCEPT
    SELECT * FROM expected
)
INSERT OR ROLLBACK INTO upgrade_checks
SELECT
    NOT EXISTS (SELECT 1 FROM schema_migrations),
    NOT EXISTS (SELECT 1 FROM missing) AND NOT EXISTS (SELECT 1 FROM unexpected),
    NOT EXISTS (SELECT 1 FROM pragma_foreign_key_check);

INSERT INTO schema_migrations (version, applied_at)
VALUES (1, unixepoch());

DROP TABLE upgrade_checks;
COMMIT;

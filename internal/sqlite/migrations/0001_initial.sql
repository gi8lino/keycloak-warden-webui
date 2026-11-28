-- Initial Web UI account and session schema.
CREATE TABLE sessions (
    token_hash TEXT PRIMARY KEY,
    username TEXT NOT NULL,
    is_local INTEGER NOT NULL CHECK (is_local IN (0, 1)),
    expires_at INTEGER NOT NULL
);

CREATE INDEX sessions_expires_at ON sessions(expires_at);

CREATE TABLE local_users (
    id INTEGER PRIMARY KEY,
    username TEXT NOT NULL UNIQUE,
    password_hash TEXT NOT NULL,
    enabled INTEGER NOT NULL DEFAULT 1 CHECK (enabled IN (0, 1))
);

CREATE TABLE user_themes (
    username TEXT PRIMARY KEY REFERENCES local_users(username) ON DELETE CASCADE,
    theme TEXT NOT NULL
);

CREATE TABLE identity_links (
    issuer TEXT NOT NULL,
    subject TEXT NOT NULL,
    username TEXT NOT NULL REFERENCES local_users(username),
    PRIMARY KEY (issuer, subject)
);

CREATE TABLE pending_identities (
    issuer TEXT NOT NULL,
    subject TEXT NOT NULL,
    PRIMARY KEY (issuer, subject)
);

CREATE TRIGGER clear_pending_identity
AFTER INSERT ON identity_links
BEGIN
    DELETE FROM pending_identities
    WHERE issuer = NEW.issuer AND subject = NEW.subject;
END;

CREATE TABLE session_links (
    token_hash TEXT PRIMARY KEY REFERENCES sessions(token_hash) ON DELETE CASCADE,
    issuer TEXT NOT NULL,
    subject TEXT NOT NULL,
    FOREIGN KEY (issuer, subject) REFERENCES identity_links(issuer, subject) ON DELETE CASCADE
);

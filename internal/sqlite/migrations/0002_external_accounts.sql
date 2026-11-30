-- Separate account identity from optional local password credentials.
CREATE TABLE local_credentials (
    username TEXT PRIMARY KEY REFERENCES local_users(username) ON DELETE CASCADE,
    password_hash TEXT NOT NULL
);

INSERT INTO local_credentials (username, password_hash)
SELECT username, password_hash FROM local_users;

ALTER TABLE local_users DROP COLUMN password_hash;

-- An explicitly unlinked identity must not automatically regain access.
CREATE TABLE revoked_identities (
    issuer TEXT NOT NULL,
    subject TEXT NOT NULL,
    PRIMARY KEY (issuer, subject)
);

CREATE TRIGGER clear_revoked_identity
AFTER INSERT ON identity_links
BEGIN
    DELETE FROM revoked_identities
    WHERE issuer = NEW.issuer AND subject = NEW.subject;
END;

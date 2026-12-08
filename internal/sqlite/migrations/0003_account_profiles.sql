ALTER TABLE local_users ADD COLUMN email TEXT NOT NULL DEFAULT '';
ALTER TABLE local_users ADD COLUMN display_name TEXT NOT NULL DEFAULT '';
ALTER TABLE local_users ADD COLUMN display_name_override TEXT NOT NULL DEFAULT '';

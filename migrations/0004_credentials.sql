BEGIN;
CREATE TABLE user_credentials (
 username text PRIMARY KEY CHECK (username ~ '^[a-z0-9_]{3,32}$'),
 user_id text NOT NULL UNIQUE REFERENCES local_users(id) ON DELETE CASCADE,
 password_hash text NOT NULL
);
COMMIT;

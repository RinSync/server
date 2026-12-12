BEGIN;
CREATE TABLE user_sessions (
 token_hash bytea PRIMARY KEY CHECK (octet_length(token_hash)=32),
 user_id text NOT NULL REFERENCES local_users(id) ON DELETE CASCADE,
 created_at timestamptz NOT NULL DEFAULT now(),
 expires_at timestamptz NOT NULL,
 revoked_at timestamptz,
 CHECK (expires_at > created_at)
);
CREATE INDEX user_sessions_expiry ON user_sessions(expires_at);
COMMIT;

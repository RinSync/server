BEGIN;
CREATE TABLE application_tokens (
 token_hash bytea PRIMARY KEY CHECK (octet_length(token_hash)=32),
 application_id text NOT NULL REFERENCES applications(id) ON DELETE CASCADE,
 expires_at timestamptz NOT NULL,
 revoked_at timestamptz
);
CREATE INDEX application_tokens_app ON application_tokens(application_id);
COMMIT;

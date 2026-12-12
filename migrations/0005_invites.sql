BEGIN;
CREATE TABLE community_invites (
 token_hash bytea PRIMARY KEY CHECK (octet_length(token_hash)=32),
 community_id text NOT NULL REFERENCES communities(id) ON DELETE CASCADE,
 created_by text NOT NULL,
 expires_at timestamptz NOT NULL,
 remaining integer NOT NULL CHECK (remaining>=0),
 revoked boolean NOT NULL DEFAULT false
);
CREATE INDEX community_invites_expiry ON community_invites(expires_at);
COMMIT;

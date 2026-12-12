BEGIN;
CREATE TABLE media_uploads (
 id text PRIMARY KEY,
 owner_id text NOT NULL REFERENCES local_users(id),
 community_id text NOT NULL REFERENCES communities(id),
 filename text NOT NULL CHECK(octet_length(filename) BETWEEN 1 AND 255),
 content_type text NOT NULL,
 sha256 bytea NOT NULL CHECK(octet_length(sha256)=32),
 content bytea NOT NULL CHECK(octet_length(content) BETWEEN 1 AND 8388608),
 created_at timestamptz NOT NULL DEFAULT now(),
 expires_at timestamptz NOT NULL DEFAULT now()+interval '1 hour',
 message_id text REFERENCES messages(id),
 UNIQUE(message_id,id)
);
CREATE INDEX media_uploads_owner ON media_uploads(owner_id);
CREATE INDEX media_uploads_message ON media_uploads(message_id);
COMMIT;

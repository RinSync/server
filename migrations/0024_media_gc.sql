BEGIN;
CREATE TABLE media_gc (
 storage_key text PRIMARY KEY CHECK(storage_key ~ '^[a-f0-9]{32}$'),
 queued_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX media_expired_uploads ON media_uploads(expires_at) WHERE message_id IS NULL;
COMMIT;

BEGIN;
CREATE TABLE remote_installation_revocations (
 installation_id text PRIMARY KEY,
 origin text NOT NULL,
 application_id text NOT NULL REFERENCES applications(id),
 epoch bigint NOT NULL CHECK(epoch>0)
);
ALTER TABLE federation_outbox ADD COLUMN cancelled_at timestamptz;
COMMIT;

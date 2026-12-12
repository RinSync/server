BEGIN;
ALTER TABLE messages ADD COLUMN edited_at timestamptz;
ALTER TABLE messages ADD COLUMN deleted_at timestamptz;
CREATE TABLE bot_message_mutations (
 application_id text NOT NULL,
 request_id text NOT NULL,
 payload_hash bytea NOT NULL CHECK(octet_length(payload_hash)=32),
 message_id text NOT NULL REFERENCES messages(id),
 PRIMARY KEY(application_id,request_id)
);
COMMIT;

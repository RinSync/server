BEGIN;
ALTER TABLE messages ADD COLUMN bot_installation_id text REFERENCES app_installations(id);
ALTER TABLE messages ALTER COLUMN author_id DROP NOT NULL;
ALTER TABLE messages ADD CONSTRAINT message_author_kind CHECK ((author_id IS NOT NULL) <> (bot_installation_id IS NOT NULL));
CREATE TABLE bot_actions (
 application_id text NOT NULL,
 request_id text NOT NULL,
 payload_hash bytea NOT NULL CHECK (octet_length(payload_hash)=32),
 message_id text NOT NULL REFERENCES messages(id),
 PRIMARY KEY(application_id,request_id)
);
COMMIT;

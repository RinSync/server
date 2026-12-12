BEGIN;
ALTER TABLE federation_outbox ADD COLUMN stream_key text;
ALTER TABLE federation_outbox ADD COLUMN stream_sequence bigint;
ALTER TABLE federation_outbox ADD CONSTRAINT federation_stream_pair CHECK ((stream_key IS NULL AND stream_sequence IS NULL) OR (stream_key IS NOT NULL AND stream_sequence IS NOT NULL AND stream_sequence>0));
CREATE UNIQUE INDEX federation_stream_sequence ON federation_outbox(origin,audience,stream_key,stream_sequence) WHERE stream_key IS NOT NULL;
COMMIT;

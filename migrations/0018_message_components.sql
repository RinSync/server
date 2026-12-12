BEGIN;
ALTER TABLE messages ADD COLUMN components jsonb NOT NULL DEFAULT '[]' CHECK(jsonb_typeof(components)='array' AND jsonb_array_length(components)<=5);
ALTER TABLE command_interactions ADD COLUMN source_message_id text REFERENCES messages(id);
COMMIT;

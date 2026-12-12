BEGIN;
ALTER TABLE messages ADD COLUMN embeds jsonb NOT NULL DEFAULT '[]' CHECK(jsonb_typeof(embeds)='array' AND jsonb_array_length(embeds)<=10);
ALTER TABLE interaction_responses ADD COLUMN embeds jsonb NOT NULL DEFAULT '[]' CHECK(jsonb_typeof(embeds)='array' AND jsonb_array_length(embeds)<=10);
ALTER TABLE interaction_followups ADD COLUMN embeds jsonb NOT NULL DEFAULT '[]' CHECK(jsonb_typeof(embeds)='array' AND jsonb_array_length(embeds)<=10);
COMMIT;

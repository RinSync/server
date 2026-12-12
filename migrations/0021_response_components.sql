BEGIN;
ALTER TABLE interaction_responses ADD COLUMN components jsonb NOT NULL DEFAULT '[]' CHECK(jsonb_typeof(components)='array' AND jsonb_array_length(components)<=5);
ALTER TABLE interaction_followups ADD COLUMN components jsonb NOT NULL DEFAULT '[]' CHECK(jsonb_typeof(components)='array' AND jsonb_array_length(components)<=5);
ALTER TABLE command_interactions ADD COLUMN source_response_id text REFERENCES interaction_responses(interaction_id);
ALTER TABLE command_interactions ADD COLUMN source_followup_id text REFERENCES interaction_followups(id);
ALTER TABLE command_interactions ADD CONSTRAINT interaction_single_source CHECK(num_nonnulls(source_message_id,source_response_id,source_followup_id)<=1);
COMMIT;

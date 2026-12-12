BEGIN;
ALTER TABLE application_commands ADD COLUMN options jsonb NOT NULL DEFAULT '[]' CHECK(jsonb_typeof(options)='array');
ALTER TABLE installation_commands ADD COLUMN options jsonb NOT NULL DEFAULT '[]' CHECK(jsonb_typeof(options)='array');
ALTER TABLE command_interactions ADD COLUMN arguments jsonb NOT NULL DEFAULT '{}' CHECK(jsonb_typeof(arguments)='object');
COMMIT;

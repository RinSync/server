BEGIN;
CREATE TABLE interaction_modals (
 interaction_id text PRIMARY KEY REFERENCES command_interactions(id),
 definition jsonb NOT NULL CHECK(jsonb_typeof(definition)='object'),
 expires_at timestamptz NOT NULL,
 submission_id text UNIQUE REFERENCES command_interactions(id),
 submitted_at timestamptz,
 CHECK((submission_id IS NULL)=(submitted_at IS NULL))
);
COMMIT;

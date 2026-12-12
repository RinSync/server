BEGIN;
ALTER TABLE interaction_responses DROP CONSTRAINT interaction_responses_state_check;
ALTER TABLE interaction_responses ADD CONSTRAINT interaction_responses_state_check CHECK(state IN ('deferred','responded','deleted'));
ALTER TABLE interaction_responses DROP CONSTRAINT interaction_responses_check;
ALTER TABLE interaction_responses ADD CONSTRAINT interaction_response_body_state CHECK((state IN ('deferred','deleted') AND body='') OR (state='responded' AND octet_length(body)>0));
CREATE TABLE interaction_followups (
 id text PRIMARY KEY,
 interaction_id text NOT NULL REFERENCES interaction_responses(interaction_id),
 ephemeral boolean NOT NULL,
 body text NOT NULL CHECK(octet_length(body) BETWEEN 1 AND 16384),
 created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX interaction_followups_order ON interaction_followups(interaction_id,created_at,id);
COMMIT;

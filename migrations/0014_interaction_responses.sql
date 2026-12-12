BEGIN;
CREATE TABLE interaction_responses (
 interaction_id text PRIMARY KEY REFERENCES command_interactions(id),
 state text NOT NULL CHECK(state IN ('deferred','responded')),
 ephemeral boolean NOT NULL,
 body text NOT NULL DEFAULT '' CHECK(octet_length(body)<=16384),
 updated_at timestamptz NOT NULL DEFAULT now(),
 CHECK((state='deferred' AND body='') OR (state='responded' AND octet_length(body)>0))
);
CREATE TABLE interaction_response_requests (
 application_id text NOT NULL,
 request_id text NOT NULL,
 payload_hash bytea NOT NULL CHECK(octet_length(payload_hash)=32),
 PRIMARY KEY(application_id,request_id)
);
COMMIT;

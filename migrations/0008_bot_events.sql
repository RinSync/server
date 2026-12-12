BEGIN;
CREATE TABLE bot_events (
 origin text NOT NULL,
 event_id text NOT NULL,
 application_id text NOT NULL REFERENCES applications(id),
 body jsonb NOT NULL,
 received_at timestamptz NOT NULL DEFAULT now(),
 acknowledged_at timestamptz,
 PRIMARY KEY(origin,event_id)
);
CREATE INDEX bot_events_pending ON bot_events(application_id,received_at,event_id) WHERE acknowledged_at IS NULL;
COMMIT;

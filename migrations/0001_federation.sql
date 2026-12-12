BEGIN;
CREATE TABLE federation_inbox (
 origin text NOT NULL,
 event_id text NOT NULL,
 audience text NOT NULL,
 body bytea NOT NULL CHECK (octet_length(body) BETWEEN 1 AND 1048576),
 received_at timestamptz NOT NULL DEFAULT now(),
 processed_at timestamptz,
 PRIMARY KEY (origin, event_id)
);
CREATE TABLE federation_nonces (
 origin text NOT NULL,
 nonce text NOT NULL,
 expires_at timestamptz NOT NULL,
 PRIMARY KEY (origin, nonce)
);
CREATE INDEX federation_nonce_expiry ON federation_nonces(expires_at);
CREATE TABLE federation_outbox (
 origin text NOT NULL,
 event_id text NOT NULL,
 audience text NOT NULL,
 body bytea NOT NULL CHECK (octet_length(body) BETWEEN 1 AND 1048576),
 attempts integer NOT NULL DEFAULT 0 CHECK (attempts >= 0),
 next_attempt_at timestamptz NOT NULL DEFAULT now(),
 delivered_at timestamptz,
 PRIMARY KEY (origin,event_id,audience)
);
CREATE INDEX federation_outbox_pending ON federation_outbox(next_attempt_at) WHERE delivered_at IS NULL;
CREATE TABLE app_installations (
 id text PRIMARY KEY,
 community text NOT NULL,
 application text NOT NULL,
 epoch bigint NOT NULL DEFAULT 1 CHECK (epoch > 0),
 revoked boolean NOT NULL DEFAULT false
);
CREATE TABLE app_installation_scopes (
 installation_id text NOT NULL REFERENCES app_installations(id) ON DELETE CASCADE,
 scope text NOT NULL CHECK (scope IN ('messages.read','messages.write','commands.receive','voice.connect')),
 PRIMARY KEY (installation_id,scope)
);
COMMIT;

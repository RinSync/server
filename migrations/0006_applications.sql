BEGIN;
CREATE TABLE applications (
 id text PRIMARY KEY,
 owner_id text NOT NULL REFERENCES local_users(id),
 name text NOT NULL CHECK (octet_length(name) BETWEEN 1 AND 128),
 created_at timestamptz NOT NULL DEFAULT now(),
 disabled boolean NOT NULL DEFAULT false
);
CREATE TABLE application_scopes (
 application_id text NOT NULL REFERENCES applications(id) ON DELETE CASCADE,
 scope text NOT NULL CHECK (scope IN ('messages.read','messages.write','commands.receive','voice.connect')),
 PRIMARY KEY(application_id,scope)
);
CREATE UNIQUE INDEX app_installations_active_pair ON app_installations(community,application) WHERE NOT revoked;
COMMIT;

BEGIN;
CREATE TABLE application_commands (
 application_id text NOT NULL REFERENCES applications(id) ON DELETE CASCADE,
 name text NOT NULL CHECK(name ~ '^[a-z0-9_-]{1,32}$'),
 description text NOT NULL CHECK(octet_length(description) BETWEEN 1 AND 256),
 PRIMARY KEY(application_id,name)
);
CREATE TABLE installation_commands (
 installation_id text NOT NULL REFERENCES app_installations(id) ON DELETE CASCADE,
 name text NOT NULL CHECK(name ~ '^[a-z0-9_-]{1,32}$'),
 description text NOT NULL CHECK(octet_length(description) BETWEEN 1 AND 256),
 PRIMARY KEY(installation_id,name)
);
CREATE TABLE command_interactions (
 id text PRIMARY KEY,
 installation_id text NOT NULL REFERENCES app_installations(id),
 community_id text NOT NULL,
 channel_id text NOT NULL,
 actor_id text NOT NULL,
 command_name text NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now(),
 FOREIGN KEY(community_id,channel_id) REFERENCES channels(community_id,id)
);
COMMIT;

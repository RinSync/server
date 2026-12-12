BEGIN;
CREATE TABLE local_users (
 id text PRIMARY KEY,
 display_name text NOT NULL CHECK (char_length(display_name) BETWEEN 1 AND 128),
 created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE communities (
 id text PRIMARY KEY,
 name text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 128),
 owner_id text NOT NULL REFERENCES local_users(id),
 created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE community_members (
 community_id text NOT NULL REFERENCES communities(id),
 user_id text NOT NULL,
 role text NOT NULL CHECK (role IN ('owner','admin','member')),
 PRIMARY KEY (community_id,user_id)
);
CREATE TABLE channels (
 id text PRIMARY KEY,
 community_id text NOT NULL REFERENCES communities(id),
 name text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 100),
 UNIQUE (community_id,id)
);
CREATE TABLE messages (
 id text PRIMARY KEY,
 community_id text NOT NULL,
 channel_id text NOT NULL,
 author_id text NOT NULL,
 body text NOT NULL CHECK (octet_length(body) BETWEEN 1 AND 16384),
 created_at timestamptz NOT NULL DEFAULT now(),
 FOREIGN KEY (community_id,channel_id) REFERENCES channels(community_id,id),
 FOREIGN KEY (community_id,author_id) REFERENCES community_members(community_id,user_id)
);
CREATE INDEX messages_channel_order ON messages(channel_id,created_at,id);
COMMIT;

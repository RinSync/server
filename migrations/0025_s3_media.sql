BEGIN;
ALTER TABLE media_uploads DROP CONSTRAINT media_storage_location;
ALTER TABLE media_uploads ADD CONSTRAINT media_storage_location CHECK(
 (storage_backend='postgres' AND storage_key IS NULL AND content IS NOT NULL AND octet_length(content)=size_bytes)
 OR (storage_backend IN ('filesystem','s3') AND storage_key IS NOT NULL AND storage_key ~ '^[a-f0-9]{32}$' AND content IS NULL)
);
ALTER TABLE media_gc ADD COLUMN storage_backend text NOT NULL DEFAULT 'filesystem' CHECK(storage_backend IN ('filesystem','s3'));
ALTER TABLE media_gc DROP CONSTRAINT media_gc_pkey;
ALTER TABLE media_gc ADD PRIMARY KEY(storage_backend,storage_key);
COMMIT;

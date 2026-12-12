BEGIN;
ALTER TABLE media_uploads ADD COLUMN storage_backend text NOT NULL DEFAULT 'postgres';
ALTER TABLE media_uploads ADD COLUMN storage_key text;
ALTER TABLE media_uploads ADD COLUMN size_bytes bigint;
UPDATE media_uploads SET size_bytes=octet_length(content);
ALTER TABLE media_uploads ALTER COLUMN size_bytes SET NOT NULL;
ALTER TABLE media_uploads ALTER COLUMN content DROP NOT NULL;
ALTER TABLE media_uploads ADD CONSTRAINT media_size_range CHECK(size_bytes BETWEEN 1 AND 8388608);
ALTER TABLE media_uploads ADD CONSTRAINT media_storage_location CHECK(
 (storage_backend='postgres' AND storage_key IS NULL AND content IS NOT NULL AND octet_length(content)=size_bytes)
 OR (storage_backend='filesystem' AND storage_key IS NOT NULL AND storage_key ~ '^[a-f0-9]{32}$' AND content IS NULL)
);
CREATE UNIQUE INDEX media_storage_key_unique ON media_uploads(storage_backend,storage_key) WHERE storage_key IS NOT NULL;
COMMIT;

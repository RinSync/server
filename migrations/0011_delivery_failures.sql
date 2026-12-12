BEGIN;
ALTER TABLE federation_outbox ADD COLUMN failed_at timestamptz;
ALTER TABLE federation_outbox ADD COLUMN failure_status integer CHECK(failure_status BETWEEN 400 AND 499);
CREATE INDEX federation_outbox_active ON federation_outbox(origin,next_attempt_at) WHERE delivered_at IS NULL AND cancelled_at IS NULL AND failed_at IS NULL;
COMMIT;

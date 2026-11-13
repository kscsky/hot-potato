ALTER TABLE turns
    ADD COLUMN IF NOT EXISTS pending_retry jsonb;

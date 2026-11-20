ALTER TABLE runs
    ADD COLUMN IF NOT EXISTS failure_class text NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS failure_subtype text NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS failure_excerpt text NOT NULL DEFAULT '';

ALTER TABLE runtimes
    ADD COLUMN IF NOT EXISTS sandbox_kind text NOT NULL DEFAULT '';
ALTER TABLE runtimes
    ADD COLUMN IF NOT EXISTS sandbox_ref text NOT NULL DEFAULT '';

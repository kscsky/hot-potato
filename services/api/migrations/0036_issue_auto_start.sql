ALTER TABLE issues
    ADD COLUMN IF NOT EXISTS auto_start boolean NOT NULL DEFAULT false;

ALTER TABLE handoffs
    ADD COLUMN IF NOT EXISTS code_accepted_at timestamptz,
    ADD COLUMN IF NOT EXISTS code_accepted_by uuid REFERENCES users(id) ON DELETE SET NULL;

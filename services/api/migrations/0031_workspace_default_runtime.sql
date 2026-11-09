ALTER TABLE workspaces
    ADD COLUMN IF NOT EXISTS default_runtime_id uuid REFERENCES runtimes(id) ON DELETE SET NULL;

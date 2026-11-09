ALTER TABLE runtimes
    ADD COLUMN IF NOT EXISTS adapter_versions jsonb NOT NULL DEFAULT '{}'::jsonb,
    ADD COLUMN IF NOT EXISTS disabled_adapters text[] NOT NULL DEFAULT '{}';

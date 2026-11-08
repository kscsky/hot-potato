ALTER TABLE organization_subscriptions
    ADD COLUMN provider text NOT NULL DEFAULT 'custom',
    ADD COLUMN external_customer_id text NOT NULL DEFAULT '',
    ADD COLUMN grace_until timestamptz;

CREATE INDEX IF NOT EXISTS organization_subscriptions_external_idx
    ON organization_subscriptions (provider, external_id)
    WHERE external_id <> '';
CREATE INDEX IF NOT EXISTS organization_subscriptions_customer_idx
    ON organization_subscriptions (provider, external_customer_id)
    WHERE external_customer_id <> '';

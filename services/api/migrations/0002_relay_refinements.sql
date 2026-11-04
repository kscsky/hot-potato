-- An agent turn may be created without a holder; it then waits with no_agent.
ALTER TABLE turns ALTER COLUMN holder_id DROP NOT NULL;
ALTER TABLE turns
    ADD CONSTRAINT turns_holder_required
    CHECK (holder_id IS NOT NULL OR holder_kind = 'agent');

-- Deterministic activity order even when rows share a transaction timestamp.
ALTER TABLE activities ADD COLUMN seq bigserial;
CREATE UNIQUE INDEX activities_seq_key ON activities (seq);

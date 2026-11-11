ALTER TABLE issues
    ADD COLUMN IF NOT EXISTS clarification jsonb;

ALTER TABLE agent_invocations
    DROP CONSTRAINT IF EXISTS agent_invocations_intent_check;
ALTER TABLE agent_invocations
    ADD CONSTRAINT agent_invocations_intent_check
    CHECK (intent = ANY (ARRAY['answer', 'promote_turn', 'create_issue', 'clarify']));

ALTER TABLE agent_invocations
    DROP CONSTRAINT IF EXISTS agent_invocations_source_check;
ALTER TABLE agent_invocations
    ADD CONSTRAINT agent_invocations_source_check
    CHECK (source = ANY (ARRAY['comment', 'webhook', 'slack', 'telegram', 'lark', 'chat', 'clarify']));

ALTER TABLE agent_invocations
    ADD COLUMN intent text NOT NULL DEFAULT 'answer'
        CHECK (intent IN ('answer', 'promote_turn', 'create_issue')),
    ADD COLUMN promoted_turn_id uuid REFERENCES turns(id) ON DELETE SET NULL,
    ADD COLUMN promoted_issue_id uuid REFERENCES issues(id) ON DELETE SET NULL,
    ADD COLUMN promotion_status text NOT NULL DEFAULT 'none'
        CHECK (promotion_status IN ('none', 'pending', 'applied', 'rejected')),
    ADD COLUMN promotion_error text,
    ADD COLUMN promoted_by uuid REFERENCES users(id) ON DELETE SET NULL,
    ADD COLUMN result jsonb;

CREATE UNIQUE INDEX IF NOT EXISTS agent_invocations_turn_idx
    ON agent_invocations (promoted_turn_id)
    WHERE promoted_turn_id IS NOT NULL;

ALTER TABLE trigger_endpoints
    ADD COLUMN intent text NOT NULL DEFAULT 'answer'
        CHECK (intent IN ('answer', 'promote_turn', 'create_issue')),
    ADD COLUMN playbook_id uuid REFERENCES playbooks(id) ON DELETE SET NULL,
    ADD COLUMN project_id uuid REFERENCES projects(id) ON DELETE SET NULL;

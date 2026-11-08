ALTER TABLE agent_invocations
    ADD COLUMN promotion_playbook_id uuid REFERENCES playbooks(id) ON DELETE SET NULL,
    ADD COLUMN promotion_project_id uuid REFERENCES projects(id) ON DELETE SET NULL;

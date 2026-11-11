CREATE TABLE IF NOT EXISTS turn_clarifications (
    turn_id uuid PRIMARY KEY REFERENCES turns(id) ON DELETE CASCADE,
    issue_id uuid NOT NULL REFERENCES issues(id) ON DELETE CASCADE,
    workspace_id uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    session jsonb NOT NULL,
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS turn_clarifications_issue_idx
    ON turn_clarifications (issue_id, updated_at DESC);

INSERT INTO turn_clarifications (turn_id, issue_id, workspace_id, session, updated_at)
SELECT (i.clarification->>'turn_id')::uuid, i.id, i.workspace_id, i.clarification, i.updated_at
FROM issues i
WHERE i.clarification IS NOT NULL
  AND i.clarification->>'turn_id' ~ '^[0-9a-fA-F-]{36}$'
  AND EXISTS (
      SELECT 1 FROM turns t WHERE t.id = (i.clarification->>'turn_id')::uuid
  )
ON CONFLICT (turn_id) DO NOTHING;

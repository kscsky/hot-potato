ALTER TABLE memberships DROP CONSTRAINT IF EXISTS memberships_role_check;
ALTER TABLE memberships ADD CONSTRAINT memberships_role_check
    CHECK (role IN ('owner', 'admin', 'member', 'viewer'));

ALTER TABLE workspace_invitations DROP CONSTRAINT IF EXISTS workspace_invitations_role_check;
ALTER TABLE workspace_invitations ADD CONSTRAINT workspace_invitations_role_check
    CHECK (role IN ('admin', 'member', 'viewer'));

ALTER TABLE agents ADD COLUMN IF NOT EXISTS owner_user_id uuid;
UPDATE agents
SET owner_user_id = created_by
WHERE owner_user_id IS NULL AND created_by IS NOT NULL;

ALTER TABLE agents DROP CONSTRAINT IF EXISTS agents_owner_user_id_fkey;
ALTER TABLE agents ADD CONSTRAINT agents_owner_user_id_fkey
    FOREIGN KEY (owner_user_id) REFERENCES users(id) ON DELETE SET NULL;

CREATE INDEX IF NOT EXISTS agents_owner_idx ON agents (owner_user_id);

-- Account lifecycle: email verification, password reset, invitations, and
-- account deletion that preserves other members' work.

ALTER TABLE users ADD COLUMN email_verified_at timestamptz;
-- Grandfather accounts that existed before verification was enforced.
UPDATE users SET email_verified_at = now();

CREATE TABLE email_verification_tokens (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id    uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token_hash text NOT NULL UNIQUE,
    expires_at timestamptz NOT NULL,
    used_at    timestamptz,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX email_verification_tokens_user_idx ON email_verification_tokens (user_id);

CREATE TABLE password_reset_tokens (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id    uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token_hash text NOT NULL UNIQUE,
    expires_at timestamptz NOT NULL,
    used_at    timestamptz,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX password_reset_tokens_user_idx ON password_reset_tokens (user_id);

CREATE TABLE workspace_invitations (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    email        text NOT NULL,
    role         text NOT NULL CHECK (role IN ('admin', 'member')),
    invited_by   uuid REFERENCES users(id) ON DELETE SET NULL,
    token_hash   text NOT NULL UNIQUE,
    expires_at   timestamptz NOT NULL,
    accepted_at  timestamptz,
    accepted_by  uuid REFERENCES users(id) ON DELETE SET NULL,
    revoked_at   timestamptz,
    created_at   timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX workspace_invitations_workspace_idx ON workspace_invitations (workspace_id, created_at DESC);
CREATE UNIQUE INDEX workspace_invitations_pending_key
    ON workspace_invitations (workspace_id, lower(email))
    WHERE accepted_at IS NULL AND revoked_at IS NULL;

-- Deleting an account must not delete a workspace that other members still use,
-- so creator references become nullable and detach on account deletion.
ALTER TABLE workspaces ALTER COLUMN created_by DROP NOT NULL;
ALTER TABLE workspaces DROP CONSTRAINT IF EXISTS workspaces_created_by_fkey;
ALTER TABLE workspaces ADD CONSTRAINT workspaces_created_by_fkey
    FOREIGN KEY (created_by) REFERENCES users(id) ON DELETE SET NULL;

ALTER TABLE issues ALTER COLUMN created_by DROP NOT NULL;
ALTER TABLE issues DROP CONSTRAINT IF EXISTS issues_created_by_fkey;
ALTER TABLE issues ADD CONSTRAINT issues_created_by_fkey
    FOREIGN KEY (created_by) REFERENCES users(id) ON DELETE SET NULL;

ALTER TABLE agents ALTER COLUMN created_by DROP NOT NULL;
ALTER TABLE agents DROP CONSTRAINT IF EXISTS agents_created_by_fkey;
ALTER TABLE agents ADD CONSTRAINT agents_created_by_fkey
    FOREIGN KEY (created_by) REFERENCES users(id) ON DELETE SET NULL;

ALTER TABLE runtimes ALTER COLUMN created_by DROP NOT NULL;
ALTER TABLE runtimes DROP CONSTRAINT IF EXISTS runtimes_created_by_fkey;
ALTER TABLE runtimes ADD CONSTRAINT runtimes_created_by_fkey
    FOREIGN KEY (created_by) REFERENCES users(id) ON DELETE SET NULL;

ALTER TABLE handoffs DROP CONSTRAINT IF EXISTS handoffs_accepted_by_fkey;
ALTER TABLE handoffs ADD CONSTRAINT handoffs_accepted_by_fkey
    FOREIGN KEY (accepted_by) REFERENCES users(id) ON DELETE SET NULL;

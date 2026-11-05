CREATE TABLE squads (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    name         text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 80),
    description  text NOT NULL DEFAULT '',
    created_by   uuid NOT NULL REFERENCES users(id),
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now(),
    deleted_at   timestamptz
);
CREATE INDEX squads_workspace_idx ON squads (workspace_id, created_at DESC);

CREATE TABLE squad_members (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    squad_id   uuid NOT NULL REFERENCES squads(id) ON DELETE CASCADE,
    user_id    uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    agent_id   uuid REFERENCES agents(id) ON DELETE SET NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (squad_id, user_id)
);

CREATE TABLE playbooks (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    squad_id     uuid REFERENCES squads(id) ON DELETE SET NULL,
    name         text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 80),
    description  text NOT NULL DEFAULT '',
    knowledge_disabled boolean NOT NULL DEFAULT false,
    created_by   uuid NOT NULL REFERENCES users(id),
    version      integer NOT NULL DEFAULT 1,
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now(),
    deleted_at   timestamptz
);
CREATE INDEX playbooks_workspace_idx ON playbooks (workspace_id, created_at DESC);

CREATE TABLE playbook_steps (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    playbook_id uuid NOT NULL REFERENCES playbooks(id) ON DELETE CASCADE,
    position    integer NOT NULL CHECK (position > 0),
    title       text NOT NULL CHECK (char_length(title) BETWEEN 1 AND 120),
    brief       text NOT NULL DEFAULT '',
    assignee_kind text NOT NULL CHECK (assignee_kind IN ('squad_member', 'agent', 'user')),
    assignee_id   uuid NOT NULL,
    UNIQUE (playbook_id, position)
);

ALTER TABLE issues ADD COLUMN squad_id uuid REFERENCES squads(id) ON DELETE SET NULL;
ALTER TABLE issues ADD COLUMN playbook_id uuid REFERENCES playbooks(id) ON DELETE SET NULL;
ALTER TABLE issues ADD COLUMN playbook_version integer;

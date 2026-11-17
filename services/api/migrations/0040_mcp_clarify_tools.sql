-- MCP clarify tool permissions: per-server allowlist of tools exposed during
-- clarify/precheck invocations, and richer probe results (name + description).

ALTER TABLE mcp_servers
    ADD COLUMN IF NOT EXISTS clarify_tools jsonb NOT NULL DEFAULT '[]'::jsonb;

-- Probe results used to be a plain string array; upgrade to
-- [{name, description}] so the UI can show what each tool does.
UPDATE mcp_servers
SET tools = COALESCE((
    SELECT jsonb_agg(
        CASE WHEN jsonb_typeof(elem) = 'string'
             THEN jsonb_build_object('name', elem #>> '{}', 'description', '')
             ELSE elem
        END
    )
    FROM jsonb_array_elements(tools) elem
), '[]'::jsonb)
WHERE jsonb_typeof(tools) = 'array';

UPDATE mcp_probe_jobs
SET tools = COALESCE((
    SELECT jsonb_agg(
        CASE WHEN jsonb_typeof(elem) = 'string'
             THEN jsonb_build_object('name', elem #>> '{}', 'description', '')
             ELSE elem
        END
    )
    FROM jsonb_array_elements(tools) elem
), '[]'::jsonb)
WHERE jsonb_typeof(tools) = 'array';

package store

import (
	"context"
	"encoding/json"

	"github.com/jackc/pgx/v5"

	"hotpotato/api/internal/domain"
)

const mcpServerColumns = `
	s.id::text, s.workspace_id::text, s.name, s.transport, s.command, s.url,
	s.env_keys, s.headers_keys, s.enabled, s.status, s.status_detail, s.tools,
	s.clarify_tools,
	s.last_probe_at, s.last_ok_at, COALESCE(s.created_by::text, ''),
	s.created_at, s.updated_at, s.archived_at,
	COALESCE((
		SELECT jsonb_agg(jsonb_build_object(
			'agent_id', a.id::text,
			'agent_name', a.name,
			'adapter_id', a.adapter_id,
			'runtime_name', COALESCE(r.name, ''),
			'runtime_mcp', COALESCE(r.capabilities->>'mcp', 'false')::boolean
		) ORDER BY a.name)
		FROM agent_mcp_servers am
		JOIN agents a ON a.id = am.agent_id AND a.deleted_at IS NULL
		LEFT JOIN runtimes r ON r.id = a.runtime_id
		WHERE am.mcp_server_id = s.id
	), '[]'::jsonb)
`

type mcpBindingRow struct {
	AgentID     string `json:"agent_id"`
	AgentName   string `json:"agent_name"`
	AdapterID   string `json:"adapter_id"`
	RuntimeName string `json:"runtime_name"`
	RuntimeMCP  bool   `json:"runtime_mcp"`
}

func scanMCPServer(row interface{ Scan(...any) error }) (domain.MCPServer, error) {
	var server domain.MCPServer
	var createdBy string
	var toolsRaw, clarifyRaw, bindingsRaw []byte
	err := row.Scan(
		&server.ID, &server.WorkspaceID, &server.Name, &server.Transport,
		&server.Command, &server.URL, &server.EnvKeys, &server.HeaderKeys,
		&server.Enabled, &server.Status, &server.StatusDetail, &toolsRaw,
		&clarifyRaw,
		&server.LastProbeAt, &server.LastOKAt, &createdBy,
		&server.CreatedAt, &server.UpdatedAt, &server.ArchivedAt, &bindingsRaw,
	)
	if err != nil {
		return domain.MCPServer{}, err
	}
	if createdBy != "" {
		server.CreatedBy = &createdBy
	}
	server.Tools = parseMCPTools(toolsRaw)
	server.ClarifyTools = []string{}
	if len(clarifyRaw) > 0 {
		_ = json.Unmarshal(clarifyRaw, &server.ClarifyTools)
	}
	bindings := []mcpBindingRow{}
	if len(bindingsRaw) > 0 {
		_ = json.Unmarshal(bindingsRaw, &bindings)
	}
	server.AgentBindings = make([]domain.MCPAgentBinding, 0, len(bindings))
	for _, binding := range bindings {
		server.AgentBindings = append(server.AgentBindings, domain.MCPAgentBinding{
			AgentID: binding.AgentID, AgentName: binding.AgentName,
			AdapterID: binding.AdapterID, RuntimeName: binding.RuntimeName,
			RuntimeMCP: binding.RuntimeMCP,
		})
	}
	return server, nil
}

// parseMCPTools tolerates both the legacy string array form and the current
// [{name, description}] form so older rows and older daemon reports still load.
func parseMCPTools(raw []byte) []domain.MCPTool {
	tools := []domain.MCPTool{}
	if len(raw) == 0 {
		return tools
	}
	var elements []json.RawMessage
	if err := json.Unmarshal(raw, &elements); err != nil {
		return tools
	}
	for _, element := range elements {
		var name string
		if err := json.Unmarshal(element, &name); err == nil {
			if name != "" {
				tools = append(tools, domain.MCPTool{Name: name})
			}
			continue
		}
		var tool domain.MCPTool
		if err := json.Unmarshal(element, &tool); err == nil && tool.Name != "" {
			tools = append(tools, tool)
		}
	}
	return tools
}

func (s *Store) CreateMCPServer(
	ctx context.Context, db DB,
	workspaceID, name, transport, command, url string,
	envCiphertext string, envKeys []string,
	headersCiphertext string, headerKeys []string,
	createdBy string,
) (domain.MCPServer, error) {
	var id string
	err := db.QueryRow(ctx, `
		INSERT INTO mcp_servers (
			workspace_id, name, transport, command, url,
			env_ciphertext, env_keys, headers_ciphertext, headers_keys, created_by
		)
		VALUES ($1::uuid, $2, $3, $4, $5, $6, $7, $8, $9, $10::uuid)
		RETURNING id::text
	`, workspaceID, name, transport, command, url,
		envCiphertext, envKeys, headersCiphertext, headerKeys, createdBy,
	).Scan(&id)
	if err != nil {
		return domain.MCPServer{}, err
	}
	return s.MCPServerByID(ctx, db, workspaceID, id)
}

func (s *Store) ListMCPServers(ctx context.Context, db DB, workspaceID string) ([]domain.MCPServer, error) {
	rows, err := db.Query(ctx, `
		SELECT `+mcpServerColumns+`
		FROM mcp_servers s
		WHERE s.workspace_id = $1::uuid AND s.archived_at IS NULL
		ORDER BY s.name ASC
	`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	servers := []domain.MCPServer{}
	for rows.Next() {
		server, err := scanMCPServer(rows)
		if err != nil {
			return nil, err
		}
		servers = append(servers, server)
	}
	return servers, rows.Err()
}

func (s *Store) MCPServerByID(ctx context.Context, db DB, workspaceID, serverID string) (domain.MCPServer, error) {
	return scanMCPServer(db.QueryRow(ctx, `
		SELECT `+mcpServerColumns+`
		FROM mcp_servers s
		WHERE s.id = $1::uuid AND s.workspace_id = $2::uuid
	`, serverID, workspaceID))
}

// MCPServerCiphertexts returns the raw env/headers ciphertext for a server.
// Only for owner/admin reveal paths.
func (s *Store) MCPServerCiphertexts(ctx context.Context, db DB, workspaceID, serverID string) (string, string, error) {
	var envCiphertext, headersCiphertext string
	err := db.QueryRow(ctx, `
		SELECT s.env_ciphertext, s.headers_ciphertext
		FROM mcp_servers s
		WHERE s.id = $1::uuid AND s.workspace_id = $2::uuid
	`, serverID, workspaceID).Scan(&envCiphertext, &headersCiphertext)
	return envCiphertext, headersCiphertext, err
}

func (s *Store) UpdateMCPServer(
	ctx context.Context, db DB,
	workspaceID, serverID, name, transport, command, url string,
	envCiphertext string, envKeys []string,
	headersCiphertext string, headerKeys []string,
) (domain.MCPServer, error) {
	var id string
	err := db.QueryRow(ctx, `
		UPDATE mcp_servers
		SET name = $3, transport = $4, command = $5, url = $6,
		    env_ciphertext = CASE WHEN $7 = '' THEN env_ciphertext ELSE $7 END,
		    env_keys = CASE WHEN $7 = '' THEN env_keys ELSE $8 END,
		    headers_ciphertext = CASE WHEN $9 = '' THEN headers_ciphertext ELSE $9 END,
		    headers_keys = CASE WHEN $9 = '' THEN headers_keys ELSE $10 END,
		    status = CASE WHEN $7 = '' AND $9 = '' THEN status ELSE 'unverified' END,
		    status_detail = CASE WHEN $7 = '' AND $9 = '' THEN status_detail ELSE '' END,
		    updated_at = now()
		WHERE id = $1::uuid AND workspace_id = $2::uuid AND archived_at IS NULL
		RETURNING id::text
	`, serverID, workspaceID, name, transport, command, url,
		envCiphertext, envKeys, headersCiphertext, headerKeys,
	).Scan(&id)
	if err != nil {
		return domain.MCPServer{}, err
	}
	return s.MCPServerByID(ctx, db, workspaceID, id)
}

func (s *Store) SetMCPServerEnabled(ctx context.Context, db DB, workspaceID, serverID string, enabled bool) (bool, error) {
	tag, err := db.Exec(ctx, `
		UPDATE mcp_servers
		SET enabled = $3, updated_at = now()
		WHERE id = $1::uuid AND workspace_id = $2::uuid AND archived_at IS NULL
	`, serverID, workspaceID, enabled)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

func (s *Store) SetMCPClarifyTools(ctx context.Context, db DB, workspaceID, serverID string, tools []string) error {
	payload, err := json.Marshal(tools)
	if err != nil {
		return err
	}
	tag, err := db.Exec(ctx, `
		UPDATE mcp_servers
		SET clarify_tools = $3::jsonb, updated_at = now()
		WHERE id = $1::uuid AND workspace_id = $2::uuid AND archived_at IS NULL
	`, serverID, workspaceID, string(payload))
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return nil
}

func (s *Store) ArchiveMCPServer(ctx context.Context, db DB, workspaceID, serverID string) (bool, error) {
	tag, err := db.Exec(ctx, `
		UPDATE mcp_servers
		SET archived_at = now(), updated_at = now()
		WHERE id = $1::uuid AND workspace_id = $2::uuid AND archived_at IS NULL
	`, serverID, workspaceID)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

func (s *Store) ReplaceMCPServerAgents(ctx context.Context, db DB, serverID string, agentIDs []string) error {
	if _, err := db.Exec(ctx, `
		DELETE FROM agent_mcp_servers WHERE mcp_server_id = $1::uuid
	`, serverID); err != nil {
		return err
	}
	for _, agentID := range agentIDs {
		if _, err := db.Exec(ctx, `
			INSERT INTO agent_mcp_servers (agent_id, mcp_server_id)
			VALUES ($1::uuid, $2::uuid)
			ON CONFLICT DO NOTHING
		`, agentID, serverID); err != nil {
			return err
		}
	}
	return nil
}

type mcpConfigRow struct {
	serverID          string
	name              string
	transport         string
	command           string
	url               string
	envCiphertext     string
	headersCiphertext string
	clarifyTools      []string
}

func (s *Store) agentMCPConfigRows(ctx context.Context, db DB, workspaceID, agentID string) ([]mcpConfigRow, error) {
	rows, err := db.Query(ctx, `
		SELECT s.id::text, s.name, s.transport, s.command, s.url,
		       s.env_ciphertext, s.headers_ciphertext, s.clarify_tools
		FROM agent_mcp_servers am
		JOIN mcp_servers s ON s.id = am.mcp_server_id
		WHERE am.agent_id = $1::uuid AND s.workspace_id = $2::uuid
		  AND s.archived_at IS NULL AND s.enabled
		ORDER BY s.name ASC
	`, agentID, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	configs := []mcpConfigRow{}
	for rows.Next() {
		var row mcpConfigRow
		var clarifyRaw []byte
		if err := rows.Scan(
			&row.serverID, &row.name, &row.transport, &row.command, &row.url,
			&row.envCiphertext, &row.headersCiphertext, &clarifyRaw,
		); err != nil {
			return nil, err
		}
		row.clarifyTools = []string{}
		if len(clarifyRaw) > 0 {
			_ = json.Unmarshal(clarifyRaw, &row.clarifyTools)
		}
		configs = append(configs, row)
	}
	return configs, rows.Err()
}

// AgentMCPConfigs returns the decrypted configs for an agent; the secretbox
// decrypt callback keeps ciphertext handling out of the store layer.
func (s *Store) AgentMCPConfigs(
	ctx context.Context, db DB, workspaceID, agentID string,
	decrypt func(string) (map[string]string, error),
) ([]domain.MCPResolvedConfig, error) {
	rows, err := s.agentMCPConfigRows(ctx, db, workspaceID, agentID)
	if err != nil {
		return nil, err
	}
	configs := make([]domain.MCPResolvedConfig, 0, len(rows))
	for _, row := range rows {
		config := domain.MCPResolvedConfig{
			ServerID: row.serverID, Name: row.name, Transport: row.transport,
			Command: row.command, URL: row.url,
			Env: map[string]string{}, Headers: map[string]string{},
			ClarifyTools: row.clarifyTools,
		}
		if row.envCiphertext != "" {
			env, err := decrypt(row.envCiphertext)
			if err != nil {
				return nil, err
			}
			config.Env = env
		}
		if row.headersCiphertext != "" {
			headers, err := decrypt(row.headersCiphertext)
			if err != nil {
				return nil, err
			}
			config.Headers = headers
		}
		configs = append(configs, config)
	}
	return configs, nil
}

func (s *Store) CreateMCPProbeJob(ctx context.Context, db DB, workspaceID, serverID string) (domain.MCPProbeJob, error) {
	var job domain.MCPProbeJob
	err := db.QueryRow(ctx, `
		INSERT INTO mcp_probe_jobs (workspace_id, mcp_server_id)
		VALUES ($1::uuid, $2::uuid)
		RETURNING id::text, workspace_id::text, mcp_server_id::text, status,
		          created_at
	`, workspaceID, serverID).Scan(
		&job.ID, &job.WorkspaceID, &job.MCPServerID, &job.Status, &job.CreatedAt,
	)
	return job, err
}

type MCPProbeClaim struct {
	Job               domain.MCPProbeJob
	Transport         string
	Command           string
	URL               string
	EnvCiphertext     string
	HeadersCiphertext string
}

// ClaimMCPProbe picks the oldest pending probe for the runtime's workspace.
// Stale running probes (expired lease) are requeued first.
func (s *Store) ClaimMCPProbe(ctx context.Context, runtime domain.Runtime) (*MCPProbeClaim, error) {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, `
		UPDATE mcp_probe_jobs
		SET status = 'pending', runtime_id = NULL, lease_id = NULL, lease_expires_at = NULL
		WHERE status = 'running' AND lease_expires_at < now()
	`); err != nil {
		return nil, err
	}

	var claim MCPProbeClaim
	claim.Job.Tools = []domain.MCPTool{}
	var runtimeID *string
	err = tx.QueryRow(ctx, `
		SELECT j.id::text, j.workspace_id::text, j.mcp_server_id::text, j.created_at,
		       s.transport, s.command, s.url, s.env_ciphertext, s.headers_ciphertext
		FROM mcp_probe_jobs j
		JOIN mcp_servers s ON s.id = j.mcp_server_id
		WHERE j.status = 'pending'
		  AND j.workspace_id = $1::uuid
		  AND s.archived_at IS NULL AND s.enabled
		ORDER BY j.created_at ASC
		FOR UPDATE OF j SKIP LOCKED
		LIMIT 1
	`, runtime.WorkspaceID).Scan(
		&claim.Job.ID, &claim.Job.WorkspaceID, &claim.Job.MCPServerID, &claim.Job.CreatedAt,
		&claim.Transport, &claim.Command, &claim.URL,
		&claim.EnvCiphertext, &claim.HeadersCiphertext,
	)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	runtimeID = &runtime.ID
	if err := tx.QueryRow(ctx, `
		UPDATE mcp_probe_jobs
		SET status = 'running', runtime_id = $2::uuid,
		    lease_id = gen_random_uuid(), lease_expires_at = now() + interval '2 minutes',
		    started_at = now()
		WHERE id = $1::uuid
		RETURNING lease_id::text
	`, claim.Job.ID, runtimeID).Scan(&claim.Job.LeaseID); err != nil {
		return nil, err
	}
	claim.Job.Status = "running"
	claim.Job.RuntimeID = runtimeID
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return &claim, nil
}

func (s *Store) CompleteMCPProbe(
	ctx context.Context, db DB,
	runtime domain.Runtime, jobID, leaseID string,
	tools []domain.MCPTool, probeErr string,
) (bool, error) {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var serverID string
	var status string
	err = tx.QueryRow(ctx, `
		SELECT mcp_server_id::text, status FROM mcp_probe_jobs
		WHERE id = $1::uuid AND runtime_id = $2::uuid AND lease_id = $3::uuid
		FOR UPDATE
	`, jobID, runtime.ID, leaseID).Scan(&serverID, &status)
	if err != nil {
		if err == pgx.ErrNoRows {
			return false, nil
		}
		return false, err
	}
	if status != "running" {
		return false, nil
	}

	toolsJSON, err := json.Marshal(tools)
	if err != nil {
		return false, err
	}
	finalStatus := "done"
	var nullableErr *string
	if probeErr != "" {
		finalStatus = "failed"
		nullableErr = &probeErr
	}
	if _, err := tx.Exec(ctx, `
		UPDATE mcp_probe_jobs
		SET status = $2, tools = $3::jsonb, error = $4, finished_at = now(),
		    lease_id = NULL, lease_expires_at = NULL
		WHERE id = $1::uuid
	`, jobID, finalStatus, string(toolsJSON), nullableErr); err != nil {
		return false, err
	}

	serverStatus := "ok"
	detail := ""
	if probeErr != "" {
		serverStatus = "error"
		detail = probeErr
	}
	if _, err := tx.Exec(ctx, `
		UPDATE mcp_servers
		SET status = $2, status_detail = $3, tools = $4::jsonb,
		    last_probe_at = now(),
		    last_ok_at = CASE WHEN $2 = 'ok' THEN now() ELSE last_ok_at END,
		    updated_at = now()
		WHERE id = $1::uuid
	`, serverID, serverStatus, detail, string(toolsJSON)); err != nil {
		return false, err
	}
	if err := tx.Commit(ctx); err != nil {
		return false, err
	}
	return true, nil
}

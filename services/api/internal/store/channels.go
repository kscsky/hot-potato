package store

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"hotpotato/api/internal/domain"
)

const channelColumns = `
	c.id::text, c.workspace_id::text, c.provider, c.external_team_id,
	c.external_channel_id, COALESCE(c.default_issue_id::text, ''),
	COALESCE(c.default_agent_id::text, ''),
	c.credentials, c.enabled, c.status, COALESCE(c.last_error, ''),
	c.poll_lease_owner, c.poll_lease_until, c.poll_offset, c.last_success_at,
	c.created_at
`

func scanChannel(row interface {
	Scan(dest ...any) error
}, channel *domain.ChannelConnection) error {
	var issueID, agentID string
	if err := row.Scan(
		&channel.ID, &channel.WorkspaceID, &channel.Provider, &channel.ExternalTeamID,
		&channel.ExternalChannelID, &issueID, &agentID, &channel.Credentials,
		&channel.Enabled, &channel.Status, &channel.LastError,
		&channel.PollLeaseOwner, &channel.PollLeaseUntil, &channel.PollOffset,
		&channel.LastSuccessAt, &channel.CreatedAt,
	); err != nil {
		return err
	}
	if issueID != "" {
		channel.DefaultIssueID = &issueID
	}
	if agentID != "" {
		channel.DefaultAgentID = &agentID
	}
	return nil
}

func (s *Store) CreateChannelConnection(
	ctx context.Context, db DB,
	workspaceID, provider, teamID, channelID string,
	defaultIssueID, defaultAgentID *string,
	credentials string,
	createdBy string,
) (domain.ChannelConnection, error) {
	var id string
	err := db.QueryRow(ctx, `
		INSERT INTO channel_connections (
			workspace_id, provider, external_team_id, external_channel_id,
			default_issue_id, default_agent_id, credentials, created_by
		)
		VALUES ($1::uuid, $2, $3, $4, $5::uuid, $6::uuid, $7, $8::uuid)
		RETURNING id::text
	`, workspaceID, provider, teamID, channelID, defaultIssueID, defaultAgentID,
		credentials, createdBy).Scan(&id)
	if err != nil {
		return domain.ChannelConnection{}, err
	}
	return s.ChannelConnectionByID(ctx, db, workspaceID, id)
}

func (s *Store) ChannelConnectionByID(
	ctx context.Context, db DB, workspaceID, channelID string,
) (domain.ChannelConnection, error) {
	var channel domain.ChannelConnection
	err := scanChannel(db.QueryRow(ctx, `
		SELECT `+channelColumns+`
		FROM channel_connections c
		WHERE c.id = $1::uuid AND c.workspace_id = $2::uuid
	`, channelID, workspaceID), &channel)
	return channel, err
}

func (s *Store) ProviderChannel(
	ctx context.Context, db DB, provider, teamID, channelID string,
) (domain.ChannelConnection, error) {
	var channel domain.ChannelConnection
	err := scanChannel(db.QueryRow(ctx, `
		SELECT `+channelColumns+`
		FROM channel_connections c
		WHERE c.provider = $1 AND c.external_team_id = $2
		  AND c.external_channel_id = $3 AND c.enabled
		LIMIT 1
	`, provider, teamID, channelID), &channel)
	return channel, err
}

func (s *Store) ListChannelsByProvider(
	ctx context.Context, db DB, provider string,
) ([]domain.ChannelConnection, error) {
	rows, err := db.Query(ctx, `
		SELECT `+channelColumns+`
		FROM channel_connections c
		WHERE c.provider = $1 AND c.enabled
		ORDER BY c.created_at ASC
	`, provider)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []domain.ChannelConnection{}
	for rows.Next() {
		var channel domain.ChannelConnection
		if err := scanChannel(rows, &channel); err != nil {
			return nil, err
		}
		items = append(items, channel)
	}
	return items, rows.Err()
}

func (s *Store) ListChannelConnections(
	ctx context.Context, db DB, workspaceID string,
) ([]domain.ChannelConnection, error) {
	rows, err := db.Query(ctx, `
		SELECT `+channelColumns+`
		FROM channel_connections c
		WHERE c.workspace_id = $1::uuid
		ORDER BY c.created_at DESC, c.id DESC
	`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []domain.ChannelConnection{}
	for rows.Next() {
		var channel domain.ChannelConnection
		if err := scanChannel(rows, &channel); err != nil {
			return nil, err
		}
		items = append(items, channel)
	}
	return items, rows.Err()
}

func (s *Store) SlackChannel(
	ctx context.Context, db DB, teamID, channelID string,
) (domain.ChannelConnection, error) {
	var channel domain.ChannelConnection
	err := scanChannel(db.QueryRow(ctx, `
		SELECT `+channelColumns+`
		FROM channel_connections c
		WHERE c.provider = 'slack' AND c.external_team_id = $1
		  AND c.external_channel_id = $2 AND c.enabled
		LIMIT 1
	`, teamID, channelID), &channel)
	if err == pgx.ErrNoRows {
		return domain.ChannelConnection{}, pgx.ErrNoRows
	}
	return channel, err
}

func (s *Store) SlackChannelByTeam(
	ctx context.Context, db DB, teamID string,
) (domain.ChannelConnection, error) {
	var channel domain.ChannelConnection
	err := scanChannel(db.QueryRow(ctx, `
		SELECT `+channelColumns+`
		FROM channel_connections c
		WHERE c.provider = 'slack' AND c.external_team_id = $1 AND c.enabled
		ORDER BY c.created_at ASC
		LIMIT 1
	`, teamID), &channel)
	return channel, err
}

func (s *Store) UpdateChannelConnection(
	ctx context.Context, db DB,
	workspaceID, channelID string,
	defaultIssueID, defaultAgentID *string,
	enabled bool, credentials string,
) (domain.ChannelConnection, error) {
	var id string
	err := db.QueryRow(ctx, `
		UPDATE channel_connections
		SET default_issue_id = $3::uuid, default_agent_id = $4::uuid,
		    enabled = $5,
		    credentials = CASE WHEN $6 = '' THEN credentials ELSE $6 END,
		    status = CASE WHEN $5 THEN 'connected' ELSE 'disabled' END,
		    updated_at = now()
		WHERE id = $1::uuid AND workspace_id = $2::uuid
		RETURNING id::text
	`, channelID, workspaceID, defaultIssueID, defaultAgentID, enabled, credentials).Scan(&id)
	if err != nil {
		return domain.ChannelConnection{}, err
	}
	return s.ChannelConnectionByID(ctx, db, workspaceID, id)
}

func (s *Store) DeleteChannelConnection(
	ctx context.Context, db DB, workspaceID, channelID string,
) error {
	_, err := db.Exec(ctx, `
		DELETE FROM channel_connections WHERE id = $1::uuid AND workspace_id = $2::uuid
	`, channelID, workspaceID)
	return err
}

func (s *Store) SetChannelError(
	ctx context.Context, db DB, channelID, lastError string,
) error {
	_, err := db.Exec(ctx, `
		UPDATE channel_connections
		SET last_error = NULLIF($2, ''), status = CASE WHEN $2 = '' THEN status ELSE 'invalid' END,
		    updated_at = now()
		WHERE id = $1::uuid
	`, channelID, lastError)
	return err
}

func (s *Store) ClaimTelegramChannels(
	ctx context.Context, db DB, owner string, lease time.Duration,
) ([]domain.ChannelConnection, error) {
	rows, err := db.Query(ctx, `
		WITH candidate AS (
			SELECT id FROM channel_connections
			WHERE provider = 'telegram' AND enabled
			  AND (poll_lease_until IS NULL OR poll_lease_until < now()
			       OR poll_lease_owner = $1)
			ORDER BY id
			FOR UPDATE SKIP LOCKED
			LIMIT 20
		)
		UPDATE channel_connections c
		SET poll_lease_owner = $1,
		    poll_lease_until = now() + $2::interval,
		    updated_at = now()
		FROM candidate
		WHERE c.id = candidate.id
		RETURNING c.id::text
	`, owner, lease.String())
	if err != nil {
		return nil, err
	}
	ids := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, err
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	items := make([]domain.ChannelConnection, 0, len(ids))
	for _, id := range ids {
		channel, err := s.ChannelConnectionByIDAnyWorkspace(ctx, db, id)
		if err != nil {
			continue
		}
		items = append(items, channel)
	}
	return items, nil
}

func (s *Store) ChannelConnectionByIDAnyWorkspace(
	ctx context.Context, db DB, channelID string,
) (domain.ChannelConnection, error) {
	var channel domain.ChannelConnection
	err := scanChannel(db.QueryRow(ctx, `
		SELECT `+channelColumns+`
		FROM channel_connections c
		WHERE c.id = $1::uuid
	`, channelID), &channel)
	return channel, err
}

func (s *Store) RenewChannelLease(
	ctx context.Context, db DB, channelID, owner string, lease time.Duration,
) (bool, error) {
	var id string
	err := db.QueryRow(ctx, `
		UPDATE channel_connections
		SET poll_lease_until = now() + $3::interval, updated_at = now()
		WHERE id = $1::uuid AND poll_lease_owner = $2 AND enabled
		RETURNING id::text
	`, channelID, owner, lease.String()).Scan(&id)
	if err == pgx.ErrNoRows {
		return false, nil
	}
	return err == nil, err
}

func (s *Store) UpdateChannelPollOffset(
	ctx context.Context, db DB, channelID string, offset int64,
) error {
	_, err := db.Exec(ctx, `
		UPDATE channel_connections
		SET poll_offset = $2, last_success_at = now(), last_error = NULL,
		    status = 'connected', updated_at = now()
		WHERE id = $1::uuid
	`, channelID, offset)
	return err
}

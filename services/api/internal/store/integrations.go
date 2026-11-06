package store

import (
	"context"
	"encoding/json"
	"time"

	"hotpotato/api/internal/domain"
)

const integrationEndpointColumns = `
	e.id::text, e.workspace_id::text, e.kind, e.url, e.secret, e.events, e.enabled,
	COALESCE(e.created_by::text, ''), e.created_at, e.updated_at,
	(SELECT d.updated_at FROM integration_deliveries d
	 WHERE d.endpoint_id = e.id ORDER BY d.updated_at DESC LIMIT 1),
	COALESCE((SELECT d.status FROM integration_deliveries d
	 WHERE d.endpoint_id = e.id ORDER BY d.updated_at DESC LIMIT 1), ''),
	COALESCE((SELECT d.last_error FROM integration_deliveries d
	 WHERE d.endpoint_id = e.id ORDER BY d.updated_at DESC LIMIT 1), '')
`

func scanIntegrationEndpoint(row interface{ Scan(...any) error }) (domain.IntegrationEndpoint, error) {
	var endpoint domain.IntegrationEndpoint
	var createdBy string
	err := row.Scan(
		&endpoint.ID, &endpoint.WorkspaceID, &endpoint.Kind, &endpoint.URL,
		&endpoint.Secret, &endpoint.Events, &endpoint.Enabled, &createdBy,
		&endpoint.CreatedAt, &endpoint.UpdatedAt,
		&endpoint.LastDeliveryAt, &endpoint.LastDeliveryState, &endpoint.LastDeliveryError,
	)
	if err != nil {
		return domain.IntegrationEndpoint{}, err
	}
	if createdBy != "" {
		endpoint.CreatedBy = &createdBy
	}
	return endpoint, nil
}

func (s *Store) CreateIntegrationEndpoint(
	ctx context.Context, db DB,
	workspaceID, kind, url, secret string, events []string, enabled bool, createdBy string,
) (domain.IntegrationEndpoint, error) {
	var id string
	err := db.QueryRow(ctx, `
		INSERT INTO integration_endpoints (
			workspace_id, kind, url, secret, events, enabled, created_by
		)
		VALUES ($1::uuid, $2, $3, $4, $5, $6, $7::uuid)
		RETURNING id::text
	`, workspaceID, kind, url, secret, events, enabled, createdBy).Scan(&id)
	if err != nil {
		return domain.IntegrationEndpoint{}, err
	}
	return s.IntegrationEndpointByID(ctx, db, workspaceID, id)
}

func (s *Store) ListIntegrationEndpoints(
	ctx context.Context, db DB, workspaceID string,
) ([]domain.IntegrationEndpoint, error) {
	rows, err := db.Query(ctx, `
		SELECT `+integrationEndpointColumns+`
		FROM integration_endpoints e
		WHERE e.workspace_id = $1::uuid
		ORDER BY e.created_at ASC
	`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	endpoints := []domain.IntegrationEndpoint{}
	for rows.Next() {
		endpoint, err := scanIntegrationEndpoint(rows)
		if err != nil {
			return nil, err
		}
		endpoints = append(endpoints, endpoint)
	}
	return endpoints, rows.Err()
}

func (s *Store) IntegrationEndpointByID(
	ctx context.Context, db DB, workspaceID, endpointID string,
) (domain.IntegrationEndpoint, error) {
	return scanIntegrationEndpoint(db.QueryRow(ctx, `
		SELECT `+integrationEndpointColumns+`
		FROM integration_endpoints e
		WHERE e.id = $1::uuid AND e.workspace_id = $2::uuid
	`, endpointID, workspaceID))
}

func (s *Store) UpdateIntegrationEndpoint(
	ctx context.Context, db DB,
	workspaceID, endpointID, url, secret string, events []string, enabled bool,
) (domain.IntegrationEndpoint, error) {
	var id string
	err := db.QueryRow(ctx, `
		UPDATE integration_endpoints
		SET url = $3, secret = $4, events = $5, enabled = $6, updated_at = now()
		WHERE id = $1::uuid AND workspace_id = $2::uuid
		RETURNING id::text
	`, endpointID, workspaceID, url, secret, events, enabled).Scan(&id)
	if err != nil {
		return domain.IntegrationEndpoint{}, err
	}
	return s.IntegrationEndpointByID(ctx, db, workspaceID, id)
}

func (s *Store) DeleteIntegrationEndpoint(
	ctx context.Context, db DB, workspaceID, endpointID string,
) (bool, error) {
	tag, err := db.Exec(ctx, `
		DELETE FROM integration_endpoints
		WHERE id = $1::uuid AND workspace_id = $2::uuid
	`, endpointID, workspaceID)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

func (s *Store) IntegrationCursorForUpdate(ctx context.Context, db DB) (int64, error) {
	if _, err := db.Exec(ctx, `
		INSERT INTO integration_cursor (id, last_outbox_id) VALUES (1, 0)
		ON CONFLICT (id) DO NOTHING
	`); err != nil {
		return 0, err
	}
	var cursor int64
	err := db.QueryRow(ctx, `
		SELECT last_outbox_id FROM integration_cursor WHERE id = 1 FOR UPDATE
	`).Scan(&cursor)
	return cursor, err
}

func (s *Store) SetIntegrationCursor(ctx context.Context, db DB, cursor int64) error {
	_, err := db.Exec(ctx, `
		UPDATE integration_cursor SET last_outbox_id = $1 WHERE id = 1
	`, cursor)
	return err
}

func (s *Store) IntegrationOutboxEventsAfter(
	ctx context.Context, db DB, after int64, limit int,
) ([]domain.IntegrationOutboxEvent, error) {
	rows, err := db.Query(ctx, `
		SELECT o.id, o.workspace_id::text, o.issue_id::text, o.type, o.payload,
		       i.title, i.status, w.slug
		FROM outbox_events o
		JOIN issues i ON i.id = o.issue_id
		JOIN workspaces w ON w.id = o.workspace_id
		WHERE o.id > $1
		ORDER BY o.id ASC
		LIMIT $2
	`, after, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	events := []domain.IntegrationOutboxEvent{}
	for rows.Next() {
		var event domain.IntegrationOutboxEvent
		err := rows.Scan(
			&event.ID, &event.WorkspaceID, &event.IssueID, &event.Type,
			&event.Payload, &event.IssueTitle, &event.IssueStatus, &event.Slug,
		)
		if err != nil {
			return nil, err
		}
		events = append(events, event)
	}
	return events, rows.Err()
}

func (s *Store) EnabledIntegrationEndpointsForEvent(
	ctx context.Context, db DB, workspaceID, eventKind string,
) ([]domain.IntegrationEndpoint, error) {
	rows, err := db.Query(ctx, `
		SELECT `+integrationEndpointColumns+`
		FROM integration_endpoints e
		WHERE e.workspace_id = $1::uuid AND e.enabled AND $2 = ANY(e.events)
	`, workspaceID, eventKind)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	endpoints := []domain.IntegrationEndpoint{}
	for rows.Next() {
		endpoint, err := scanIntegrationEndpoint(rows)
		if err != nil {
			return nil, err
		}
		endpoints = append(endpoints, endpoint)
	}
	return endpoints, rows.Err()
}

func (s *Store) InsertIntegrationDelivery(
	ctx context.Context, db DB,
	endpointID, workspaceID string, outboxEventID int64, eventKind string, payload map[string]any,
) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	_, err = db.Exec(ctx, `
		INSERT INTO integration_deliveries (
			endpoint_id, workspace_id, outbox_event_id, event_kind, payload
		)
		VALUES ($1::uuid, $2::uuid, $3, $4, $5::jsonb)
		ON CONFLICT (endpoint_id, outbox_event_id) DO NOTHING
	`, endpointID, workspaceID, outboxEventID, eventKind, string(body))
	return err
}

type IntegrationDeliveryJob struct {
	Delivery domain.IntegrationDelivery
	Kind     string
	URL      string
	Secret   string
}

func (s *Store) DueIntegrationDeliveriesForUpdate(
	ctx context.Context, db DB, now time.Time, limit int,
) ([]IntegrationDeliveryJob, error) {
	rows, err := db.Query(ctx, `
		SELECT d.id::text, d.endpoint_id::text, d.workspace_id::text,
		       d.outbox_event_id, d.event_kind, d.payload, d.status, d.attempts,
		       d.next_attempt_at, d.last_error, d.created_at,
		       e.kind, e.url, e.secret
		FROM integration_deliveries d
		JOIN integration_endpoints e ON e.id = d.endpoint_id
		WHERE d.status = 'pending' AND d.next_attempt_at <= $1 AND e.enabled
		ORDER BY d.next_attempt_at ASC, d.id ASC
		FOR UPDATE OF d SKIP LOCKED
		LIMIT $2
	`, now, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	jobs := []IntegrationDeliveryJob{}
	for rows.Next() {
		var job IntegrationDeliveryJob
		err := rows.Scan(
			&job.Delivery.ID, &job.Delivery.EndpointID, &job.Delivery.WorkspaceID,
			&job.Delivery.OutboxEventID, &job.Delivery.EventKind, &job.Delivery.Payload,
			&job.Delivery.Status, &job.Delivery.Attempts, &job.Delivery.NextAttemptAt,
			&job.Delivery.LastError, &job.Delivery.CreatedAt,
			&job.Kind, &job.URL, &job.Secret,
		)
		if err != nil {
			return nil, err
		}
		jobs = append(jobs, job)
	}
	return jobs, rows.Err()
}

func (s *Store) MarkIntegrationDelivery(
	ctx context.Context, db DB,
	deliveryID, status string, attempts int, nextAttemptAt time.Time, lastError string,
) error {
	_, err := db.Exec(ctx, `
		UPDATE integration_deliveries
		SET status = $2, attempts = $3, next_attempt_at = $4,
		    last_error = $5, updated_at = now()
		WHERE id = $1::uuid
	`, deliveryID, status, attempts, nextAttemptAt, lastError)
	return err
}

func (s *Store) ListIssueLinks(ctx context.Context, db DB, issueID string) ([]domain.IssueLink, error) {
	rows, err := db.Query(ctx, `
		SELECT id::text, issue_id::text, provider, label, url, created_at
		FROM issue_links
		WHERE issue_id = $1::uuid
		ORDER BY created_at ASC
	`, issueID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	links := []domain.IssueLink{}
	for rows.Next() {
		var link domain.IssueLink
		if err := rows.Scan(
			&link.ID, &link.IssueID, &link.Provider, &link.Label, &link.URL, &link.CreatedAt,
		); err != nil {
			return nil, err
		}
		links = append(links, link)
	}
	return links, rows.Err()
}

func (s *Store) CreateIssueLink(
	ctx context.Context, db DB, issueID, provider, label, url string,
) (domain.IssueLink, error) {
	var link domain.IssueLink
	err := db.QueryRow(ctx, `
		INSERT INTO issue_links (issue_id, provider, label, url)
		VALUES ($1::uuid, $2, $3, $4)
		RETURNING id::text, issue_id::text, provider, label, url, created_at
	`, issueID, provider, label, url).Scan(
		&link.ID, &link.IssueID, &link.Provider, &link.Label, &link.URL, &link.CreatedAt,
	)
	return link, err
}

func (s *Store) DeleteIssueLink(ctx context.Context, db DB, issueID, linkID string) (bool, error) {
	tag, err := db.Exec(ctx, `
		DELETE FROM issue_links WHERE id = $1::uuid AND issue_id = $2::uuid
	`, linkID, issueID)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

func (s *Store) CountIssueLinks(ctx context.Context, db DB, issueID string) (int, error) {
	var count int
	err := db.QueryRow(ctx, `
		SELECT count(*)::int FROM issue_links WHERE issue_id = $1::uuid
	`, issueID).Scan(&count)
	return count, err
}

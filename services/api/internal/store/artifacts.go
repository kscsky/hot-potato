package store

import (
	"context"

	"hotpotato/api/internal/domain"
)

const artifactColumns = `
	a.id::text, a.run_id::text, a.issue_id::text, a.workspace_id::text, a.kind,
	a.name, a.mime_type, a.size_bytes, a.sha256, a.storage_key, a.external_url, a.created_at
`

func scanArtifact(row interface{ Scan(...any) error }) (domain.Artifact, error) {
	var artifact domain.Artifact
	err := row.Scan(
		&artifact.ID, &artifact.RunID, &artifact.IssueID, &artifact.WorkspaceID,
		&artifact.Kind, &artifact.Name, &artifact.MimeType, &artifact.SizeBytes,
		&artifact.SHA256, &artifact.StorageKey, &artifact.ExternalURL, &artifact.CreatedAt,
	)
	return artifact, err
}

func (s *Store) CreateRunArtifact(
	ctx context.Context, db DB,
	runID, issueID, workspaceID, kind, name, mimeType string,
	sizeBytes int64, sha256, storageKey, externalURL string,
) (domain.Artifact, error) {
	var id string
	err := db.QueryRow(ctx, `
		INSERT INTO run_artifacts (
			run_id, issue_id, workspace_id, kind, name, mime_type, size_bytes,
			sha256, storage_key, external_url
		)
		VALUES ($1::uuid, $2::uuid, $3::uuid, $4, $5, $6, $7, $8, $9, $10)
		RETURNING id::text
	`, runID, issueID, workspaceID, kind, name, mimeType, sizeBytes, sha256, storageKey, externalURL).Scan(&id)
	if err != nil {
		return domain.Artifact{}, err
	}
	return s.ArtifactByID(ctx, db, workspaceID, id)
}

func (s *Store) ArtifactByID(ctx context.Context, db DB, workspaceID, artifactID string) (domain.Artifact, error) {
	return scanArtifact(db.QueryRow(ctx, `
		SELECT `+artifactColumns+`
		FROM run_artifacts a
		WHERE a.id = $1::uuid AND a.workspace_id = $2::uuid
	`, artifactID, workspaceID))
}

func (s *Store) ListIssueArtifacts(ctx context.Context, db DB, issueID string) ([]domain.Artifact, error) {
	rows, err := db.Query(ctx, `
		SELECT `+artifactColumns+`
		FROM run_artifacts a
		WHERE a.issue_id = $1::uuid
		ORDER BY a.created_at ASC
	`, issueID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	artifacts := []domain.Artifact{}
	for rows.Next() {
		artifact, err := scanArtifact(rows)
		if err != nil {
			return nil, err
		}
		artifacts = append(artifacts, artifact)
	}
	return artifacts, rows.Err()
}

func (s *Store) ListRunArtifactNames(ctx context.Context, db DB, runID string) ([]string, error) {
	rows, err := db.Query(ctx, `
		SELECT name FROM run_artifacts WHERE run_id = $1::uuid ORDER BY created_at ASC
	`, runID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	names := []string{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		names = append(names, name)
	}
	return names, rows.Err()
}

const attachmentColumns = `
	a.id::text, a.workspace_id::text, a.issue_id::text, COALESCE(a.comment_id::text, ''),
	a.uploaded_by::text, a.name, a.mime_type, a.size_bytes, a.sha256, a.storage_key, a.created_at
`

func scanAttachment(row interface{ Scan(...any) error }) (domain.Attachment, error) {
	var attachment domain.Attachment
	var commentID string
	err := row.Scan(
		&attachment.ID, &attachment.WorkspaceID, &attachment.IssueID, &commentID,
		&attachment.UploadedBy, &attachment.Name, &attachment.MimeType,
		&attachment.SizeBytes, &attachment.SHA256, &attachment.StorageKey, &attachment.CreatedAt,
	)
	if err != nil {
		return domain.Attachment{}, err
	}
	if commentID != "" {
		attachment.CommentID = &commentID
	}
	return attachment, nil
}

func (s *Store) CreateIssueAttachment(
	ctx context.Context, db DB,
	workspaceID, issueID string, commentID *string, uploadedBy, name, mimeType string,
	sizeBytes int64, sha256, storageKey string,
) (domain.Attachment, error) {
	var id string
	err := db.QueryRow(ctx, `
		INSERT INTO issue_attachments (
			workspace_id, issue_id, comment_id, uploaded_by, name, mime_type,
			size_bytes, sha256, storage_key
		)
		VALUES ($1::uuid, $2::uuid, $3::uuid, $4::uuid, $5, $6, $7, $8, $9)
		RETURNING id::text
	`, workspaceID, issueID, commentID, uploadedBy, name, mimeType, sizeBytes, sha256, storageKey).Scan(&id)
	if err != nil {
		return domain.Attachment{}, err
	}
	return s.AttachmentByID(ctx, db, workspaceID, id)
}

func (s *Store) AttachmentByID(ctx context.Context, db DB, workspaceID, attachmentID string) (domain.Attachment, error) {
	return scanAttachment(db.QueryRow(ctx, `
		SELECT `+attachmentColumns+`
		FROM issue_attachments a
		WHERE a.id = $1::uuid AND a.workspace_id = $2::uuid
	`, attachmentID, workspaceID))
}

func (s *Store) ListIssueAttachments(ctx context.Context, db DB, issueID string) ([]domain.Attachment, error) {
	rows, err := db.Query(ctx, `
		SELECT `+attachmentColumns+`
		FROM issue_attachments a
		WHERE a.issue_id = $1::uuid
		ORDER BY a.created_at ASC
	`, issueID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	attachments := []domain.Attachment{}
	for rows.Next() {
		attachment, err := scanAttachment(rows)
		if err != nil {
			return nil, err
		}
		attachments = append(attachments, attachment)
	}
	return attachments, rows.Err()
}

func (s *Store) ListStorageKeys(ctx context.Context, db DB) (map[string]bool, error) {
	rows, err := db.Query(ctx, `
		SELECT storage_key FROM run_artifacts WHERE storage_key <> ''
		UNION
		SELECT storage_key FROM issue_attachments WHERE storage_key <> ''
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	keys := map[string]bool{}
	for rows.Next() {
		var key string
		if err := rows.Scan(&key); err != nil {
			return nil, err
		}
		keys[key] = true
	}
	return keys, rows.Err()
}

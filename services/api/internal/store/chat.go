package store

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"hotpotato/api/internal/domain"
)

const chatSessionColumns = `
	s.id::text, s.workspace_id::text, s.title, COALESCE(s.issue_id::text, ''),
	COALESCE(s.created_by::text, ''), s.archived_at, s.created_at, s.updated_at
`

func scanChatSession(row interface {
	Scan(dest ...any) error
}, session *domain.ChatSession) error {
	var issueID, createdBy string
	if err := row.Scan(
		&session.ID, &session.WorkspaceID, &session.Title, &issueID,
		&createdBy, &session.ArchivedAt, &session.CreatedAt, &session.UpdatedAt,
	); err != nil {
		return err
	}
	if issueID != "" {
		session.IssueID = &issueID
	}
	session.CreatedBy = createdBy
	return nil
}

func (s *Store) CreateChatSession(
	ctx context.Context, db DB, workspaceID, title string, issueID *string, createdBy string,
) (domain.ChatSession, error) {
	var id string
	err := db.QueryRow(ctx, `
		INSERT INTO chat_sessions (workspace_id, title, issue_id, created_by)
		VALUES ($1::uuid, $2, $3::uuid, $4::uuid)
		RETURNING id::text
	`, workspaceID, title, issueID, createdBy).Scan(&id)
	if err != nil {
		return domain.ChatSession{}, err
	}
	return s.ChatSessionByID(ctx, db, workspaceID, id)
}

func (s *Store) ChatSessionByID(
	ctx context.Context, db DB, workspaceID, sessionID string,
) (domain.ChatSession, error) {
	var session domain.ChatSession
	err := scanChatSession(db.QueryRow(ctx, `
		SELECT `+chatSessionColumns+`
		FROM chat_sessions s
		WHERE s.id = $1::uuid AND s.workspace_id = $2::uuid
	`, sessionID, workspaceID), &session)
	return session, err
}

func (s *Store) ListChatSessions(
	ctx context.Context, db DB, workspaceID string, includeArchived bool,
) ([]domain.ChatSession, error) {
	rows, err := db.Query(ctx, `
		SELECT `+chatSessionColumns+`
		FROM chat_sessions s
		WHERE s.workspace_id = $1::uuid
		  AND ($2 OR s.archived_at IS NULL)
		ORDER BY s.updated_at DESC, s.id DESC
	`, workspaceID, includeArchived)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []domain.ChatSession{}
	for rows.Next() {
		var session domain.ChatSession
		if err := scanChatSession(rows, &session); err != nil {
			return nil, err
		}
		items = append(items, session)
	}
	return items, rows.Err()
}

func (s *Store) UpdateChatSession(
	ctx context.Context, db DB, workspaceID, sessionID string, title *string, archived *bool,
) (domain.ChatSession, error) {
	_, err := db.Exec(ctx, `
		UPDATE chat_sessions
		SET title = COALESCE($3, title),
		    archived_at = CASE
		        WHEN $4::boolean IS NULL THEN archived_at
		        WHEN $4 THEN COALESCE(archived_at, now())
		        ELSE NULL
		    END,
		    updated_at = now()
		WHERE id = $1::uuid AND workspace_id = $2::uuid
	`, sessionID, workspaceID, title, archived)
	if err != nil {
		return domain.ChatSession{}, err
	}
	return s.ChatSessionByID(ctx, db, workspaceID, sessionID)
}

const chatMessageColumns = `
	m.id::text, m.session_id::text, m.author_kind, COALESCE(m.author_id::text, ''),
	COALESCE(u.display_name, COALESCE(a.name, m.author_kind)), m.body,
	COALESCE(m.invocation_id::text, ''), m.created_at
`

func scanChatMessage(row interface {
	Scan(dest ...any) error
}, message *domain.ChatMessage) error {
	var invocationID string
	if err := row.Scan(
		&message.ID, &message.SessionID, &message.AuthorKind, &message.AuthorID,
		&message.AuthorLabel, &message.Body, &invocationID, &message.CreatedAt,
	); err != nil {
		return err
	}
	if invocationID != "" {
		message.InvocationID = &invocationID
	}
	return nil
}

func (s *Store) CreateChatMessage(
	ctx context.Context, db DB,
	sessionID, authorKind string, authorID *string, body string, invocationID *string,
) (domain.ChatMessage, error) {
	var id string
	err := db.QueryRow(ctx, `
		INSERT INTO chat_messages (session_id, author_kind, author_id, body, invocation_id)
		VALUES ($1::uuid, $2, $3::uuid, $4, $5::uuid)
		RETURNING id::text
	`, sessionID, authorKind, authorID, body, invocationID).Scan(&id)
	if err != nil {
		return domain.ChatMessage{}, err
	}
	if _, err := db.Exec(ctx, `UPDATE chat_sessions SET updated_at = now() WHERE id = $1::uuid`, sessionID); err != nil {
		return domain.ChatMessage{}, err
	}
	return s.ChatMessageByID(ctx, db, sessionID, id)
}

func (s *Store) ChatMessageByID(
	ctx context.Context, db DB, sessionID, messageID string,
) (domain.ChatMessage, error) {
	var message domain.ChatMessage
	err := scanChatMessage(db.QueryRow(ctx, `
		SELECT `+chatMessageColumns+`
		FROM chat_messages m
		LEFT JOIN users u ON u.id = m.author_id AND m.author_kind = 'user'
		LEFT JOIN agents a ON a.id = m.author_id AND m.author_kind = 'agent'
		WHERE m.id = $1::uuid AND m.session_id = $2::uuid
	`, messageID, sessionID), &message)
	return message, err
}

func (s *Store) ListChatMessages(
	ctx context.Context, db DB, sessionID string, before *string, limit int,
) ([]domain.ChatMessage, error) {
	rows, err := db.Query(ctx, `
		SELECT `+chatMessageColumns+`
		FROM chat_messages m
		LEFT JOIN users u ON u.id = m.author_id AND m.author_kind = 'user'
		LEFT JOIN agents a ON a.id = m.author_id AND m.author_kind = 'agent'
		WHERE m.session_id = $1::uuid
		  AND ($2::uuid IS NULL OR (m.created_at, m.id) <
		      (SELECT created_at, id FROM chat_messages WHERE id = $2::uuid))
		ORDER BY m.created_at DESC, m.id DESC
		LIMIT $3
	`, sessionID, before, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []domain.ChatMessage{}
	for rows.Next() {
		var message domain.ChatMessage
		if err := scanChatMessage(rows, &message); err != nil {
			return nil, err
		}
		items = append(items, message)
	}
	return items, rows.Err()
}

func (s *Store) ChatSessionIDForMessage(
	ctx context.Context, db DB, messageID string,
) (string, error) {
	var sessionID string
	err := db.QueryRow(ctx, `
		SELECT session_id::text FROM chat_messages WHERE id = $1::uuid
	`, messageID).Scan(&sessionID)
	return sessionID, err
}

func (s *Store) ChatMessagesAfter(
	ctx context.Context, db DB, sessionID string,
	after time.Time, afterID string, limit int,
) ([]domain.ChatMessage, error) {
	rows, err := db.Query(ctx, `
		SELECT `+chatMessageColumns+`
		FROM chat_messages m
		LEFT JOIN users u ON u.id = m.author_id AND m.author_kind = 'user'
		LEFT JOIN agents a ON a.id = m.author_id AND m.author_kind = 'agent'
		WHERE m.session_id = $1::uuid
		  AND (m.created_at, m.id) > ($2::timestamptz, $3::uuid)
		ORDER BY m.created_at ASC, m.id ASC
		LIMIT $4
	`, sessionID, after, afterID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []domain.ChatMessage{}
	for rows.Next() {
		var message domain.ChatMessage
		if err := scanChatMessage(rows, &message); err != nil {
			return nil, err
		}
		items = append(items, message)
	}
	return items, rows.Err()
}

func (s *Store) MarkChatRead(ctx context.Context, db DB, sessionID, userID string) error {
	_, err := db.Exec(ctx, `
		INSERT INTO chat_reads (session_id, user_id, last_read_at)
		VALUES ($1::uuid, $2::uuid, now())
		ON CONFLICT (session_id, user_id) DO UPDATE SET last_read_at = now()
	`, sessionID, userID)
	return err
}

func (s *Store) ChatMessageByInvocation(
	ctx context.Context, db DB, invocationID string,
) (domain.ChatMessage, error) {
	var message domain.ChatMessage
	err := scanChatMessage(db.QueryRow(ctx, `
		SELECT `+chatMessageColumns+`
		FROM chat_messages m
		LEFT JOIN users u ON u.id = m.author_id AND m.author_kind = 'user'
		LEFT JOIN agents a ON a.id = m.author_id AND m.author_kind = 'agent'
		WHERE m.invocation_id = $1::uuid
		LIMIT 1
	`, invocationID), &message)
	if err == pgx.ErrNoRows {
		return domain.ChatMessage{}, pgx.ErrNoRows
	}
	return message, err
}

package store

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"hotpotato/api/internal/domain"
)

const commentColumns = `
	c.id::text, c.workspace_id::text, c.issue_id::text, c.author_kind,
	COALESCE(c.author_id::text, ''), c.body, c.created_at, c.edited_at, c.deleted_at,
	COALESCE(CASE c.author_kind
		WHEN 'user' THEN u.display_name
		WHEN 'agent' THEN a.name
		ELSE '系统'
	END, '已注销') AS author_label,
	COALESCE(a.color, '') AS author_color
`

const commentJoins = `
	LEFT JOIN users u ON c.author_kind = 'user' AND u.id = c.author_id
	LEFT JOIN agents a ON c.author_kind = 'agent' AND a.id = c.author_id
`

func scanComment(row interface{ Scan(...any) error }) (domain.Comment, error) {
	var comment domain.Comment
	err := row.Scan(
		&comment.ID, &comment.WorkspaceID, &comment.IssueID, &comment.AuthorKind,
		&comment.AuthorID, &comment.Body, &comment.CreatedAt, &comment.EditedAt,
		&comment.DeletedAt, &comment.AuthorLabel, &comment.AuthorColor,
	)
	return comment, err
}

func (s *Store) CreateComment(
	ctx context.Context, db DB,
	workspaceID, issueID, authorKind string, authorID *string, body string,
) (domain.Comment, error) {
	var id string
	err := db.QueryRow(ctx, `
		INSERT INTO issue_comments (workspace_id, issue_id, author_kind, author_id, body)
		VALUES ($1::uuid, $2::uuid, $3, $4::uuid, $5)
		RETURNING id::text
	`, workspaceID, issueID, authorKind, authorID, body).Scan(&id)
	if err != nil {
		return domain.Comment{}, err
	}
	return s.CommentByID(ctx, db, workspaceID, issueID, id)
}

func (s *Store) CommentByID(
	ctx context.Context, db DB, workspaceID, issueID, commentID string,
) (domain.Comment, error) {
	row := db.QueryRow(ctx, `
		SELECT `+commentColumns+`
		FROM issue_comments c
		`+commentJoins+`
		WHERE c.id = $1::uuid AND c.issue_id = $2::uuid AND c.workspace_id = $3::uuid
	`, commentID, issueID, workspaceID)
	return scanComment(row)
}

func (s *Store) CommentByIDForUpdate(
	ctx context.Context, db DB, workspaceID, issueID, commentID string,
) (domain.Comment, error) {
	row := db.QueryRow(ctx, `
		SELECT `+commentColumns+`
		FROM issue_comments c
		`+commentJoins+`
		WHERE c.id = $1::uuid AND c.issue_id = $2::uuid AND c.workspace_id = $3::uuid
		FOR UPDATE OF c
	`, commentID, issueID, workspaceID)
	return scanComment(row)
}

func (s *Store) ListComments(
	ctx context.Context, db DB, issueID string, before *string, limit int,
) ([]domain.Comment, error) {
	rows, err := db.Query(ctx, `
		SELECT `+commentColumns+`
		FROM issue_comments c
		`+commentJoins+`
		WHERE c.issue_id = $1::uuid AND c.deleted_at IS NULL
		  AND ($2::uuid IS NULL OR (c.created_at, c.id) <
		      (SELECT created_at, id FROM issue_comments WHERE id = $2::uuid))
		ORDER BY c.created_at DESC, c.id DESC
		LIMIT $3
	`, issueID, before, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	comments := []domain.Comment{}
	for rows.Next() {
		comment, err := scanComment(rows)
		if err != nil {
			return nil, err
		}
		comments = append(comments, comment)
	}
	return comments, rows.Err()
}

func (s *Store) UpdateComment(
	ctx context.Context, db DB, workspaceID, issueID, commentID, body string,
) (domain.Comment, error) {
	tag, err := db.Exec(ctx, `
		UPDATE issue_comments
		SET body = $4, edited_at = now()
		WHERE id = $1::uuid AND issue_id = $2::uuid AND workspace_id = $3::uuid
		  AND deleted_at IS NULL
	`, commentID, issueID, workspaceID, body)
	if err != nil {
		return domain.Comment{}, err
	}
	if tag.RowsAffected() != 1 {
		return domain.Comment{}, pgx.ErrNoRows
	}
	return s.CommentByID(ctx, db, workspaceID, issueID, commentID)
}

func (s *Store) SoftDeleteComment(
	ctx context.Context, db DB, workspaceID, issueID, commentID string,
) error {
	tag, err := db.Exec(ctx, `
		UPDATE issue_comments
		SET deleted_at = now()
		WHERE id = $1::uuid AND issue_id = $2::uuid AND workspace_id = $3::uuid
		  AND deleted_at IS NULL
	`, commentID, issueID, workspaceID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 1 {
		return nil
	}
	var exists bool
	if err := db.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM issue_comments
			WHERE id = $1::uuid AND issue_id = $2::uuid AND workspace_id = $3::uuid
		)
	`, commentID, issueID, workspaceID).Scan(&exists); err != nil {
		return err
	}
	if exists {
		return nil
	}
	return pgx.ErrNoRows
}

type ExportedComment struct {
	ID            string
	IssueID       string
	IssueTitle    string
	WorkspaceSlug string
	Body          string
	CreatedAt     time.Time
	EditedAt      *time.Time
	DeletedAt     *time.Time
}

func (s *Store) UserCommentsForExport(ctx context.Context, db DB, userID string) ([]ExportedComment, error) {
	rows, err := db.Query(ctx, `
		SELECT c.id::text, c.issue_id::text, i.title, w.slug,
		       c.body, c.created_at, c.edited_at, c.deleted_at
		FROM issue_comments c
		JOIN issues i ON i.id = c.issue_id
		JOIN workspaces w ON w.id = c.workspace_id
		WHERE c.author_kind = 'user' AND c.author_id = $1::uuid
		ORDER BY c.created_at ASC, c.id ASC
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	comments := []ExportedComment{}
	for rows.Next() {
		var comment ExportedComment
		if err := rows.Scan(
			&comment.ID, &comment.IssueID, &comment.IssueTitle, &comment.WorkspaceSlug,
			&comment.Body, &comment.CreatedAt, &comment.EditedAt, &comment.DeletedAt,
		); err != nil {
			return nil, err
		}
		comments = append(comments, comment)
	}
	return comments, rows.Err()
}

func (s *Store) CommentsByUser(ctx context.Context, db DB, userID string) ([]domain.Comment, error) {
	rows, err := db.Query(ctx, `
		SELECT `+commentColumns+`
		FROM issue_comments c
		`+commentJoins+`
		WHERE c.author_kind = 'user' AND c.author_id = $1::uuid
		ORDER BY c.created_at ASC, c.id ASC
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	comments := []domain.Comment{}
	for rows.Next() {
		comment, err := scanComment(rows)
		if err != nil {
			return nil, err
		}
		comments = append(comments, comment)
	}
	return comments, rows.Err()
}

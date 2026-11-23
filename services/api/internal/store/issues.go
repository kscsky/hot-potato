package store

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"hotpotato/api/internal/domain"
)

const issueColumns = `
	i.id::text, i.workspace_id::text, i.title, i.description, i.status,
	i.auto_start,
	COALESCE(i.created_by::text, ''), COALESCE(i.squad_id::text, ''),
	COALESCE(i.playbook_id::text, ''), COALESCE(i.playbook_version, 0),
	COALESCE((SELECT s.name FROM squads s WHERE s.id = i.squad_id), ''),
	COALESCE((SELECT p.name FROM playbooks p WHERE p.id = i.playbook_id), ''),
	COALESCE(i.project_id::text, ''),
	COALESCE((SELECT pj.name FROM projects pj WHERE pj.id = i.project_id), ''),
	COALESCE(i.repository_id::text, ''), COALESCE(i.repository_branch, ''),
	COALESCE(i.repository_baseline, ''),
	i.knowledge_disabled, i.knowledge_injected_at,
	i.created_at, i.updated_at
`

const turnColumns = `
	t.id::text, t.issue_id::text, t.position, t.title, t.brief,
	t.holder_kind, COALESCE(t.holder_id::text, ''), t.holder_label_snapshot, t.holder_color_snapshot,
	t.state, t.waiting_reason, t.started_at, t.completed_at, t.created_at, t.updated_at
`

const turnReturningColumns = `
	id::text, issue_id::text, position, title, brief,
	holder_kind, COALESCE(holder_id::text, ''), holder_label_snapshot, holder_color_snapshot,
	state, waiting_reason, started_at, completed_at, created_at, updated_at
`

const handoffColumns = `
	id::text, turn_id::text, author_kind, author_id::text, summary, next_brief,
	open_questions, contract, accepted_at, accepted_by::text,
	code_accepted_at, code_accepted_by::text,
	COALESCE(returned_reason, ''), returned_at, returned_by::text, created_at
`

func scanHandoff(row interface{ Scan(dest ...any) error }, handoff *domain.Handoff) error {
	return row.Scan(
		&handoff.ID, &handoff.TurnID, &handoff.AuthorKind, &handoff.AuthorID,
		&handoff.Summary, &handoff.NextBrief, &handoff.OpenQuestions,
		&handoff.Contract,
		&handoff.AcceptedAt, &handoff.AcceptedBy,
		&handoff.CodeAcceptedAt, &handoff.CodeAcceptedBy,
		&handoff.ReturnedReason, &handoff.ReturnedAt, &handoff.ReturnedBy,
		&handoff.CreatedAt,
	)
}

func scanIssue(row interface{ Scan(dest ...any) error }, issue *domain.Issue) error {
	var squadID, playbookID, projectID, repositoryID string
	err := row.Scan(
		&issue.ID, &issue.WorkspaceID, &issue.Title, &issue.Description, &issue.Status,
		&issue.AutoStart, &issue.CreatedBy, &squadID, &playbookID, &issue.PlaybookVersion,
		&issue.SquadName, &issue.PlaybookName, &projectID, &issue.ProjectName, &repositoryID,
		&issue.RepositoryBranch, &issue.RepositoryBaseline, &issue.KnowledgeDisabled,
		&issue.KnowledgeInjectedAt, &issue.CreatedAt, &issue.UpdatedAt,
	)
	if err != nil {
		return err
	}
	if squadID != "" {
		issue.SquadID = &squadID
	}
	if playbookID != "" {
		issue.PlaybookID = &playbookID
	}
	if projectID != "" {
		issue.ProjectID = &projectID
	}
	if repositoryID != "" {
		issue.RepositoryID = &repositoryID
	}
	return nil
}

func scanTurn(row interface{ Scan(dest ...any) error }, turn *domain.Turn) error {
	return row.Scan(
		&turn.ID, &turn.IssueID, &turn.Position, &turn.Title, &turn.Brief,
		&turn.HolderKind, &turn.HolderID, &turn.HolderLabelSnapshot, &turn.HolderColorSnapshot,
		&turn.State, &turn.WaitingReason, &turn.StartedAt, &turn.CompletedAt,
		&turn.CreatedAt, &turn.UpdatedAt,
	)
}

type IssueSource struct {
	SquadID            *string
	PlaybookID         *string
	PlaybookVersion    int
	ProjectID          *string
	RepositoryID       *string
	RepositoryBranch   string
	RepositoryBaseline string
}

func (s *Store) CreateIssue(
	ctx context.Context, db DB,
	workspaceID, title, description, createdBy string,
	autoStart bool,
	source IssueSource,
) (domain.Issue, error) {
	var issueID string
	err := db.QueryRow(ctx, `
		INSERT INTO issues (
			workspace_id, title, description, status, auto_start, created_by,
			squad_id, playbook_id, playbook_version, project_id, repository_id,
			repository_branch, repository_baseline
		)
		VALUES ($1::uuid, $2, $3, 'active', $4, $5::uuid, $6::uuid, $7::uuid, $8,
		        $9::uuid, $10::uuid, $11, $12)
		RETURNING id::text
	`, workspaceID, title, description, autoStart, createdBy,
		source.SquadID, source.PlaybookID, nullIfZero(source.PlaybookVersion),
		source.ProjectID, source.RepositoryID, nullString(source.RepositoryBranch),
		nullString(source.RepositoryBaseline),
	).Scan(&issueID)
	if err != nil {
		return domain.Issue{}, err
	}
	return s.IssueByID(ctx, db, workspaceID, issueID)
}

func nullIfZero(value int) *int {
	if value == 0 {
		return nil
	}
	return &value
}

func (s *Store) IssueByID(ctx context.Context, db DB, workspaceID, issueID string) (domain.Issue, error) {
	var issue domain.Issue
	err := scanIssue(db.QueryRow(ctx, `
		SELECT `+issueColumns+`
		FROM issues i
		WHERE i.id = $1::uuid AND i.workspace_id = $2::uuid
	`, issueID, workspaceID), &issue)
	return issue, err
}

func (s *Store) IssueByIDForUpdate(ctx context.Context, db DB, workspaceID, issueID string) (domain.Issue, error) {
	var issue domain.Issue
	err := scanIssue(db.QueryRow(ctx, `
		SELECT `+issueColumns+`
		FROM issues i
		WHERE i.id = $1::uuid AND i.workspace_id = $2::uuid
		FOR UPDATE
	`, issueID, workspaceID), &issue)
	return issue, err
}

func (s *Store) CreateTurn(
	ctx context.Context,
	db DB,
	issueID string,
	position int,
	title, brief, holderKind, holderID, holderLabel, holderColor string,
) (domain.Turn, error) {
	var turn domain.Turn
	err := db.QueryRow(ctx, `
		INSERT INTO turns (
			issue_id, position, title, brief, holder_kind, holder_id,
			holder_label_snapshot, holder_color_snapshot, state
		)
		VALUES ($1::uuid, $2, $3, $4, $5, NULLIF($6, '')::uuid, $7, $8, 'pending')
		RETURNING `+turnReturningColumns,
		issueID, position, title, brief, holderKind, holderID, holderLabel, holderColor,
	).Scan(
		&turn.ID, &turn.IssueID, &turn.Position, &turn.Title, &turn.Brief,
		&turn.HolderKind, &turn.HolderID, &turn.HolderLabelSnapshot, &turn.HolderColorSnapshot,
		&turn.State, &turn.WaitingReason, &turn.StartedAt, &turn.CompletedAt,
		&turn.CreatedAt, &turn.UpdatedAt,
	)
	return turn, err
}

func (s *Store) ShiftTurnPositionsAfter(
	ctx context.Context, db DB, issueID string, position int,
) error {
	if _, err := db.Exec(ctx, `
		UPDATE turns SET position = position + 1000, updated_at = now()
		WHERE issue_id = $1::uuid AND position > $2
	`, issueID, position); err != nil {
		return err
	}
	_, err := db.Exec(ctx, `
		UPDATE turns SET position = position - 999, updated_at = now()
		WHERE issue_id = $1::uuid AND position > $2 + 1000
	`, issueID, position)
	return err
}

func (s *Store) TurnsForIssue(ctx context.Context, db DB, issueID string) ([]domain.Turn, error) {
	rows, err := db.Query(ctx, `
		SELECT `+turnColumns+`
		FROM turns t
		WHERE t.issue_id = $1::uuid
		ORDER BY t.position ASC
	`, issueID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	turns := []domain.Turn{}
	for rows.Next() {
		var turn domain.Turn
		if err := scanTurn(rows, &turn); err != nil {
			return nil, err
		}
		turns = append(turns, turn)
	}
	return turns, rows.Err()
}

func (s *Store) TurnByIDForUpdate(ctx context.Context, db DB, issueID, turnID string) (domain.Turn, error) {
	var turn domain.Turn
	err := db.QueryRow(ctx, `
		SELECT `+turnColumns+`
		FROM turns t
		WHERE t.id = $1::uuid AND t.issue_id = $2::uuid
		FOR UPDATE
	`, turnID, issueID).Scan(
		&turn.ID, &turn.IssueID, &turn.Position, &turn.Title, &turn.Brief,
		&turn.HolderKind, &turn.HolderID, &turn.HolderLabelSnapshot, &turn.HolderColorSnapshot,
		&turn.State, &turn.WaitingReason, &turn.StartedAt, &turn.CompletedAt,
		&turn.CreatedAt, &turn.UpdatedAt,
	)
	return turn, err
}

func (s *Store) TurnByID(ctx context.Context, db DB, issueID, turnID string) (domain.Turn, error) {
	var turn domain.Turn
	err := scanTurn(db.QueryRow(ctx, `
		SELECT `+turnColumns+`
		FROM turns t
		WHERE t.id = $1::uuid AND t.issue_id = $2::uuid
	`, turnID, issueID), &turn)
	return turn, err
}

func (s *Store) NextPendingTurnForUpdate(ctx context.Context, db DB, issueID string, afterPosition int) (domain.Turn, error) {
	var turn domain.Turn
	err := db.QueryRow(ctx, `
		SELECT `+turnColumns+`
		FROM turns t
		WHERE t.issue_id = $1::uuid AND t.position > $2 AND t.state = 'pending'
		ORDER BY t.position ASC
		LIMIT 1
		FOR UPDATE
	`, issueID, afterPosition).Scan(
		&turn.ID, &turn.IssueID, &turn.Position, &turn.Title, &turn.Brief,
		&turn.HolderKind, &turn.HolderID, &turn.HolderLabelSnapshot, &turn.HolderColorSnapshot,
		&turn.State, &turn.WaitingReason, &turn.StartedAt, &turn.CompletedAt,
		&turn.CreatedAt, &turn.UpdatedAt,
	)
	return turn, err
}

func (s *Store) HasLaterTurn(ctx context.Context, db DB, issueID string, position int) (bool, error) {
	var exists bool
	err := db.QueryRow(ctx, `
		SELECT EXISTS(
			SELECT 1 FROM turns WHERE issue_id = $1::uuid AND position > $2
		)
	`, issueID, position).Scan(&exists)
	return exists, err
}

// ActivateTurn applies the state machine's decision to the current turn.
// brief is only overwritten when non-nil; a new activation clears completion.
func (s *Store) ActivateTurn(
	ctx context.Context,
	db DB,
	turnID string,
	state string,
	reason *string,
	brief *string,
) error {
	_, err := db.Exec(ctx, `
		UPDATE turns
		SET state = $2,
		    waiting_reason = $3,
		    brief = COALESCE($4, brief),
		    started_at = CASE WHEN $2 IN ('ready', 'running') THEN now() ELSE started_at END,
		    completed_at = NULL,
		    updated_at = now()
		WHERE id = $1::uuid
	`, turnID, state, reason, brief)
	return err
}

func (s *Store) CompleteTurn(ctx context.Context, db DB, turnID, state string) error {
	_, err := db.Exec(ctx, `
		UPDATE turns
		SET state = $2, waiting_reason = NULL, completed_at = now(), updated_at = now()
		WHERE id = $1::uuid
	`, turnID, state)
	return err
}

func (s *Store) ReassignTurn(
	ctx context.Context,
	db DB,
	turnID, holderKind, holderID, holderLabel, holderColor, state string,
	reason *string,
) error {
	_, err := db.Exec(ctx, `
		UPDATE turns
		SET holder_kind = $2,
		    holder_id = $3::uuid,
		    holder_label_snapshot = $4,
		    holder_color_snapshot = $5,
		    state = $6,
		    waiting_reason = $7,
		    started_at = now(),
		    completed_at = NULL,
		    updated_at = now()
		WHERE id = $1::uuid
	`, turnID, holderKind, holderID, holderLabel, holderColor, state, reason)
	return err
}

func (s *Store) SetIssueProject(ctx context.Context, db DB, issueID string, projectID *string) error {
	_, err := db.Exec(ctx, `
		UPDATE issues SET project_id = $2::uuid, updated_at = now()
		WHERE id = $1::uuid
	`, issueID, projectID)
	return err
}

func (s *Store) CompleteIssue(ctx context.Context, db DB, issueID string) error {
	_, err := db.Exec(ctx, `
		UPDATE issues SET status = 'done', updated_at = now()
		WHERE id = $1::uuid
	`, issueID)
	return err
}

func (s *Store) CreateHandoff(
	ctx context.Context,
	db DB,
	turnID, authorKind, authorID, summary, nextBrief string,
	questions []string,
	contract []byte,
	acceptedBy *string,
) (domain.Handoff, error) {
	var handoff domain.Handoff
	accepted := acceptedBy != nil
	if questions == nil {
		questions = []string{}
	}
	if len(contract) == 0 {
		contract = []byte("{}")
	}
	err := scanHandoff(db.QueryRow(ctx, `
		INSERT INTO handoffs (
			turn_id, author_kind, author_id, summary, next_brief, open_questions,
			contract, accepted_at, accepted_by
		)
		VALUES ($1::uuid, $2, $3::uuid, $4, $5, $6, $7::jsonb, CASE WHEN $8 THEN now() ELSE NULL END, $9::uuid)
		RETURNING `+handoffColumns,
		turnID, authorKind, authorID, summary, nextBrief, questions, contract, accepted, acceptedBy,
	), &handoff)
	return handoff, err
}

func (s *Store) LatestHandoffForTurn(ctx context.Context, db DB, turnID string) (domain.Handoff, error) {
	var handoff domain.Handoff
	err := scanHandoff(db.QueryRow(ctx, `
		SELECT `+handoffColumns+`
		FROM handoffs
		WHERE turn_id = $1::uuid
		ORDER BY created_at DESC
		LIMIT 1
	`, turnID), &handoff)
	return handoff, err
}

func (s *Store) AcceptHandoff(ctx context.Context, db DB, handoffID, acceptedBy string) error {
	_, err := db.Exec(ctx, `
		UPDATE handoffs
		SET accepted_at = now(), accepted_by = $2::uuid
		WHERE id = $1::uuid AND accepted_at IS NULL
	`, handoffID, acceptedBy)
	return err
}

func (s *Store) AcceptCode(ctx context.Context, db DB, handoffID, acceptedBy string) error {
	_, err := db.Exec(ctx, `
		UPDATE handoffs
		SET code_accepted_at = now(), code_accepted_by = $2::uuid
		WHERE id = $1::uuid AND code_accepted_at IS NULL
	`, handoffID, acceptedBy)
	return err
}

// UpdateHandoffContract 整体替换契约 JSON 列，供「提为交付物」等人工修正使用；
// 审核列（accepted_at/returned_at）不动，血缘不受影响。
func (s *Store) UpdateHandoffContract(ctx context.Context, db DB, handoffID string, contract []byte) error {
	_, err := db.Exec(ctx, `
		UPDATE handoffs
		SET contract = $2::jsonb
		WHERE id = $1::uuid
	`, handoffID, string(contract))
	return err
}

func (s *Store) LatestHandoffsForIssue(ctx context.Context, db DB, issueID string) (map[string]domain.Handoff, error) {
	rows, err := db.Query(ctx, `
		SELECT DISTINCT ON (h.turn_id)
		       h.id::text, h.turn_id::text, h.author_kind, h.author_id::text, h.summary,
		       h.next_brief, h.open_questions, h.contract, h.accepted_at, h.accepted_by::text,
		       h.code_accepted_at, h.code_accepted_by::text,
		       COALESCE(h.returned_reason, ''), h.returned_at, h.returned_by::text, h.created_at
		FROM handoffs h
		JOIN turns t ON t.id = h.turn_id
		WHERE t.issue_id = $1::uuid
		ORDER BY h.turn_id, h.created_at DESC
	`, issueID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	handoffs := map[string]domain.Handoff{}
	for rows.Next() {
		var handoff domain.Handoff
		if err := scanHandoff(rows, &handoff); err != nil {
			return nil, err
		}
		handoffs[handoff.TurnID] = handoff
	}
	return handoffs, rows.Err()
}

func (s *Store) ReturnHandoff(
	ctx context.Context, db DB, handoffID, reason, returnedBy string,
) error {
	_, err := db.Exec(ctx, `
		UPDATE handoffs
		SET returned_reason = $2, returned_at = now(), returned_by = $3::uuid
		WHERE id = $1::uuid
	`, handoffID, reason, returnedBy)
	return err
}

func (s *Store) ActivitiesForIssue(ctx context.Context, db DB, issueID string, limit int) ([]domain.Activity, error) {
	rows, err := db.Query(ctx, `
		SELECT id::text, workspace_id::text, issue_id::text, actor_kind,
		       actor_id::text, verb, payload, created_at
		FROM activities
		WHERE issue_id = $1::uuid
		ORDER BY seq DESC
		LIMIT $2
	`, issueID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	activities := []domain.Activity{}
	for rows.Next() {
		var activity domain.Activity
		if err := rows.Scan(
			&activity.ID, &activity.WorkspaceID, &activity.IssueID, &activity.ActorKind,
			&activity.ActorID, &activity.Verb, &activity.Payload, &activity.CreatedAt,
		); err != nil {
			return nil, err
		}
		activities = append(activities, activity)
	}
	return activities, rows.Err()
}

type IssueCursor struct {
	CreatedAt time.Time
	ID        string
}

func (s *Store) ListIssues(
	ctx context.Context,
	db DB,
	workspaceID string,
	limit int,
	before *IssueCursor,
	projectID string,
) ([]domain.IssueSummary, error) {
	var rows pgx.Rows
	var err error
	var projectFilter *string
	if projectID != "" {
		projectFilter = &projectID
	}
	baseQuery := `
		SELECT i.id::text, i.workspace_id::text, i.title, i.description, i.status,
		       COALESCE(i.created_by::text, ''), i.created_at, i.updated_at,
		       COALESCE(i.project_id::text, ''),
		       COALESCE((SELECT pj.name FROM projects pj WHERE pj.id = i.project_id), ''),
		       (SELECT count(*) FROM turns t WHERE t.issue_id = i.id)::int AS turn_count,
		       (SELECT count(*) FROM turns t WHERE t.issue_id = i.id AND t.state = 'done')::int AS done_count,
		       ct.id::text, ct.position, ct.title, ct.holder_kind, COALESCE(ct.holder_id::text, ''),
		       ct.holder_label_snapshot, ct.holder_color_snapshot, ct.state, ct.waiting_reason
		FROM issues i
		LEFT JOIN LATERAL (
			SELECT * FROM turns t
			WHERE t.issue_id = i.id AND t.state IN ('ready', 'running', 'review', 'waiting')
			ORDER BY t.position ASC
			LIMIT 1
		) ct ON true
		WHERE i.workspace_id = $1::uuid
		  AND ($2::uuid IS NULL OR i.project_id = $2::uuid)
	`
	if before != nil {
		rows, err = db.Query(ctx, baseQuery+`
			AND (i.created_at, i.id) < ($3::timestamptz, $4::uuid)
			ORDER BY i.created_at DESC, i.id DESC
			LIMIT $5
		`, workspaceID, projectFilter, before.CreatedAt, before.ID, limit)
	} else {
		rows, err = db.Query(ctx, baseQuery+`
			ORDER BY i.created_at DESC, i.id DESC
			LIMIT $3
		`, workspaceID, projectFilter, limit)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	issues := []domain.IssueSummary{}
	for rows.Next() {
		var summary domain.IssueSummary
		var currentID, currentTitle, currentHolderKind, currentHolderID, currentHolderLabel, currentHolderColor, currentState *string
		var currentPosition *int
		var currentReason *string
		var projectID string
		if err := rows.Scan(
			&summary.ID, &summary.WorkspaceID, &summary.Title, &summary.Description, &summary.Status,
			&summary.CreatedBy, &summary.CreatedAt, &summary.UpdatedAt,
			&projectID, &summary.ProjectName,
			&summary.TurnCount, &summary.DoneCount,
			&currentID, &currentPosition, &currentTitle, &currentHolderKind, &currentHolderID,
			&currentHolderLabel, &currentHolderColor, &currentState, &currentReason,
		); err != nil {
			return nil, err
		}
		if projectID != "" {
			summary.ProjectID = &projectID
		}
		if currentID != nil {
			summary.Current = &domain.TurnSummary{
				ID:            *currentID,
				Position:      *currentPosition,
				Title:         deref(currentTitle),
				HolderKind:    deref(currentHolderKind),
				HolderID:      deref(currentHolderID),
				HolderLabel:   deref(currentHolderLabel),
				HolderColor:   deref(currentHolderColor),
				State:         deref(currentState),
				WaitingReason: currentReason,
			}
		}
		issues = append(issues, summary)
	}
	return issues, rows.Err()
}

func deref(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

package store

import (
	"context"

	"github.com/jackc/pgx/v5"

	"hotpotato/api/internal/domain"
)

const knowledgeColumns = `
	e.id::text, e.workspace_id::text, e.title, e.body, e.kind, e.source_kind,
	COALESCE(e.source_issue_id::text, ''), COALESCE(e.source_run_id::text, ''),
	COALESCE(e.created_by::text, ''), COALESCE(u.display_name, ''),
	e.published_at, e.archived_at, e.created_at, e.updated_at,
	(SELECT count(*)::int FROM run_citations rc
	 WHERE rc.entry_id = e.id AND (rc.cited OR rc.review_state = 'aligned')),
	e.index_status, COALESCE(e.index_error, ''), e.index_model, e.index_dims,
	e.index_chunks, e.embedded_chunks, e.indexed_at
`

func scanKnowledgeEntry(row interface{ Scan(...any) error }) (domain.KnowledgeEntry, error) {
	var entry domain.KnowledgeEntry
	var issueID, runID, createdBy string
	err := row.Scan(
		&entry.ID, &entry.WorkspaceID, &entry.Title, &entry.Body, &entry.Kind, &entry.SourceKind,
		&issueID, &runID, &createdBy, &entry.CreatedByName,
		&entry.PublishedAt, &entry.ArchivedAt, &entry.CreatedAt, &entry.UpdatedAt, &entry.CitationCount,
		&entry.IndexStatus, &entry.IndexError, &entry.IndexModel, &entry.IndexDims,
		&entry.IndexChunks, &entry.EmbeddedChunks, &entry.IndexedAt,
	)
	if err != nil {
		return domain.KnowledgeEntry{}, err
	}
	if issueID != "" {
		entry.SourceIssueID = &issueID
	}
	if runID != "" {
		entry.SourceRunID = &runID
	}
	if createdBy != "" {
		entry.CreatedBy = &createdBy
	}
	return entry, nil
}

func (s *Store) CreateKnowledgeEntry(
	ctx context.Context, db DB,
	workspaceID, title, body, kind, sourceKind string,
	sourceIssueID, sourceRunID, createdBy *string, published bool,
) (domain.KnowledgeEntry, error) {
	var id string
	err := db.QueryRow(ctx, `
		INSERT INTO knowledge_entries (
			workspace_id, title, body, kind, source_kind, source_issue_id, source_run_id,
			created_by, published_at
		)
		VALUES ($1::uuid, $2, $3, $4, $5, $6::uuid, $7::uuid, $8::uuid,
		        CASE WHEN $9 THEN now() ELSE NULL END)
		RETURNING id::text
	`, workspaceID, title, body, kind, sourceKind, sourceIssueID, sourceRunID, createdBy, published).Scan(&id)
	if err != nil {
		return domain.KnowledgeEntry{}, err
	}
	return s.KnowledgeEntryByID(ctx, db, workspaceID, id)
}

func (s *Store) KnowledgeEntryByID(
	ctx context.Context, db DB, workspaceID, entryID string,
) (domain.KnowledgeEntry, error) {
	return scanKnowledgeEntry(db.QueryRow(ctx, `
		SELECT `+knowledgeColumns+`
		FROM knowledge_entries e
		LEFT JOIN users u ON u.id = e.created_by
		WHERE e.id = $1::uuid AND e.workspace_id = $2::uuid
	`, entryID, workspaceID))
}

func (s *Store) UpdateKnowledgeEntry(
	ctx context.Context, db DB,
	workspaceID, entryID, title, body, kind string,
) (domain.KnowledgeEntry, error) {
	var id string
	err := db.QueryRow(ctx, `
		UPDATE knowledge_entries
		SET title = $3, body = $4, kind = $5, updated_at = now()
		WHERE id = $1::uuid AND workspace_id = $2::uuid AND archived_at IS NULL
		RETURNING id::text
	`, entryID, workspaceID, title, body, kind).Scan(&id)
	if err != nil {
		return domain.KnowledgeEntry{}, err
	}
	return s.KnowledgeEntryByID(ctx, db, workspaceID, id)
}

func (s *Store) PublishKnowledgeEntry(
	ctx context.Context, db DB, workspaceID, entryID string,
) (domain.KnowledgeEntry, error) {
	var id string
	err := db.QueryRow(ctx, `
		UPDATE knowledge_entries
		SET published_at = COALESCE(published_at, now()), updated_at = now()
		WHERE id = $1::uuid AND workspace_id = $2::uuid AND archived_at IS NULL
		RETURNING id::text
	`, entryID, workspaceID).Scan(&id)
	if err != nil {
		return domain.KnowledgeEntry{}, err
	}
	return s.KnowledgeEntryByID(ctx, db, workspaceID, id)
}

func (s *Store) ArchiveKnowledgeEntry(
	ctx context.Context, db DB, workspaceID, entryID string,
) (bool, error) {
	tag, err := db.Exec(ctx, `
		UPDATE knowledge_entries
		SET archived_at = now(), updated_at = now()
		WHERE id = $1::uuid AND workspace_id = $2::uuid AND archived_at IS NULL
	`, entryID, workspaceID)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

func (s *Store) ListKnowledgeEntries(
	ctx context.Context, db DB, workspaceID, status string, limit int,
) ([]domain.KnowledgeEntry, error) {
	filter := ""
	switch status {
	case "draft":
		filter = " AND e.published_at IS NULL AND e.archived_at IS NULL"
	case "published":
		filter = " AND e.published_at IS NOT NULL AND e.archived_at IS NULL"
	case "archived":
		filter = " AND e.archived_at IS NOT NULL"
	}
	rows, err := db.Query(ctx, `
		SELECT `+knowledgeColumns+`
		FROM knowledge_entries e
		LEFT JOIN users u ON u.id = e.created_by
		WHERE e.workspace_id = $1::uuid`+filter+`
		ORDER BY e.archived_at IS NOT NULL, e.updated_at DESC
		LIMIT $2
	`, workspaceID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	entries := []domain.KnowledgeEntry{}
	for rows.Next() {
		entry, err := scanKnowledgeEntry(rows)
		if err != nil {
			return nil, err
		}
		entries = append(entries, entry)
	}
	return entries, rows.Err()
}

func (s *Store) KnowledgeCounts(
	ctx context.Context, db DB, workspaceID string,
) (domain.KnowledgeCounts, error) {
	var counts domain.KnowledgeCounts
	err := db.QueryRow(ctx, `
		SELECT count(*)::int,
		       count(*) FILTER (WHERE published_at IS NULL AND archived_at IS NULL)::int,
		       count(*) FILTER (WHERE published_at IS NOT NULL AND archived_at IS NULL)::int,
		       count(*) FILTER (WHERE archived_at IS NOT NULL)::int
		FROM knowledge_entries WHERE workspace_id = $1::uuid
	`, workspaceID).Scan(&counts.All, &counts.Draft, &counts.Published, &counts.Archived)
	return counts, err
}

func (s *Store) KnowledgeEntryByBodyHash(
	ctx context.Context, db DB, workspaceID, body string,
) (domain.KnowledgeEntry, error) {
	return scanKnowledgeEntry(db.QueryRow(ctx, `
		SELECT `+knowledgeColumns+`
		FROM knowledge_entries e
		LEFT JOIN users u ON u.id = e.created_by
		WHERE e.workspace_id = $1::uuid AND md5(e.body) = md5($2)
		LIMIT 1
	`, workspaceID, body))
}

func (s *Store) KnowledgeEntryCitations(
	ctx context.Context, db DB, workspaceID, entryID string,
) ([]domain.KnowledgeCitation, error) {
	rows, err := db.Query(ctx, `
		SELECT c.run_id::text, r.issue_id::text, i.title, c.label,
		       c.score::float8, c.cited, c.created_at
		FROM run_citations c
		JOIN runs r ON r.id = c.run_id
		JOIN issues i ON i.id = r.issue_id
		JOIN knowledge_entries e ON e.id = c.entry_id
		WHERE c.entry_id = $1::uuid AND e.workspace_id = $2::uuid
		ORDER BY c.created_at DESC LIMIT 30
	`, entryID, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []domain.KnowledgeCitation{}
	for rows.Next() {
		var item domain.KnowledgeCitation
		if err := rows.Scan(&item.RunID, &item.IssueID, &item.IssueTitle,
			&item.Label, &item.Score, &item.Cited, &item.CreatedAt); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

type KnowledgeChunkInput struct {
	Content    string
	SearchText string
}

func (s *Store) ReplaceKnowledgeChunks(
	ctx context.Context, db DB, entryID, workspaceID string, chunks []KnowledgeChunkInput,
) error {
	if _, err := db.Exec(ctx, `DELETE FROM knowledge_chunks WHERE entry_id = $1::uuid`, entryID); err != nil {
		return err
	}
	for index, chunk := range chunks {
		if _, err := db.Exec(ctx, `
			INSERT INTO knowledge_chunks (entry_id, workspace_id, position, content, search)
			VALUES ($1::uuid, $2::uuid, $3, $4, to_tsvector('simple', $5))
		`, entryID, workspaceID, index+1, chunk.Content, chunk.SearchText); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) SearchKnowledgeChunks(
	ctx context.Context, db DB, workspaceID, query string, limit int,
) ([]domain.KnowledgeHit, error) {
	rows, err := db.Query(ctx, `
		SELECT e.id::text, c.id::text, e.title, c.content,
		       ts_rank(c.search, q.query)::float8, e.created_at
		FROM knowledge_chunks c
		JOIN knowledge_entries e ON e.id = c.entry_id
		CROSS JOIN websearch_to_tsquery('simple', $2) AS q(query)
		WHERE c.workspace_id = $1::uuid
		  AND e.published_at IS NOT NULL
		  AND e.archived_at IS NULL
		  AND c.search @@ q.query
		ORDER BY ts_rank(c.search, q.query) DESC, e.created_at DESC
		LIMIT $3
	`, workspaceID, query, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	hits := []domain.KnowledgeHit{}
	for rows.Next() {
		var hit domain.KnowledgeHit
		if err := rows.Scan(
			&hit.EntryID, &hit.ChunkID, &hit.Title, &hit.Content,
			&hit.Score, &hit.CreatedAt,
		); err != nil {
			return nil, err
		}
		hits = append(hits, hit)
	}
	return hits, rows.Err()
}

func (s *Store) InsertRunCitations(
	ctx context.Context, db DB, runID string, citations []domain.RunCitation,
) error {
	for _, citation := range citations {
		if _, err := db.Exec(ctx, `
			INSERT INTO run_citations (
				run_id, entry_id, chunk_id, label, score, semantic_score, keyword_score, rrf_score
			)
			VALUES ($1::uuid, $2::uuid, $3::uuid, $4, $5, $6, $7, $8)
			ON CONFLICT (run_id, entry_id) DO UPDATE
			SET chunk_id = EXCLUDED.chunk_id, label = EXCLUDED.label, score = EXCLUDED.score,
			    semantic_score = EXCLUDED.semantic_score, keyword_score = EXCLUDED.keyword_score,
			    rrf_score = EXCLUDED.rrf_score
		`, runID, citation.EntryID, citation.ChunkID, citation.Label, citation.Score,
			citation.SemanticScore, citation.KeywordScore, citation.RRFScore); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) MarkRunCitationsCited(
	ctx context.Context, db DB, runID string, labels []string,
) ([]string, error) {
	if len(labels) == 0 {
		return []string{}, nil
	}
	rows, err := db.Query(ctx, `
		UPDATE run_citations
		SET cited = true
		WHERE run_id = $1::uuid AND label = ANY($2::text[])
		RETURNING label
	`, runID, labels)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	found := []string{}
	for rows.Next() {
		var label string
		if err := rows.Scan(&label); err != nil {
			return nil, err
		}
		found = append(found, label)
	}
	return found, rows.Err()
}

func (s *Store) RunCitations(
	ctx context.Context, db DB, runID string,
) ([]domain.RunCitation, error) {
	rows, err := db.Query(ctx, `
		SELECT c.entry_id::text, COALESCE(c.chunk_id::text, ''), c.label,
		       e.title, c.score::float8, c.semantic_score, c.keyword_score, c.rrf_score::float8,
		       c.cited, c.review_state, COALESCE(c.reviewed_by::text, ''),
		       COALESCE(reviewer.display_name, ''), c.reviewed_at, c.created_at
		FROM run_citations c
		JOIN knowledge_entries e ON e.id = c.entry_id
		LEFT JOIN users reviewer ON reviewer.id = c.reviewed_by
		WHERE c.run_id = $1::uuid
		ORDER BY c.label ASC, e.created_at DESC
	`, runID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	citations := []domain.RunCitation{}
	for rows.Next() {
		var citation domain.RunCitation
		var reviewedBy string
		if err := rows.Scan(
			&citation.EntryID, &citation.ChunkID, &citation.Label,
			&citation.Title, &citation.Score, &citation.SemanticScore, &citation.KeywordScore,
			&citation.RRFScore, &citation.Cited, &citation.ReviewState, &reviewedBy,
			&citation.ReviewedByName, &citation.ReviewedAt, &citation.CreatedAt,
		); err != nil {
			return nil, err
		}
		if reviewedBy != "" {
			citation.ReviewedBy = &reviewedBy
		}
		citations = append(citations, citation)
	}
	return citations, rows.Err()
}

func (s *Store) SetIssueKnowledgeInjected(ctx context.Context, db DB, issueID string) error {
	_, err := db.Exec(ctx, `
		UPDATE issues SET knowledge_injected_at = now() WHERE id = $1::uuid
	`, issueID)
	return err
}

func (s *Store) UpdateIssueKnowledgeDisabled(
	ctx context.Context, db DB, workspaceID, issueID string, disabled bool,
) (domain.Issue, error) {
	tag, err := db.Exec(ctx, `
		UPDATE issues
		SET knowledge_disabled = $3, updated_at = now()
		WHERE id = $1::uuid AND workspace_id = $2::uuid
	`, issueID, workspaceID, disabled)
	if err != nil {
		return domain.Issue{}, err
	}
	if tag.RowsAffected() == 0 {
		return domain.Issue{}, pgx.ErrNoRows
	}
	return s.IssueByID(ctx, db, workspaceID, issueID)
}

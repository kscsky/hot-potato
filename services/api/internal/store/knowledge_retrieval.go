package store

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"hotpotato/api/internal/domain"
)

func (s *Store) SearchKnowledgeChunkTerms(
	ctx context.Context, db DB, workspaceID string, terms []string, requireIndexed bool, limit int,
) ([]domain.KnowledgeHit, error) {
	if len(terms) == 0 {
		return []domain.KnowledgeHit{}, nil
	}
	matches := make([]string, 0, len(terms))
	args := []any{workspaceID, requireIndexed}
	for index, term := range terms {
		placeholder := "$" + strconv.Itoa(index+3)
		matches = append(matches, fmt.Sprintf(
			"CASE WHEN POSITION(LOWER(%s) IN LOWER(e.title || ' ' || c.content)) > 0 THEN 1 ELSE 0 END",
			placeholder,
		))
		args = append(args, strings.ToLower(term))
	}
	args = append(args, limit)
	score := "(" + strings.Join(matches, " + ") + ")::float8 / " + strconv.Itoa(len(terms))
	rows, err := db.Query(ctx, `
		SELECT e.id::text, c.id::text, e.title, c.content,
		       `+score+` AS keyword_score, e.created_at
		FROM knowledge_chunks c
		JOIN knowledge_entries e ON e.id = c.entry_id
		WHERE c.workspace_id = $1::uuid
		  AND e.published_at IS NOT NULL AND e.archived_at IS NULL
		  AND ($2::boolean = false OR e.index_status = 'indexed')
		  AND (`+strings.Join(matches, " + ")+`) > 0
		ORDER BY keyword_score DESC, e.updated_at DESC, c.position ASC
		LIMIT $`+strconv.Itoa(len(args)), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	hits := []domain.KnowledgeHit{}
	for rows.Next() {
		var hit domain.KnowledgeHit
		if err := rows.Scan(
			&hit.EntryID, &hit.ChunkID, &hit.Title, &hit.Content, &hit.Score, &hit.CreatedAt,
		); err != nil {
			return nil, err
		}
		hits = append(hits, hit)
	}
	return hits, rows.Err()
}

func (s *Store) SetRunKnowledgeRetrieval(
	ctx context.Context, db DB, runID string, trace domain.KnowledgeRetrieval,
) error {
	payload, err := json.Marshal(trace)
	if err != nil {
		return err
	}
	_, err = db.Exec(ctx, `
		UPDATE runs SET knowledge_retrieval = $2::jsonb WHERE id = $1::uuid
	`, runID, string(payload))
	return err
}

func (s *Store) SetInvocationKnowledgeRetrieval(
	ctx context.Context, db DB, invocationID string, trace domain.KnowledgeRetrieval,
) error {
	payload, err := json.Marshal(trace)
	if err != nil {
		return err
	}
	_, err = db.Exec(ctx, `
		UPDATE agent_invocations SET knowledge_retrieval = $2::jsonb WHERE id = $1::uuid
	`, invocationID, string(payload))
	return err
}

func (s *Store) RunKnowledgeRetrieval(
	ctx context.Context, db DB, runID string,
) (domain.KnowledgeRetrieval, error) {
	var raw []byte
	if err := db.QueryRow(ctx, `
		SELECT knowledge_retrieval FROM runs WHERE id = $1::uuid
	`, runID).Scan(&raw); err != nil {
		return domain.KnowledgeRetrieval{}, err
	}
	var trace domain.KnowledgeRetrieval
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &trace); err != nil {
			return domain.KnowledgeRetrieval{}, err
		}
	}
	if trace.Sources == nil {
		trace.Sources = []domain.KnowledgeQuerySource{}
	}
	if trace.Candidates == nil {
		trace.Candidates = []domain.KnowledgeCandidate{}
	}
	return trace, nil
}

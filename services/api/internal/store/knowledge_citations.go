package store

import "context"

func (s *Store) ReviewRunCitation(
	ctx context.Context, db DB, runID, entryID, actorID, decision string,
) error {
	_, err := db.Exec(ctx, `
		UPDATE run_citations
		SET review_state = $3, reviewed_by = $4::uuid, reviewed_at = now()
		WHERE run_id = $1::uuid AND entry_id = $2::uuid
	`, runID, entryID, decision, actorID)
	return err
}

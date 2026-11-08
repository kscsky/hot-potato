package store

import "context"

type StorageStats struct {
	ObjectCount int64
	TotalBytes  int64
}

func (s *Store) WorkspaceStorageStats(
	ctx context.Context, db DB, workspaceID string,
) (StorageStats, error) {
	var stats StorageStats
	err := db.QueryRow(ctx, `
		SELECT count(*)::bigint, COALESCE(sum(size_bytes), 0)::bigint
		FROM (
		    SELECT size_bytes FROM run_artifacts WHERE workspace_id = $1::uuid
		    UNION ALL
		    SELECT size_bytes FROM issue_attachments WHERE workspace_id = $1::uuid
		) objects
	`, workspaceID).Scan(&stats.ObjectCount, &stats.TotalBytes)
	return stats, err
}

package store

import "context"

type SystemStats struct {
	QueuedRuns     int
	RunningRuns    int
	OnlineRuntimes int
	TotalRuntimes  int
}

func (s *Store) SystemStats(ctx context.Context, db DB) (SystemStats, error) {
	var stats SystemStats
	err := db.QueryRow(ctx, `
		SELECT
			(SELECT count(*) FROM runs WHERE status = 'queued'),
			(SELECT count(*) FROM runs WHERE status = 'running'),
			(SELECT count(*) FROM runtimes
			 WHERE revoked_at IS NULL AND status = 'online'
			   AND last_seen_at > now() - interval '30 seconds'),
			(SELECT count(*) FROM runtimes WHERE revoked_at IS NULL)
	`).Scan(&stats.QueuedRuns, &stats.RunningRuns, &stats.OnlineRuntimes, &stats.TotalRuntimes)
	return stats, err
}

func (s *Store) RunStatusCounts(ctx context.Context, db DB) (map[string]int, error) {
	rows, err := db.Query(ctx, `SELECT status, count(*)::int FROM runs GROUP BY status`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	counts := map[string]int{}
	for rows.Next() {
		var status string
		var count int
		if err := rows.Scan(&status, &count); err != nil {
			return nil, err
		}
		counts[status] = count
	}
	return counts, rows.Err()
}

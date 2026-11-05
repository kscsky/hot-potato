package httpapi

import (
	"context"
	"net/http"
	"time"
)

type statuszQueue struct {
	Queued  int `json:"queued"`
	Running int `json:"running"`
}

type statuszRuntimes struct {
	Online int `json:"online"`
	Total  int `json:"total"`
}

type statuszResponse struct {
	Status    string          `json:"status"`
	Instance  string          `json:"instance"`
	Release   string          `json:"release"`
	Database  string          `json:"database"`
	Queue     statuszQueue    `json:"queue"`
	Runtimes  statuszRuntimes `json:"runtimes"`
	StartedAt time.Time       `json:"started_at"`
}

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()

	if s.store == nil || s.db == nil {
		writeJSON(w, http.StatusServiceUnavailable, statuszResponse{
			Status: "unavailable", Instance: s.cfg.InstanceID,
			Release: s.cfg.Release, Database: "unavailable", StartedAt: s.startedAt,
		})
		return
	}
	if err := s.db.Ping(ctx); err != nil {
		s.logger.Warn("status database check failed",
			"request_id", RequestIDFrom(r.Context()), "error", err)
		writeJSON(w, http.StatusServiceUnavailable, statuszResponse{
			Status: "unavailable", Instance: s.cfg.InstanceID,
			Release: s.cfg.Release, Database: "unavailable", StartedAt: s.startedAt,
		})
		return
	}
	stats, err := s.store.SystemStats(ctx, s.store.Pool)
	if err != nil {
		s.logger.Warn("status stats failed",
			"request_id", RequestIDFrom(r.Context()), "error", err)
		writeJSON(w, http.StatusServiceUnavailable, statuszResponse{
			Status: "unavailable", Instance: s.cfg.InstanceID,
			Release: s.cfg.Release, Database: "unavailable", StartedAt: s.startedAt,
		})
		return
	}
	writeJSON(w, http.StatusOK, statuszResponse{
		Status: "ok", Instance: s.cfg.InstanceID,
		Release: s.cfg.Release, Database: "ok",
		Queue: statuszQueue{
			Queued: stats.QueuedRuns, Running: stats.RunningRuns,
		},
		Runtimes: statuszRuntimes{
			Online: stats.OnlineRuntimes, Total: stats.TotalRuntimes,
		},
		StartedAt: s.startedAt,
	})
}

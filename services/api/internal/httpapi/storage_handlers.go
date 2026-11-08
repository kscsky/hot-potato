package httpapi

import (
	"net/http"

	"hotpotato/api/internal/apperr"
)

type storageStatusDTO struct {
	Backend       string `json:"backend"`
	Healthy       bool   `json:"healthy"`
	ObjectCount   int64  `json:"object_count"`
	TotalBytes    int64  `json:"total_bytes"`
	RetentionDays int    `json:"retention_days"`
}

func (s *Server) handleStorageStatus(w http.ResponseWriter, r *http.Request) {
	workspace, membership, ok := s.agentContext(w, r)
	if !ok {
		return
	}
	if !requireManage(membership) {
		s.writeServiceError(w, r, apperr.Forbidden("forbidden", "只有工作区所有者和管理员可以查看存储状态。"))
		return
	}
	status, err := s.storage.Status(r.Context(), workspace.ID)
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, storageStatusDTO{
		Backend: status.Backend, Healthy: status.Healthy,
		ObjectCount: status.ObjectCount, TotalBytes: status.TotalBytes,
		RetentionDays: s.cfg.RunEventRetentionDays,
	})
}

func (s *Server) handleVerifyStorage(w http.ResponseWriter, r *http.Request) {
	workspace, membership, ok := s.agentContext(w, r)
	if !ok {
		return
	}
	if !requireManage(membership) {
		s.writeServiceError(w, r, apperr.Forbidden("forbidden", "只有工作区所有者和管理员可以验证存储。"))
		return
	}
	if err := s.storage.Verify(r.Context(), workspace.ID); err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, okResponse{OK: true})
}

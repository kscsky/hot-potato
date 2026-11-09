package httpapi

import (
	"net/http"
	"strconv"

	"hotpotato/api/internal/apperr"
)

func (s *Server) handleListRuntimes(w http.ResponseWriter, r *http.Request) {
	workspace, ok := workspaceFrom(r.Context())
	if !ok {
		s.writeServiceError(w, r, apperr.WorkspaceNotFound())
		return
	}
	runtimes, err := s.runtimes.List(r.Context(), workspace.ID)
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	items := make([]runtimeDTO, 0, len(runtimes))
	for _, runtime := range runtimes {
		items = append(items, toRuntimeDTO(runtime))
	}
	writeData(w, http.StatusOK, runtimesResponse{Runtimes: items})
}

func (s *Server) handleCreateRuntime(w http.ResponseWriter, r *http.Request) {
	workspace, membership, ok := s.agentContext(w, r)
	if !ok {
		return
	}
	if !requireManage(membership) {
		s.writeServiceError(w, r, apperr.Forbidden("forbidden", "只有工作区所有者和管理员可以创建运行时。"))
		return
	}
	var req createRuntimeRequest
	if err := decodeJSON(w, r, &req); err != nil {
		s.writeServiceError(w, r, apperr.BadRequest("invalid_json", "请发送合法的 JSON 对象。"))
		return
	}
	created, err := s.runtimes.Create(r.Context(), workspace.ID, membership.UserID, req.Name)
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusCreated, createRuntimeResponse{
		Runtime: toRuntimeDTO(created.Runtime),
		Token:   created.Token,
	})
}

func (s *Server) handleRotateRuntime(w http.ResponseWriter, r *http.Request) {
	workspace, membership, ok := s.agentContext(w, r)
	if !ok {
		return
	}
	if !requireManage(membership) {
		s.writeServiceError(w, r, apperr.Forbidden("forbidden", "只有工作区所有者和管理员可以轮换运行时令牌。"))
		return
	}
	rotated, err := s.runtimes.Rotate(r.Context(), workspace.ID, r.PathValue("runtimeID"))
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, createRuntimeResponse{
		Runtime: toRuntimeDTO(rotated.Runtime),
		Token:   rotated.Token,
	})
}

type setRuntimeAdaptersRequest struct {
	DisabledAdapters []string `json:"disabled_adapters"`
}

func (s *Server) handleSetRuntimeAdapters(w http.ResponseWriter, r *http.Request) {
	workspace, membership, ok := s.agentContext(w, r)
	if !ok {
		return
	}
	if !requireManage(membership) {
		s.writeServiceError(w, r, apperr.Forbidden("forbidden", "只有工作区所有者和管理员可以调整适配器展示。"))
		return
	}
	var req setRuntimeAdaptersRequest
	if err := decodeJSON(w, r, &req); err != nil {
		s.writeServiceError(w, r, apperr.BadRequest("invalid_json", "请发送合法的 JSON 对象。"))
		return
	}
	runtime, err := s.runtimes.SetDisabledAdapters(
		r.Context(), workspace.ID, r.PathValue("runtimeID"), req.DisabledAdapters,
	)
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, runtimeResponse{Runtime: toRuntimeDTO(runtime)})
}

func (s *Server) handleSetDefaultRuntime(w http.ResponseWriter, r *http.Request) {
	workspace, membership, ok := s.agentContext(w, r)
	if !ok {
		return
	}
	if !requireManage(membership) {
		s.writeServiceError(w, r, apperr.Forbidden("forbidden", "只有工作区所有者和管理员可以设置默认运行时。"))
		return
	}
	runtime, err := s.runtimes.SetDefault(r.Context(), workspace.ID, r.PathValue("runtimeID"))
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, runtimeResponse{Runtime: toRuntimeDTO(runtime)})
}

func (s *Server) handleRevokeRuntime(w http.ResponseWriter, r *http.Request) {
	workspace, membership, ok := s.agentContext(w, r)
	if !ok {
		return
	}
	if !requireManage(membership) {
		s.writeServiceError(w, r, apperr.Forbidden("forbidden", "只有工作区所有者和管理员可以撤销运行时。"))
		return
	}
	actor, ok := s.issueActor(r)
	if !ok {
		s.writeServiceError(w, r, unauthorizedError())
		return
	}
	if err := s.runtimes.Revoke(r.Context(), workspace.ID, r.PathValue("runtimeID"), actor); err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, okResponse{OK: true})
}

func (s *Server) handleListRuns(w http.ResponseWriter, r *http.Request) {
	workspace, ok := workspaceFrom(r.Context())
	if !ok {
		s.writeServiceError(w, r, apperr.WorkspaceNotFound())
		return
	}
	runs, err := s.execution.ListRuns(r.Context(), workspace.ID, r.PathValue("id"))
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	items := make([]runDTO, 0, len(runs))
	for _, run := range runs {
		items = append(items, toRunDTO(run))
	}
	writeData(w, http.StatusOK, runsResponse{Runs: items})
}

func (s *Server) handleListRunEvents(w http.ResponseWriter, r *http.Request) {
	workspace, ok := workspaceFrom(r.Context())
	if !ok {
		s.writeServiceError(w, r, apperr.WorkspaceNotFound())
		return
	}
	after, _ := strconv.ParseInt(r.URL.Query().Get("after"), 10, 64)
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	events, err := s.execution.ListEvents(
		r.Context(), workspace.ID, r.PathValue("runID"), after, limit,
	)
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	items := make([]runEventDTO, 0, len(events))
	next := after
	for _, event := range events {
		items = append(items, toRunEventDTO(event))
		next = int64(event.Seq)
	}
	writeData(w, http.StatusOK, runEventsResponse{Events: items, NextAfter: next})
}

func (s *Server) handleCancelRun(w http.ResponseWriter, r *http.Request) {
	workspace, actor, ok := s.issueCommandContext(w, r)
	if !ok {
		return
	}
	run, err := s.execution.CancelRun(
		r.Context(), workspace.ID, r.PathValue("runID"), actor,
	)
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, toRunDTO(run))
}

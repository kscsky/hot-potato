package httpapi

import (
	"net/http"
	"strings"

	"hotpotato/api/internal/apperr"
	"hotpotato/api/internal/service"
)

type startClarificationRequest struct {
	TurnID    string `json:"turn_id"`
	RuntimeID string `json:"runtime_id"`
}

type clarificationAnswersRequest struct {
	Answers []service.ClarifyAnswer `json:"answers"`
}

type clarificationRecheckRequest struct {
	Note string `json:"note"`
}

type clarificationResponse struct {
	Clarification *service.ClarifySession `json:"clarification"`
}

func (s *Server) handleGetClarification(w http.ResponseWriter, r *http.Request) {
	workspace, ok := workspaceFrom(r.Context())
	if !ok {
		s.writeServiceError(w, r, apperr.WorkspaceNotFound())
		return
	}
	var (
		session *service.ClarifySession
		err     error
	)
	if turnID := strings.TrimSpace(r.URL.Query().Get("turn_id")); turnID != "" {
		session, err = s.clarifications.GetForTurn(
			r.Context(), workspace.ID, r.PathValue("id"), turnID,
		)
	} else {
		session, err = s.clarifications.Get(r.Context(), workspace.ID, r.PathValue("id"))
	}
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, clarificationResponse{Clarification: session})
}

func (s *Server) handleStartClarification(w http.ResponseWriter, r *http.Request) {
	workspace, actor, ok := s.issueCommandContext(w, r)
	if !ok {
		return
	}
	var req startClarificationRequest
	if err := decodeJSON(w, r, &req); err != nil {
		s.writeServiceError(w, r, apperr.BadRequest("invalid_json", "请发送合法的 JSON 对象。"))
		return
	}
	session, err := s.clarifications.Start(
		r.Context(), workspace.ID, r.PathValue("id"), req.TurnID, req.RuntimeID, actor,
	)
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, clarificationResponse{Clarification: session})
}

func (s *Server) handleClarificationAnswers(w http.ResponseWriter, r *http.Request) {
	workspace, actor, ok := s.issueCommandContext(w, r)
	if !ok {
		return
	}
	var req clarificationAnswersRequest
	if err := decodeJSON(w, r, &req); err != nil {
		s.writeServiceError(w, r, apperr.BadRequest("invalid_json", "请发送合法的 JSON 对象。"))
		return
	}
	session, err := s.clarifications.Answers(
		r.Context(), workspace.ID, r.PathValue("id"), actor, req.Answers,
	)
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, clarificationResponse{Clarification: session})
}

func (s *Server) handleMoreClarification(w http.ResponseWriter, r *http.Request) {
	workspace, actor, ok := s.issueCommandContext(w, r)
	if !ok {
		return
	}
	session, err := s.clarifications.More(r.Context(), workspace.ID, r.PathValue("id"), actor)
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, clarificationResponse{Clarification: session})
}

func (s *Server) handleRecheckClarification(w http.ResponseWriter, r *http.Request) {
	workspace, actor, ok := s.issueCommandContext(w, r)
	if !ok {
		return
	}
	var req clarificationRecheckRequest
	if err := decodeJSON(w, r, &req); err != nil {
		s.writeServiceError(w, r, apperr.BadRequest("invalid_json", "请发送合法的 JSON 对象。"))
		return
	}
	session, err := s.clarifications.Recheck(
		r.Context(), workspace.ID, r.PathValue("id"), actor, req.Note,
	)
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, clarificationResponse{Clarification: session})
}

func (s *Server) handleConfirmClarification(w http.ResponseWriter, r *http.Request) {
	workspace, actor, ok := s.issueCommandContext(w, r)
	if !ok {
		return
	}
	if err := s.clarifications.Confirm(r.Context(), workspace.ID, r.PathValue("id"), actor); err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, daemonStatusResponse{Status: "started"})
}

func (s *Server) handleSkipClarification(w http.ResponseWriter, r *http.Request) {
	workspace, actor, ok := s.issueCommandContext(w, r)
	if !ok {
		return
	}
	if err := s.clarifications.Skip(r.Context(), workspace.ID, r.PathValue("id"), actor); err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, daemonStatusResponse{Status: "started"})
}

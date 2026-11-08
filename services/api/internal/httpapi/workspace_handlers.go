package httpapi

import (
	"net/http"

	"hotpotato/api/internal/apperr"
)

type createWorkspaceRequest struct {
	Name string `json:"name"`
	Slug string `json:"slug"`
}

func (s *Server) handleCreateWorkspace(w http.ResponseWriter, r *http.Request) {
	user, ok := userFrom(r.Context())
	if !ok {
		s.writeServiceError(w, r, unauthorizedError())
		return
	}

	var req createWorkspaceRequest
	if err := decodeJSON(w, r, &req); err != nil {
		s.writeServiceError(w, r, apperr.BadRequest("invalid_json", "请发送合法的 JSON 对象。"))
		return
	}

	workspace, membership, err := s.workspaces.Create(r.Context(), user.ID, req.Name, req.Slug)
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusCreated, toWorkspaceDTO(workspace, membership.Role))
}

func (s *Server) handleListWorkspaces(w http.ResponseWriter, r *http.Request) {
	user, ok := userFrom(r.Context())
	if !ok {
		s.writeServiceError(w, r, unauthorizedError())
		return
	}
	memberships, err := s.workspaces.List(r.Context(), user.ID)
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}

	items := make([]workspaceDTO, 0, len(memberships))
	for _, membership := range memberships {
		items = append(items, workspaceDTO{
			ID:        membership.WorkspaceID,
			Name:      membership.WorkspaceName,
			Slug:      membership.WorkspaceSlug,
			Role:      membership.Role,
			CreatedAt: membership.WorkspaceCreatedAt,
		})
	}
	writeData(w, http.StatusOK, workspacesResponse{Workspaces: items})
}

func (s *Server) handleGetWorkspace(w http.ResponseWriter, r *http.Request) {
	workspace, ok := workspaceFrom(r.Context())
	if !ok {
		s.writeServiceError(w, r, apperr.WorkspaceNotFound())
		return
	}
	membership, ok := membershipFrom(r.Context())
	if !ok {
		s.writeServiceError(w, r, apperr.WorkspaceNotFound())
		return
	}
	writeData(w, http.StatusOK, toWorkspaceDTO(workspace, membership.Role))
}

func (s *Server) handleUpdateWorkspace(w http.ResponseWriter, r *http.Request) {
	workspace, membership, ok := s.agentContext(w, r)
	if !ok {
		return
	}
	if !requireManage(membership) {
		s.writeServiceError(w, r, apperr.Forbidden("forbidden", "只有工作区所有者和管理员可以修改设置。"))
		return
	}
	var req struct {
		Name string `json:"name"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		s.writeServiceError(w, r, apperr.BadRequest("invalid_json", "请发送合法的 JSON 对象。"))
		return
	}
	updated, err := s.workspaces.Rename(r.Context(), workspace.ID, req.Name)
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, toWorkspaceDTO(updated, membership.Role))
}

func (s *Server) handleDeleteWorkspace(w http.ResponseWriter, r *http.Request) {
	workspace, membership, ok := s.agentContext(w, r)
	if !ok {
		return
	}
	if membership.Role != "owner" {
		s.writeServiceError(w, r, apperr.Forbidden("forbidden", "只有工作区所有者可以删除工作区。"))
		return
	}
	var req struct {
		ConfirmSlug string `json:"confirm_slug"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		s.writeServiceError(w, r, apperr.BadRequest("invalid_json", "请发送合法的 JSON 对象。"))
		return
	}
	if err := s.workspaces.Delete(r.Context(), workspace.ID, req.ConfirmSlug); err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, okResponse{OK: true})
}

func (s *Server) handleUpdateMemberRole(w http.ResponseWriter, r *http.Request) {
	workspace, membership, ok := s.agentContext(w, r)
	if !ok {
		return
	}
	if !requireManage(membership) {
		s.writeServiceError(w, r, apperr.Forbidden("forbidden", "只有工作区所有者和管理员可以修改角色。"))
		return
	}
	var req struct {
		Role string `json:"role"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		s.writeServiceError(w, r, apperr.BadRequest("invalid_json", "请发送合法的 JSON 对象。"))
		return
	}
	targetID := r.PathValue("userID")
	if membership.Role != "owner" {
		members, err := s.workspaces.Members(r.Context(), workspace.ID)
		if err != nil {
			s.writeServiceError(w, r, err)
			return
		}
		for _, member := range members {
			if member.UserID == targetID && member.Role == "owner" {
				s.writeServiceError(w, r, apperr.Forbidden("forbidden", "只有所有者可以调整其他所有者。"))
				return
			}
		}
		if req.Role == "owner" {
			s.writeServiceError(w, r, apperr.Forbidden("forbidden", "只有所有者可以任命新的所有者。"))
			return
		}
	}
	if err := s.workspaces.UpdateMemberRole(r.Context(), workspace.ID, targetID, req.Role); err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, okResponse{OK: true})
}

func (s *Server) handleRemoveMember(w http.ResponseWriter, r *http.Request) {
	workspace, membership, ok := s.agentContext(w, r)
	if !ok {
		return
	}
	if !requireManage(membership) {
		s.writeServiceError(w, r, apperr.Forbidden("forbidden", "只有工作区所有者和管理员可以移除成员。"))
		return
	}
	targetID := r.PathValue("userID")
	if membership.Role != "owner" {
		members, err := s.workspaces.Members(r.Context(), workspace.ID)
		if err != nil {
			s.writeServiceError(w, r, err)
			return
		}
		for _, member := range members {
			if member.UserID == targetID && member.Role == "owner" {
				s.writeServiceError(w, r, apperr.Forbidden("forbidden", "只有所有者可以移除其他所有者。"))
				return
			}
		}
	}
	if err := s.workspaces.RemoveMember(r.Context(), workspace.ID, targetID); err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, okResponse{OK: true})
}

func (s *Server) handleMembers(w http.ResponseWriter, r *http.Request) {
	workspace, ok := workspaceFrom(r.Context())
	if !ok {
		s.writeServiceError(w, r, apperr.WorkspaceNotFound())
		return
	}
	members, err := s.workspaces.Members(r.Context(), workspace.ID)
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, membersResponse{Members: toMemberDTOs(members)})
}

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

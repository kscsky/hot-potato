package httpapi

import (
	"net/http"
	"time"

	"hotpotato/api/internal/apperr"
	"hotpotato/api/internal/domain"
	"hotpotato/api/internal/service"
)

type invitationDTO struct {
	ID        string    `json:"id"`
	Email     string    `json:"email"`
	Role      string    `json:"role"`
	CreatedAt time.Time `json:"created_at"`
	ExpiresAt time.Time `json:"expires_at"`
}

type invitationsResponse struct {
	Invitations []invitationDTO `json:"invitations"`
}

type createInvitationRequest struct {
	Email string `json:"email"`
	Role  string `json:"role"`
}

type createInvitationResponse struct {
	Invitation   invitationDTO `json:"invitation"`
	DevAcceptURL string        `json:"dev_accept_url,omitempty"`
}

type acceptInvitationRequest struct {
	Token string `json:"token"`
}

func toInvitationDTO(invitation domain.Invitation) invitationDTO {
	return invitationDTO{
		ID:        invitation.ID,
		Email:     invitation.Email,
		Role:      invitation.Role,
		CreatedAt: invitation.CreatedAt,
		ExpiresAt: invitation.ExpiresAt,
	}
}

func (s *Server) handleListInvitations(w http.ResponseWriter, r *http.Request) {
	workspace, ok := workspaceFrom(r.Context())
	if !ok {
		s.writeServiceError(w, r, apperr.WorkspaceNotFound())
		return
	}
	invitations, err := s.invitations.List(r.Context(), workspace.ID)
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	items := make([]invitationDTO, 0, len(invitations))
	for _, invitation := range invitations {
		items = append(items, toInvitationDTO(invitation))
	}
	writeData(w, http.StatusOK, invitationsResponse{Invitations: items})
}

func (s *Server) handleCreateInvitation(w http.ResponseWriter, r *http.Request) {
	workspace, ok := workspaceFrom(r.Context())
	if !ok {
		s.writeServiceError(w, r, apperr.WorkspaceNotFound())
		return
	}
	membership, ok := membershipFrom(r.Context())
	if !ok || !requireManage(membership) {
		s.writeServiceError(w, r, apperr.Forbidden("forbidden", "只有工作区管理员可以邀请成员。"))
		return
	}
	user, ok := userFrom(r.Context())
	if !ok {
		s.writeServiceError(w, r, unauthorizedError())
		return
	}
	if s.saas != nil {
		if err := s.saas.CheckWorkspaceEntitlement(
			r.Context(), workspace.ID, "member",
		); err != nil {
			s.writeServiceError(w, r, err)
			return
		}
	}

	var req createInvitationRequest
	if err := decodeJSON(w, r, &req); err != nil {
		s.writeServiceError(w, r, apperr.BadRequest("invalid_json", "请发送合法的 JSON 对象。"))
		return
	}
	creation, err := s.invitations.Create(r.Context(), workspace, user, service.CreateInvitationInput{
		Email: req.Email,
		Role:  req.Role,
	})
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusCreated, createInvitationResponse{
		Invitation:   toInvitationDTO(creation.Invitation),
		DevAcceptURL: creation.DevAcceptURL,
	})
}

func (s *Server) handleRevokeInvitation(w http.ResponseWriter, r *http.Request) {
	workspace, ok := workspaceFrom(r.Context())
	if !ok {
		s.writeServiceError(w, r, apperr.WorkspaceNotFound())
		return
	}
	membership, ok := membershipFrom(r.Context())
	if !ok || !requireManage(membership) {
		s.writeServiceError(w, r, apperr.Forbidden("forbidden", "只有工作区管理员可以撤销邀请。"))
		return
	}
	if err := s.invitations.Revoke(r.Context(), workspace.ID, r.PathValue("id")); err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, okResponse{OK: true})
}

func (s *Server) handleAcceptInvitation(w http.ResponseWriter, r *http.Request) {
	user, ok := userFrom(r.Context())
	if !ok {
		s.writeServiceError(w, r, unauthorizedError())
		return
	}
	var req acceptInvitationRequest
	if err := decodeJSON(w, r, &req); err != nil {
		s.writeServiceError(w, r, apperr.BadRequest("invalid_json", "请发送合法的 JSON 对象。"))
		return
	}
	workspace, membership, err := s.invitations.Accept(r.Context(), user, req.Token)
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, toWorkspaceDTO(workspace, membership.Role))
}

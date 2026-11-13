package httpapi

import (
	"time"

	"hotpotato/api/internal/domain"
	"hotpotato/api/internal/service"
)

type userDTO struct {
	ID            string    `json:"id"`
	Email         string    `json:"email"`
	DisplayName   string    `json:"display_name"`
	EmailVerified bool      `json:"email_verified"`
	CreatedAt     time.Time `json:"created_at"`
}

type membershipDTO struct {
	WorkspaceID   string `json:"workspace_id"`
	WorkspaceName string `json:"workspace_name"`
	WorkspaceSlug string `json:"workspace_slug"`
	Role          string `json:"role"`
}

type meResponse struct {
	User               userDTO         `json:"user"`
	Memberships        []membershipDTO `json:"memberships"`
	CSRFToken          string          `json:"csrf_token"`
	DevVerificationURL string          `json:"dev_verification_url,omitempty"`
}

type workspaceDTO struct {
	ID             string    `json:"id"`
	Name           string    `json:"name"`
	Slug           string    `json:"slug"`
	Role           string    `json:"role"`
	DefaultAgentID *string   `json:"default_agent_id"`
	CreatedAt      time.Time `json:"created_at"`
}

type workspacesResponse struct {
	Workspaces []workspaceDTO `json:"workspaces"`
}

type memberDTO struct {
	UserID      string    `json:"user_id"`
	DisplayName string    `json:"display_name"`
	Email       string    `json:"email"`
	Role        string    `json:"role"`
	CreatedAt   time.Time `json:"created_at"`
}

type membersResponse struct {
	Members []memberDTO `json:"members"`
}

type okResponse struct {
	OK bool `json:"ok"`
}

func toUserDTO(user domain.User) userDTO {
	return userDTO{
		ID:            user.ID,
		Email:         user.Email,
		DisplayName:   user.DisplayName,
		EmailVerified: user.EmailVerified(),
		CreatedAt:     user.CreatedAt,
	}
}

func toMembershipDTOs(memberships []domain.MeMembership) []membershipDTO {
	items := make([]membershipDTO, 0, len(memberships))
	for _, membership := range memberships {
		items = append(items, membershipDTO{
			WorkspaceID:   membership.WorkspaceID,
			WorkspaceName: membership.WorkspaceName,
			WorkspaceSlug: membership.WorkspaceSlug,
			Role:          membership.Role,
		})
	}
	return items
}

func toWorkspaceDTO(workspace domain.Workspace, role string) workspaceDTO {
	return workspaceDTO{
		ID:             workspace.ID,
		Name:           workspace.Name,
		Slug:           workspace.Slug,
		Role:           role,
		DefaultAgentID: workspace.DefaultAgentID,
		CreatedAt:      workspace.CreatedAt,
	}
}

func toMemberDTOs(members []domain.MemberView) []memberDTO {
	items := make([]memberDTO, 0, len(members))
	for _, member := range members {
		items = append(items, memberDTO{
			UserID:      member.UserID,
			DisplayName: member.DisplayName,
			Email:       member.Email,
			Role:        member.Role,
			CreatedAt:   member.CreatedAt,
		})
	}
	return items
}

func toAuthMeResponse(result service.AuthResult) meResponse {
	return meResponse{
		User:               toUserDTO(result.User),
		Memberships:        toMembershipDTOs(result.Memberships),
		CSRFToken:          result.CSRFToken,
		DevVerificationURL: result.DevVerificationURL,
	}
}

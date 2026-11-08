package httpapi

import (
	"net/http"
	"time"

	"hotpotato/api/internal/apperr"
	"hotpotato/api/internal/domain"
	"hotpotato/api/internal/service"
)

type deviceSessionDTO struct {
	ID         string    `json:"id"`
	DeviceName string    `json:"device_name"`
	Platform   string    `json:"platform"`
	AppVersion string    `json:"app_version"`
	LastIP     string    `json:"last_ip"`
	LastSeenAt time.Time `json:"last_seen_at"`
	CreatedAt  time.Time `json:"created_at"`
	Current    bool      `json:"current"`
}

type deviceSessionsResponse struct {
	Devices []deviceSessionDTO `json:"devices"`
}

type pushTokenDTO struct {
	ID          string    `json:"id"`
	Provider    string    `json:"provider"`
	Platform    string    `json:"platform"`
	AppVersion  string    `json:"app_version"`
	WorkspaceID *string   `json:"workspace_id"`
	CreatedAt   time.Time `json:"created_at"`
}

func toDeviceSessionDTO(device domain.DeviceSession) deviceSessionDTO {
	return deviceSessionDTO{
		ID: device.ID, DeviceName: device.DeviceName, Platform: device.Platform,
		AppVersion: device.AppVersion, LastIP: device.LastIP,
		LastSeenAt: device.LastSeenAt, CreatedAt: device.CreatedAt, Current: device.Current,
	}
}

func toPushTokenDTO(token domain.PushToken) pushTokenDTO {
	return pushTokenDTO{
		ID: token.ID, Provider: token.Provider, Platform: token.Platform,
		AppVersion: token.AppVersion, WorkspaceID: token.WorkspaceID,
		CreatedAt: token.CreatedAt,
	}
}

func (s *Server) handleListDevices(w http.ResponseWriter, r *http.Request) {
	user, ok := userFrom(r.Context())
	if !ok {
		s.writeServiceError(w, r, unauthorizedError())
		return
	}
	items, err := s.devices.List(r.Context(), user.ID, sessionTokenFrom(r))
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	views := make([]deviceSessionDTO, 0, len(items))
	for _, item := range items {
		views = append(views, toDeviceSessionDTO(item))
	}
	writeData(w, http.StatusOK, deviceSessionsResponse{Devices: views})
}

func (s *Server) handleRevokeDevice(w http.ResponseWriter, r *http.Request) {
	user, ok := userFrom(r.Context())
	if !ok {
		s.writeServiceError(w, r, unauthorizedError())
		return
	}
	if err := s.devices.Revoke(r.Context(), user.ID, r.PathValue("id")); err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, okResponse{OK: true})
}

func (s *Server) handleRegisterPushToken(w http.ResponseWriter, r *http.Request) {
	user, ok := userFrom(r.Context())
	if !ok {
		s.writeServiceError(w, r, unauthorizedError())
		return
	}
	var req struct {
		Provider    string `json:"provider"`
		Token       string `json:"token"`
		Platform    string `json:"platform"`
		AppVersion  string `json:"app_version"`
		WorkspaceID string `json:"workspace_id"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		s.writeServiceError(w, r, apperr.BadRequest("invalid_json", "请发送合法的 JSON 对象。"))
		return
	}
	token, err := s.devices.CreatePushToken(r.Context(), user.ID, service.PushTokenInput{
		Provider: req.Provider, Token: req.Token, Platform: req.Platform,
		AppVersion: req.AppVersion, WorkspaceID: req.WorkspaceID,
	})
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusCreated, toPushTokenDTO(token))
}

func (s *Server) handleDeletePushToken(w http.ResponseWriter, r *http.Request) {
	user, ok := userFrom(r.Context())
	if !ok {
		s.writeServiceError(w, r, unauthorizedError())
		return
	}
	if err := s.devices.DeletePushToken(r.Context(), user.ID, r.PathValue("id")); err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, okResponse{OK: true})
}

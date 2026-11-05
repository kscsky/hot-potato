package httpapi

import (
	"errors"
	"net/http"

	"hotpotato/api/internal/apperr"
	"hotpotato/api/internal/store"
)

func unauthorizedError() *apperr.Error {
	return apperr.Unauthorized()
}

func csrfError() *apperr.Error {
	return apperr.CSRFInvalid()
}

func (s *Server) writeServiceError(w http.ResponseWriter, r *http.Request, err error) {
	var quota *store.QuotaError
	if errors.As(err, &quota) {
		writeJSON(w, http.StatusTooManyRequests, Envelope{
			Error: &ErrorBody{
				Code:    "quota_exceeded",
				Message: quotaMessage(quota),
				Details: map[string]any{
					"kind":    quota.Kind,
					"limit":   quota.Limit,
					"current": quota.Current,
					"window":  quota.Window,
				},
				RequestID: RequestIDFrom(r.Context()),
			},
		})
		return
	}

	var apiErr *apperr.Error
	if errors.As(err, &apiErr) {
		if apiErr.Cause != nil {
			s.logger.Error("request failed",
				"request_id", RequestIDFrom(r.Context()),
				"path", r.URL.Path,
				"error", apiErr.Cause,
			)
		}
		writeJSON(w, apiErr.Status, Envelope{
			Error: &ErrorBody{
				Code:      apiErr.Code,
				Message:   apiErr.Message,
				Fields:    apiErr.Fields,
				RequestID: RequestIDFrom(r.Context()),
			},
		})
		return
	}
	s.logger.Error("unhandled service error",
		"request_id", RequestIDFrom(r.Context()),
		"path", r.URL.Path,
		"error", err,
	)
	writeError(w, r, Errorf(http.StatusInternalServerError, "internal_error", "出了点问题。"))
}

func quotaMessage(quota *store.QuotaError) string {
	switch quota.Kind {
	case "agent_concurrency":
		return "这个智能体的并发运行已达上限，请等当前运行结束后重试。"
	case "daily_runs":
		return "这个工作区今天创建的任务数已达上限。"
	default:
		return "这个工作区的活跃运行已达上限，请稍后重试。"
	}
}

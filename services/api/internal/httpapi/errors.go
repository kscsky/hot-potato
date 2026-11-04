package httpapi

import (
	"errors"
	"net/http"

	"hotpotato/api/internal/apperr"
)

func unauthorizedError() *apperr.Error {
	return apperr.Unauthorized()
}

func csrfError() *apperr.Error {
	return apperr.CSRFInvalid()
}

func (s *Server) writeServiceError(w http.ResponseWriter, r *http.Request, err error) {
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

package httpapi

import (
	"encoding/json"
	"net/http"
)

type Envelope struct {
	Data  any        `json:"data"`
	Error *ErrorBody `json:"error"`
}

type ErrorBody struct {
	Code      string            `json:"code"`
	Message   string            `json:"message"`
	Fields    map[string]string `json:"fields,omitempty"`
	Details   map[string]any    `json:"details,omitempty"`
	RequestID string            `json:"request_id,omitempty"`
}

type APIError struct {
	Status  int
	Code    string
	Message string
	Fields  map[string]string
}

func (e *APIError) Error() string {
	return e.Code + ": " + e.Message
}

func Errorf(status int, code, message string) *APIError {
	return &APIError{Status: status, Code: code, Message: message}
}

func writeData(w http.ResponseWriter, status int, data any) {
	writeJSON(w, status, Envelope{Data: data})
}

func writeError(w http.ResponseWriter, r *http.Request, apiErr *APIError) {
	writeJSON(w, apiErr.Status, Envelope{
		Error: &ErrorBody{
			Code:      apiErr.Code,
			Message:   apiErr.Message,
			Fields:    apiErr.Fields,
			RequestID: RequestIDFrom(r.Context()),
		},
	})
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

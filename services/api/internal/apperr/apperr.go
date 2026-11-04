package apperr

import (
	"fmt"
	"net/http"
)

type Error struct {
	Status  int
	Code    string
	Message string
	Fields  map[string]string
	Cause   error
}

func (e *Error) Error() string {
	if e.Cause != nil {
		return fmt.Sprintf("%s: %s: %v", e.Code, e.Message, e.Cause)
	}
	return e.Code + ": " + e.Message
}

func (e *Error) Unwrap() error {
	return e.Cause
}

func New(status int, code, message string) *Error {
	return &Error{Status: status, Code: code, Message: message}
}

func Validation(fields map[string]string) *Error {
	return &Error{
		Status:  http.StatusBadRequest,
		Code:    "validation_failed",
		Message: "请检查标红的字段。",
		Fields:  fields,
	}
}

func BadRequest(code, message string) *Error {
	return New(http.StatusBadRequest, code, message)
}

func Unauthorized() *Error {
	return New(http.StatusUnauthorized, "unauthorized", "请先登录。")
}

func Forbidden(code, message string) *Error {
	return New(http.StatusForbidden, code, message)
}

func CSRFInvalid() *Error {
	return Forbidden("csrf_invalid", "安全令牌缺失或已过期，请刷新页面后重试。")
}

func NotFound(code, message string) *Error {
	return New(http.StatusNotFound, code, message)
}

func WorkspaceNotFound() *Error {
	return NotFound("workspace_not_found", "找不到工作区")
}

func Conflict(code, message string) *Error {
	return New(http.StatusConflict, code, message)
}

func Internal() *Error {
	return &Error{Status: http.StatusInternalServerError, Code: "internal_error", Message: "出了点问题。"}
}

// Cause keeps the underlying failure for logs while exposing a safe message.
func Cause(err error) *Error {
	return &Error{
		Status:  http.StatusInternalServerError,
		Code:    "internal_error",
		Message: "出了点问题。",
		Cause:   err,
	}
}

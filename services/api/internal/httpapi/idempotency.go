package httpapi

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"strings"
	"time"

	"hotpotato/api/internal/apperr"
)

const idempotencyTTL = 24 * time.Hour

type captureWriter struct {
	header http.Header
	status int
	body   bytes.Buffer
}

func newCaptureWriter() *captureWriter {
	return &captureWriter{header: http.Header{}}
}

func (c *captureWriter) Header() http.Header { return c.header }

func (c *captureWriter) WriteHeader(status int) {
	if c.status == 0 {
		c.status = status
	}
}

func (c *captureWriter) Write(body []byte) (int, error) {
	if c.status == 0 {
		c.status = http.StatusOK
	}
	return c.body.Write(body)
}

func (s *Server) withIdempotency(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.store == nil || isSafeMethod(r.Method) ||
			!strings.HasPrefix(r.URL.Path, "/api/") ||
			strings.HasPrefix(r.URL.Path, "/api/auth/") ||
			strings.HasPrefix(r.URL.Path, "/api/daemon/") {
			next.ServeHTTP(w, r)
			return
		}

		key := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
		if key == "" {
			next.ServeHTTP(w, r)
			return
		}
		user, ok := userFrom(r.Context())
		if !ok {
			next.ServeHTTP(w, r)
			return
		}
		if len(key) > 200 {
			s.writeServiceError(w, r, apperr.BadRequest("invalid_idempotency_key", "Idempotency-Key 最多 200 个字符。"))
			return
		}

		body, err := io.ReadAll(io.LimitReader(r.Body, maxRequestBody+1))
		if err != nil {
			s.writeServiceError(w, r, apperr.BadRequest("invalid_body", "无法读取请求体。"))
			return
		}
		if len(body) > maxRequestBody {
			s.writeServiceError(w, r, apperr.New(http.StatusRequestEntityTooLarge, "payload_too_large", "请求体太大。"))
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(body))

		hashInput := r.Method + " " + r.URL.Path + "\n" + string(body)
		sum := sha256.Sum256([]byte(hashInput))
		requestHash := hex.EncodeToString(sum[:])

		reserved, err := s.store.ReserveIdempotencyKey(
			r.Context(), user.ID, key, r.Method, r.URL.Path, requestHash,
			time.Now().Add(idempotencyTTL),
		)
		if err != nil {
			s.writeServiceError(w, r, apperr.Cause(err))
			return
		}

		if !reserved {
			record, err := s.store.IdempotencyKey(r.Context(), user.ID, key)
			if err != nil {
				s.writeServiceError(w, r, apperr.Cause(err))
				return
			}
			if !record.ExpiresAt.After(time.Now()) {
				if err := s.store.DeleteExpiredIdempotencyKey(r.Context(), user.ID, key); err != nil {
					s.writeServiceError(w, r, apperr.Cause(err))
					return
				}
				reserved, err = s.store.ReserveIdempotencyKey(
					r.Context(), user.ID, key, r.Method, r.URL.Path, requestHash,
					time.Now().Add(idempotencyTTL),
				)
				if err != nil {
					s.writeServiceError(w, r, apperr.Cause(err))
					return
				}
				if !reserved {
					s.writeServiceError(w, r, idempotencyInProgress())
					return
				}
			} else if record.RequestHash != requestHash || record.Method != r.Method || record.Path != r.URL.Path {
				s.writeServiceError(w, r, apperr.Conflict(
					"idempotency_key_reused",
					"这个幂等键已经用于另一个不同的请求。",
				))
				return
			} else if record.ResponseStatus == 0 {
				s.writeServiceError(w, r, idempotencyInProgress())
				return
			} else {
				w.Header().Set("Content-Type", "application/json; charset=utf-8")
				w.Header().Set("Idempotent-Replayed", "true")
				w.WriteHeader(record.ResponseStatus)
				_, _ = w.Write(record.ResponseBody)
				return
			}
		}

		capture := newCaptureWriter()
		completed := false
		defer func() {
			if !completed {
				_ = s.store.DeleteIdempotencyKey(context.WithoutCancel(r.Context()), user.ID, key)
			}
		}()

		next.ServeHTTP(capture, r)
		completed = true

		status := capture.status
		if status == 0 {
			status = http.StatusOK
		}
		if status >= 500 {
			_ = s.store.DeleteIdempotencyKey(context.WithoutCancel(r.Context()), user.ID, key)
		} else {
			if err := s.store.CompleteIdempotencyKey(
				context.WithoutCancel(r.Context()), user.ID, key, status, capture.body.Bytes(),
			); err != nil {
				s.logger.Error("store idempotency response failed", "key", key, "error", err)
			}
		}

		for name, values := range capture.header {
			for _, value := range values {
				w.Header().Add(name, value)
			}
		}
		w.WriteHeader(status)
		_, _ = w.Write(capture.body.Bytes())
	})
}

func idempotencyInProgress() *apperr.Error {
	return apperr.Conflict(
		"idempotency_in_progress",
		"使用这个幂等键的请求还在处理中，请稍后重试。",
	)
}

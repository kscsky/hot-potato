package service

import (
	"context"
	"fmt"
	"log/slog"
	"net/url"
	"strings"
	"time"

	"hotpotato/api/internal/mailer"
)

const emailSendTimeout = 15 * time.Second

// Emailer carries the shared outbound mail configuration for account flows.
type Emailer struct {
	Sender         mailer.Sender
	PublicURL      string
	ExposeDevLinks bool
}

func (e Emailer) link(path, token string) string {
	base := strings.TrimRight(strings.TrimSpace(e.PublicURL), "/")
	if base == "" {
		return ""
	}
	return fmt.Sprintf("%s%s?token=%s", base, path, url.QueryEscape(token))
}

func (e Emailer) send(ctx context.Context, to, subject, body string) {
	if e.Sender == nil {
		return
	}
	sendCtx, cancel := context.WithTimeout(ctx, emailSendTimeout)
	defer cancel()
	if err := e.Sender.Send(sendCtx, mailer.Message{To: to, Subject: subject, Body: body}); err != nil {
		slog.Error("send email", "to", to, "subject", subject, "error", err)
	}
}

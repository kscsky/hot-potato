package service

import (
	"context"
	"time"

	"hotpotato/api/internal/apperr"
	"hotpotato/api/internal/domain"
	"hotpotato/api/internal/store"
)

type Notifications struct {
	Store *store.Store
}

func NewNotifications(st *store.Store) *Notifications {
	return &Notifications{Store: st}
}

func (n *Notifications) List(
	ctx context.Context, userID string, workspaceID *string, unread bool,
	before *time.Time, limit int,
) ([]domain.Notification, error) {
	if limit <= 0 {
		limit = 30
	}
	if limit > 100 {
		limit = 100
	}
	items, err := n.Store.ListNotifications(
		ctx, n.Store.Pool, userID, workspaceID, unread, before, limit,
	)
	if err != nil {
		return nil, apperr.Cause(err)
	}
	return items, nil
}

func (n *Notifications) UnreadCount(
	ctx context.Context, userID string, workspaceID *string,
) (int, error) {
	count, err := n.Store.UnreadNotificationCount(ctx, n.Store.Pool, userID, workspaceID)
	if err != nil {
		return 0, apperr.Cause(err)
	}
	return count, nil
}

func (n *Notifications) MarkRead(ctx context.Context, userID, notificationID string) error {
	ok, err := n.Store.MarkNotificationRead(ctx, n.Store.Pool, userID, notificationID)
	if err != nil {
		return apperr.Cause(err)
	}
	if !ok {
		return apperr.NotFound("notification_not_found", "找不到这条通知。")
	}
	return nil
}

func (n *Notifications) MarkAllRead(
	ctx context.Context, userID string, workspaceID *string,
) (int, error) {
	count, err := n.Store.MarkAllNotificationsRead(ctx, n.Store.Pool, userID, workspaceID)
	if err != nil {
		return 0, apperr.Cause(err)
	}
	return count, nil
}

func (n *Notifications) NotifyTurnAssigned(
	ctx context.Context, tx store.DB, workspaceID, issueID, userID string, actorID *string,
) error {
	if userID == "" {
		return nil
	}
	if actorID != nil && *actorID == userID {
		return nil
	}
	actorKind := "system"
	if actorID != nil {
		actorKind = "user"
	}
	return n.notify(ctx, tx, workspaceID, issueID, nil, "turn_assigned",
		actorKind, actorID, []string{userID})
}

func (n *Notifications) NotifyReviewReady(
	ctx context.Context, tx store.DB, workspaceID, issueID string, actorID *string,
) error {
	recipients, err := n.reviewRecipients(ctx, tx, workspaceID, issueID)
	if err != nil {
		return err
	}
	return n.notify(ctx, tx, workspaceID, issueID, nil, "review_ready",
		"agent", actorID, recipients)
}

func (n *Notifications) NotifyRunFailed(
	ctx context.Context, tx store.DB, workspaceID, issueID string, position int,
) error {
	creator, err := n.Store.IssueCreatorID(ctx, tx, issueID)
	if err != nil {
		return err
	}
	holder, err := n.Store.HumanHolderAfter(ctx, tx, issueID, position)
	if err != nil {
		return err
	}
	recipients := uniqueIDs(creator, holder)
	if len(recipients) == 0 {
		recipients, err = n.Store.WorkspaceOwnerIDs(ctx, tx, workspaceID)
		if err != nil {
			return err
		}
	}
	return n.notify(ctx, tx, workspaceID, issueID, nil, "run_failed",
		"system", nil, recipients)
}

func (n *Notifications) NotifyComment(
	ctx context.Context, tx store.DB, workspaceID string, issue domain.Issue,
	commentID, authorKind string, authorID *string,
) error {
	creator, err := n.Store.IssueCreatorID(ctx, tx, issue.ID)
	if err != nil {
		return err
	}
	holder, err := n.Store.ActiveMemberHolder(ctx, tx, issue.ID)
	if err != nil {
		return err
	}
	recipients := uniqueIDs(creator, holder)
	recipients = removeID(recipients, authorID)
	if len(recipients) == 0 {
		return nil
	}
	return n.notify(ctx, tx, workspaceID, issue.ID, &commentID, "comment_created",
		authorKind, authorID, recipients)
}

func (n *Notifications) reviewRecipients(
	ctx context.Context, tx store.DB, workspaceID, issueID string,
) ([]string, error) {
	creator, err := n.Store.IssueCreatorID(ctx, tx, issueID)
	if err != nil {
		return nil, err
	}
	if creator != "" {
		return []string{creator}, nil
	}
	return n.Store.WorkspaceOwnerIDs(ctx, tx, workspaceID)
}

func (n *Notifications) notify(
	ctx context.Context, tx store.DB, workspaceID, issueID string,
	commentID *string, kind, actorKind string, actorID *string, recipients []string,
) error {
	for _, userID := range recipients {
		notificationID, inserted, err := n.Store.InsertNotification(
			ctx, tx, workspaceID, userID, kind, &issueID, commentID, actorKind, actorID,
		)
		if err != nil {
			return apperr.Cause(err)
		}
		if !inserted {
			continue
		}
		payload := map[string]any{
			"notification_id": notificationID,
			"kind":            kind,
			"issue_id":        issueID,
			"unread":          true,
		}
		if commentID != nil {
			payload["comment_id"] = *commentID
		}
		if err := n.Store.InsertUserOutboxEvent(
			ctx, tx, workspaceID, issueID, userID, "notification.created", payload,
		); err != nil {
			return apperr.Cause(err)
		}
		if err := n.Store.InsertUserOutboxEvent(
			ctx, tx, workspaceID, issueID, userID, "inbox.updated",
			map[string]any{"issue_id": issueID, "kind": kind},
		); err != nil {
			return apperr.Cause(err)
		}
	}
	return nil
}

func uniqueIDs(values ...string) []string {
	seen := map[string]bool{}
	result := []string{}
	for _, value := range values {
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		result = append(result, value)
	}
	return result
}

func removeID(values []string, remove *string) []string {
	if remove == nil {
		return values
	}
	result := values[:0]
	for _, value := range values {
		if value != *remove {
			result = append(result, value)
		}
	}
	return result
}

package service

import (
	"context"
	"sort"
	"strings"
	"unicode/utf8"

	"hotpotato/api/internal/apperr"
	"hotpotato/api/internal/domain"
	"hotpotato/api/internal/store"
)

const maxCommentRunes = 8000

type Comments struct {
	Store    *store.Store
	Notifier *Notifications
}

func NewComments(st *store.Store) *Comments {
	return &Comments{Store: st, Notifier: NewNotifications(st)}
}

func (c *Comments) List(
	ctx context.Context, workspaceID, issueID string, before *string, limit int,
) ([]domain.Comment, error) {
	if _, err := c.Store.IssueByID(ctx, c.Store.Pool, workspaceID, issueID); err != nil {
		if store.IsNotFound(err) {
			return nil, apperr.NotFound("issue_not_found", "找不到任务")
		}
		return nil, apperr.Cause(err)
	}
	if limit <= 0 {
		limit = 50
	}
	if limit > 100 {
		limit = 100
	}
	comments, err := c.Store.ListComments(ctx, c.Store.Pool, issueID, before, limit)
	if err != nil {
		return nil, apperr.Cause(err)
	}
	return comments, nil
}

func (c *Comments) Create(
	ctx context.Context, workspaceID, issueID string, actor Actor, body string,
) (domain.Comment, error) {
	body, err := normalizeCommentBody(body)
	if err != nil {
		return domain.Comment{}, err
	}
	issue, err := c.Store.IssueByID(ctx, c.Store.Pool, workspaceID, issueID)
	if err != nil {
		if store.IsNotFound(err) {
			return domain.Comment{}, apperr.NotFound("issue_not_found", "找不到任务")
		}
		return domain.Comment{}, apperr.Cause(err)
	}

	tx, err := c.Store.Pool.Begin(ctx)
	if err != nil {
		return domain.Comment{}, apperr.Cause(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	comment, err := c.Store.CreateComment(
		ctx, tx, workspaceID, issueID, "user", &actor.UserID, body,
	)
	if err != nil {
		return domain.Comment{}, apperr.Cause(err)
	}
	if err := c.emit(ctx, tx, workspaceID, issueID, "comment.created", comment); err != nil {
		return domain.Comment{}, err
	}
	if err := c.Notifier.NotifyComment(
		ctx, tx, workspaceID, issue, comment.ID, "user", &actor.UserID,
	); err != nil {
		return domain.Comment{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return domain.Comment{}, apperr.Cause(err)
	}
	return comment, nil
}

func (c *Comments) Update(
	ctx context.Context, workspaceID, issueID, commentID string, actor Actor, body string,
) (domain.Comment, error) {
	body, err := normalizeCommentBody(body)
	if err != nil {
		return domain.Comment{}, err
	}

	tx, err := c.Store.Pool.Begin(ctx)
	if err != nil {
		return domain.Comment{}, apperr.Cause(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	existing, err := c.Store.CommentByIDForUpdate(ctx, tx, workspaceID, issueID, commentID)
	if err != nil {
		return domain.Comment{}, commentNotFound(err)
	}
	if existing.DeletedAt != nil {
		return domain.Comment{}, apperr.NotFound("comment_not_found", "找不到这条评论")
	}
	if existing.AuthorKind != "user" || existing.AuthorID != actor.UserID {
		return domain.Comment{}, apperr.Forbidden("forbidden", "只能编辑自己的评论。")
	}
	updated, err := c.Store.UpdateComment(ctx, tx, workspaceID, issueID, commentID, body)
	if err != nil {
		return domain.Comment{}, apperr.Cause(err)
	}
	if err := c.emit(ctx, tx, workspaceID, issueID, "comment.updated", updated); err != nil {
		return domain.Comment{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return domain.Comment{}, apperr.Cause(err)
	}
	return updated, nil
}

func (c *Comments) Delete(
	ctx context.Context, workspaceID, issueID, commentID string, actor Actor,
) error {
	tx, err := c.Store.Pool.Begin(ctx)
	if err != nil {
		return apperr.Cause(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	existing, err := c.Store.CommentByIDForUpdate(ctx, tx, workspaceID, issueID, commentID)
	if err != nil {
		return commentNotFound(err)
	}
	if existing.AuthorKind != "user" || existing.AuthorID != actor.UserID {
		if !actor.CanManage {
			return apperr.Forbidden("forbidden", "只有作者本人或工作区管理员可以删除评论。")
		}
	}
	if existing.DeletedAt == nil {
		if err := c.Store.SoftDeleteComment(ctx, tx, workspaceID, issueID, commentID); err != nil {
			return apperr.Cause(err)
		}
		payload := map[string]any{
			"comment_id": commentID,
			"issue_id":   issueID,
		}
		if err := c.Store.InsertOutboxEvent(
			ctx, tx, workspaceID, issueID, "comment.deleted", payload,
		); err != nil {
			return apperr.Cause(err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return apperr.Cause(err)
	}
	return nil
}

func (c *Comments) emit(
	ctx context.Context, tx store.DB, workspaceID, issueID, eventType string,
	comment domain.Comment,
) error {
	payload := map[string]any{
		"comment_id":   comment.ID,
		"issue_id":     issueID,
		"author_kind":  comment.AuthorKind,
		"author_id":    comment.AuthorID,
		"author_label": comment.AuthorLabel,
		"author_color": comment.AuthorColor,
	}
	return c.Store.InsertOutboxEvent(ctx, tx, workspaceID, issueID, eventType, payload)
}

func normalizeCommentBody(body string) (string, error) {
	body = strings.TrimSpace(body)
	if body == "" {
		return "", apperr.Validation(map[string]string{"body": "评论不能为空。"})
	}
	if utf8.RuneCountInString(body) > maxCommentRunes {
		return "", apperr.Validation(map[string]string{"body": "评论最多 8000 个字符。"})
	}
	return body, nil
}

func commentNotFound(err error) error {
	if store.IsNotFound(err) {
		return apperr.NotFound("comment_not_found", "找不到这条评论")
	}
	return apperr.Cause(err)
}

type Inbox struct {
	Store *store.Store
}

func NewInbox(st *store.Store) *Inbox {
	return &Inbox{Store: st}
}

func (i *Inbox) List(
	ctx context.Context, workspaceID, userID string, canManage bool,
) ([]domain.InboxItem, error) {
	items, err := i.Store.InboxItems(ctx, i.Store.Pool, workspaceID, userID, canManage)
	if err != nil {
		return nil, apperr.Cause(err)
	}
	priority := map[string]int{"review": 0, "mine": 1, "failed": 2, "offline": 3}
	filtered := items[:0]
	for _, item := range items {
		if item.Kind != "" {
			filtered = append(filtered, item)
		}
	}
	sort.SliceStable(filtered, func(a, b int) bool {
		left, right := priority[filtered[a].Kind], priority[filtered[b].Kind]
		if left != right {
			return left < right
		}
		return filtered[a].UpdatedAt.After(filtered[b].UpdatedAt)
	})
	return filtered, nil
}

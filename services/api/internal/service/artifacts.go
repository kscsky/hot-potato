package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"hotpotato/api/internal/apperr"
	"hotpotato/api/internal/domain"
	"hotpotato/api/internal/redact"
	"hotpotato/api/internal/storage"
	"hotpotato/api/internal/store"
)

const (
	MaxArtifactBytes = 25 << 20
	MaxDiffBytes     = 5 << 20
	maxArtifactName  = 200
)

type Artifacts struct {
	Store   *store.Store
	Storage storage.Store
}

func NewArtifacts(st *store.Store, objectStorage storage.Store) *Artifacts {
	return &Artifacts{Store: st, Storage: objectStorage}
}

func (a *Artifacts) UploadRun(
	ctx context.Context, runtime domain.Runtime,
	runID, leaseID, kind, name, mimeType string, data []byte,
) (domain.Artifact, error) {
	kind = strings.TrimSpace(kind)
	if kind != "diff" && kind != "file" && kind != "failure" {
		return domain.Artifact{}, apperr.Validation(map[string]string{
			"kind": "产物类型只能是 diff、file 或 failure。",
		})
	}
	run, err := a.Store.RunByID(ctx, a.Store.Pool, runtime.WorkspaceID, runID)
	if err != nil {
		if store.IsNotFound(err) {
			return domain.Artifact{}, apperr.NotFound("run_not_found", "找不到这次运行")
		}
		return domain.Artifact{}, apperr.Internal()
	}
	if run.RuntimeID == nil || *run.RuntimeID != runtime.ID {
		return domain.Artifact{}, apperr.NotFound("run_not_found", "找不到这次运行")
	}
	if run.Status != "running" {
		return domain.Artifact{}, apperr.Conflict("run_state_changed", "这次运行已经结束，不能再上传产物。")
	}
	if run.LeaseID == nil || *run.LeaseID != leaseID {
		return domain.Artifact{}, apperr.Conflict("stale_lease", "租约已失效，请重新领取。")
	}
	if run.LeaseExpiresAt == nil || run.LeaseExpiresAt.Before(time.Now()) {
		return domain.Artifact{}, apperr.Conflict("lease_expired", "租约已过期，请重新领取。")
	}
	limit := int64(MaxArtifactBytes)
	if kind == "diff" {
		limit = MaxDiffBytes
	}
	if int64(len(data)) > limit {
		return domain.Artifact{}, apperr.Validation(map[string]string{
			"file": "产物超过大小限制。",
		})
	}
	name = strings.TrimSpace(name)
	if name == "" {
		if kind == "diff" {
			name = "issue.diff"
		} else {
			name = "artifact"
		}
	}
	if utf8.RuneCountInString(name) > maxArtifactName {
		name = string([]rune(name)[:maxArtifactName])
	}
	mimeType = strings.TrimSpace(mimeType)
	if mimeType == "" {
		mimeType = http.DetectContentType(data)
	}
	data = redactArtifact(mimeType, data)
	sum := sha256.Sum256(data)
	key, err := a.Storage.Save(ctx, runtime.WorkspaceID, "run-"+kind, name, data)
	if err != nil {
		return domain.Artifact{}, apperr.Cause(err)
	}
	artifact, err := a.Store.CreateRunArtifact(
		ctx, a.Store.Pool, run.ID, run.IssueID, runtime.WorkspaceID,
		kind, name, mimeType, int64(len(data)), hex.EncodeToString(sum[:]), key, "",
	)
	if err != nil {
		return domain.Artifact{}, apperr.Cause(err)
	}
	return artifact, nil
}

func (a *Artifacts) ListArtifacts(
	ctx context.Context, workspaceID, issueID string,
) ([]domain.Artifact, error) {
	if _, err := a.Store.IssueByID(ctx, a.Store.Pool, workspaceID, issueID); err != nil {
		if store.IsNotFound(err) {
			return nil, apperr.NotFound("issue_not_found", "找不到任务")
		}
		return nil, apperr.Internal()
	}
	artifacts, err := a.Store.ListIssueArtifacts(ctx, a.Store.Pool, issueID)
	if err != nil {
		return nil, apperr.Cause(err)
	}
	return artifacts, nil
}

func (a *Artifacts) OpenArtifact(
	ctx context.Context, workspaceID, artifactID string,
) (domain.Artifact, io.ReadCloser, error) {
	artifact, err := a.Store.ArtifactByID(ctx, a.Store.Pool, workspaceID, artifactID)
	if err != nil {
		if store.IsNotFound(err) {
			return domain.Artifact{}, nil, apperr.NotFound("artifact_not_found", "找不到这个产物")
		}
		return domain.Artifact{}, nil, apperr.Internal()
	}
	reader, err := a.Storage.Open(ctx, artifact.StorageKey)
	if err != nil {
		return domain.Artifact{}, nil, apperr.Internal()
	}
	return artifact, reader, nil
}

func (a *Artifacts) UploadAttachment(
	ctx context.Context, workspaceID, issueID, userID string,
	commentID *string, name, mimeType string, data []byte,
) (domain.Attachment, error) {
	if _, err := a.Store.IssueByID(ctx, a.Store.Pool, workspaceID, issueID); err != nil {
		if store.IsNotFound(err) {
			return domain.Attachment{}, apperr.NotFound("issue_not_found", "找不到任务")
		}
		return domain.Attachment{}, apperr.Internal()
	}
	if len(data) == 0 {
		return domain.Attachment{}, apperr.Validation(map[string]string{"file": "文件不能为空。"})
	}
	if len(data) > MaxArtifactBytes {
		return domain.Attachment{}, apperr.Validation(map[string]string{"file": "文件不能超过 25 MiB。"})
	}
	if commentID != nil && strings.TrimSpace(*commentID) == "" {
		commentID = nil
	}
	if commentID != nil {
		if _, err := a.Store.CommentByID(
			ctx, a.Store.Pool, workspaceID, issueID, *commentID,
		); err != nil {
			if store.IsNotFound(err) {
				return domain.Attachment{}, apperr.Validation(map[string]string{
					"comment_id": "请选择这条任务下的评论。",
				})
			}
			return domain.Attachment{}, apperr.Internal()
		}
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return domain.Attachment{}, apperr.Validation(map[string]string{"file": "请选择文件。"})
	}
	if utf8.RuneCountInString(name) > maxArtifactName {
		name = string([]rune(name)[:maxArtifactName])
	}
	if strings.TrimSpace(mimeType) == "" {
		mimeType = http.DetectContentType(data)
	}
	data = redactArtifact(mimeType, data)
	sum := sha256.Sum256(data)
	key, err := a.Storage.Save(ctx, workspaceID, "attachment", name, data)
	if err != nil {
		return domain.Attachment{}, apperr.Cause(err)
	}
	attachment, err := a.Store.CreateIssueAttachment(
		ctx, a.Store.Pool, workspaceID, issueID, commentID, userID,
		name, mimeType, int64(len(data)), hex.EncodeToString(sum[:]), key,
	)
	if err != nil {
		return domain.Attachment{}, apperr.Cause(err)
	}
	return attachment, nil
}

func (a *Artifacts) ListAttachments(
	ctx context.Context, workspaceID, issueID string,
) ([]domain.Attachment, error) {
	if _, err := a.Store.IssueByID(ctx, a.Store.Pool, workspaceID, issueID); err != nil {
		if store.IsNotFound(err) {
			return nil, apperr.NotFound("issue_not_found", "找不到任务")
		}
		return nil, apperr.Internal()
	}
	attachments, err := a.Store.ListIssueAttachments(ctx, a.Store.Pool, issueID)
	if err != nil {
		return nil, apperr.Cause(err)
	}
	return attachments, nil
}

func (a *Artifacts) OpenAttachment(
	ctx context.Context, workspaceID, attachmentID string,
) (domain.Attachment, io.ReadCloser, error) {
	attachment, err := a.Store.AttachmentByID(ctx, a.Store.Pool, workspaceID, attachmentID)
	if err != nil {
		if store.IsNotFound(err) {
			return domain.Attachment{}, nil, apperr.NotFound("attachment_not_found", "找不到这个附件")
		}
		return domain.Attachment{}, nil, apperr.Internal()
	}
	reader, err := a.Storage.Open(ctx, attachment.StorageKey)
	if err != nil {
		return domain.Attachment{}, nil, apperr.Internal()
	}
	return attachment, reader, nil
}

func (a *Artifacts) CleanupOrphans(ctx context.Context) (int, error) {
	keys, err := a.Store.ListStorageKeys(ctx, a.Store.Pool)
	if err != nil {
		return 0, apperr.Cause(err)
	}
	removed, err := a.Storage.CleanupOrphans(ctx, keys, time.Now().Add(-time.Hour))
	if err != nil {
		return 0, apperr.Cause(err)
	}
	return removed, nil
}

func redactArtifact(mimeType string, data []byte) []byte {
	lower := strings.ToLower(mimeType)
	if strings.HasPrefix(lower, "text/") || lower == "application/json" ||
		lower == "application/xml" || strings.Contains(lower, "diff") {
		return []byte(redact.Text(string(data)))
	}
	return data
}

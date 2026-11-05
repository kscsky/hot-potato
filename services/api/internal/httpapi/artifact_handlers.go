package httpapi

import (
	"io"
	"mime"
	"net/http"
	"time"

	"hotpotato/api/internal/apperr"
	"hotpotato/api/internal/domain"
	"hotpotato/api/internal/service"
)

type artifactDTO struct {
	ID          string    `json:"id"`
	RunID       string    `json:"run_id"`
	IssueID     string    `json:"issue_id"`
	Kind        string    `json:"kind"`
	Name        string    `json:"name"`
	MimeType    string    `json:"mime_type"`
	SizeBytes   int64     `json:"size_bytes"`
	SHA256      string    `json:"sha256"`
	ExternalURL string    `json:"external_url"`
	CreatedAt   time.Time `json:"created_at"`
}

type artifactsResponse struct {
	Artifacts []artifactDTO `json:"artifacts"`
}

type attachmentDTO struct {
	ID        string    `json:"id"`
	IssueID   string    `json:"issue_id"`
	CommentID *string   `json:"comment_id"`
	Name      string    `json:"name"`
	MimeType  string    `json:"mime_type"`
	SizeBytes int64     `json:"size_bytes"`
	SHA256    string    `json:"sha256"`
	CreatedAt time.Time `json:"created_at"`
}

type attachmentsResponse struct {
	Attachments []attachmentDTO `json:"attachments"`
}

type artifactDiffLineDTO struct {
	Kind    string `json:"kind"`
	Text    string `json:"text"`
	OldLine *int   `json:"old_line"`
	NewLine *int   `json:"new_line"`
}

type artifactDiffDTO struct {
	ArtifactID string                `json:"artifact_id"`
	Truncated  bool                  `json:"truncated"`
	Lines      []artifactDiffLineDTO `json:"lines"`
}

func toArtifactDTO(artifact domain.Artifact) artifactDTO {
	return artifactDTO{
		ID: artifact.ID, RunID: artifact.RunID, IssueID: artifact.IssueID,
		Kind: artifact.Kind, Name: artifact.Name, MimeType: artifact.MimeType,
		SizeBytes: artifact.SizeBytes, SHA256: artifact.SHA256,
		ExternalURL: artifact.ExternalURL, CreatedAt: artifact.CreatedAt,
	}
}

func toAttachmentDTO(attachment domain.Attachment) attachmentDTO {
	return attachmentDTO{
		ID: attachment.ID, IssueID: attachment.IssueID, CommentID: attachment.CommentID,
		Name: attachment.Name, MimeType: attachment.MimeType,
		SizeBytes: attachment.SizeBytes, SHA256: attachment.SHA256,
		CreatedAt: attachment.CreatedAt,
	}
}

func (s *Server) handleDaemonArtifact(w http.ResponseWriter, r *http.Request) {
	runtime, ok := daemonRuntimeFrom(w, r)
	if !ok {
		s.writeServiceError(w, r, invalidDaemonIdentity())
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, int64(service.MaxArtifactBytes)+(1<<20))
	if err := r.ParseMultipartForm(1 << 20); err != nil {
		s.writeServiceError(w, r, apperr.BadRequest("invalid_multipart", "无法解析上传内容。"))
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		s.writeServiceError(w, r, apperr.Validation(map[string]string{"file": "请选择文件。"}))
		return
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, int64(service.MaxArtifactBytes)+1))
	if err != nil {
		s.writeServiceError(w, r, apperr.Internal())
		return
	}
	artifact, err := s.artifacts.UploadRun(
		r.Context(), runtime, r.PathValue("runID"),
		r.FormValue("lease_id"), r.FormValue("kind"),
		r.FormValue("name"), header.Header.Get("Content-Type"), data,
	)
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusCreated, toArtifactDTO(artifact))
}

func (s *Server) handleListArtifacts(w http.ResponseWriter, r *http.Request) {
	workspace, _, ok := s.agentContext(w, r)
	if !ok {
		return
	}
	artifacts, err := s.artifacts.ListArtifacts(r.Context(), workspace.ID, r.PathValue("id"))
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	items := make([]artifactDTO, 0, len(artifacts))
	for _, artifact := range artifacts {
		items = append(items, toArtifactDTO(artifact))
	}
	writeData(w, http.StatusOK, artifactsResponse{Artifacts: items})
}

func (s *Server) handleDownloadArtifact(w http.ResponseWriter, r *http.Request) {
	workspace, _, ok := s.agentContext(w, r)
	if !ok {
		return
	}
	artifact, reader, err := s.artifacts.OpenArtifact(
		r.Context(), workspace.ID, r.PathValue("artifactID"),
	)
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	defer reader.Close()
	w.Header().Set("Content-Type", artifact.MimeType)
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{
		"filename": artifact.Name,
	}))
	w.Header().Set("Cache-Control", "private, max-age=60")
	_, _ = io.Copy(w, reader)
}

func (s *Server) handleArtifactDiff(w http.ResponseWriter, r *http.Request) {
	workspace, _, ok := s.agentContext(w, r)
	if !ok {
		return
	}
	diff, err := s.artifacts.ReadDiff(r.Context(), workspace.ID, r.PathValue("artifactID"))
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	lines := make([]artifactDiffLineDTO, 0, len(diff.Lines))
	for _, line := range diff.Lines {
		lines = append(lines, artifactDiffLineDTO{
			Kind: line.Kind, Text: line.Text,
			OldLine: line.OldLine, NewLine: line.NewLine,
		})
	}
	writeData(w, http.StatusOK, artifactDiffDTO{
		ArtifactID: diff.ArtifactID,
		Truncated:  diff.Truncated,
		Lines:      lines,
	})
}

func (s *Server) handleUploadAttachment(w http.ResponseWriter, r *http.Request) {
	workspace, membership, ok := s.agentContext(w, r)
	if !ok {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, int64(service.MaxArtifactBytes)+(1<<20))
	if err := r.ParseMultipartForm(1 << 20); err != nil {
		s.writeServiceError(w, r, apperr.BadRequest("invalid_multipart", "无法解析上传内容。"))
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		s.writeServiceError(w, r, apperr.Validation(map[string]string{"file": "请选择文件。"}))
		return
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, int64(service.MaxArtifactBytes)+1))
	if err != nil {
		s.writeServiceError(w, r, apperr.Internal())
		return
	}
	var commentID *string
	if value := r.FormValue("comment_id"); value != "" {
		commentID = &value
	}
	attachment, err := s.artifacts.UploadAttachment(
		r.Context(), workspace.ID, r.PathValue("id"), membership.UserID,
		commentID, header.Filename, header.Header.Get("Content-Type"), data,
	)
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusCreated, toAttachmentDTO(attachment))
}

func (s *Server) handleListAttachments(w http.ResponseWriter, r *http.Request) {
	workspace, _, ok := s.agentContext(w, r)
	if !ok {
		return
	}
	attachments, err := s.artifacts.ListAttachments(r.Context(), workspace.ID, r.PathValue("id"))
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	items := make([]attachmentDTO, 0, len(attachments))
	for _, attachment := range attachments {
		items = append(items, toAttachmentDTO(attachment))
	}
	writeData(w, http.StatusOK, attachmentsResponse{Attachments: items})
}

func (s *Server) handleDownloadAttachment(w http.ResponseWriter, r *http.Request) {
	workspace, _, ok := s.agentContext(w, r)
	if !ok {
		return
	}
	attachment, reader, err := s.artifacts.OpenAttachment(
		r.Context(), workspace.ID, r.PathValue("attachmentID"),
	)
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	defer reader.Close()
	w.Header().Set("Content-Type", attachment.MimeType)
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{
		"filename": attachment.Name,
	}))
	w.Header().Set("Cache-Control", "private, max-age=60")
	_, _ = io.Copy(w, reader)
}

package httpapi

import (
	"net/http"
	"strconv"
	"time"

	"hotpotato/api/internal/apperr"
	"hotpotato/api/internal/domain"
	"hotpotato/api/internal/service"
)

type knowledgeEntryDTO struct {
	ID            string     `json:"id"`
	Title         string     `json:"title"`
	Body          string     `json:"body"`
	SourceKind    string     `json:"source_kind"`
	SourceIssueID *string    `json:"source_issue_id"`
	SourceRunID   *string    `json:"source_run_id"`
	CreatedBy     *string    `json:"created_by"`
	CreatedByName string     `json:"created_by_name"`
	CitationCount int        `json:"citation_count"`
	ArchivedAt    *time.Time `json:"archived_at"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
}

type knowledgeResponse struct {
	Entries         []knowledgeEntryDTO `json:"entries"`
	RetrievalMode   string              `json:"retrieval_mode"`
	EmbeddingStatus string              `json:"embedding_status"`
}

type knowledgeRequest struct {
	Title string `json:"title"`
	Body  string `json:"body"`
}

type knowledgeDepositRequest struct {
	IssueID string  `json:"issue_id"`
	RunID   *string `json:"run_id"`
	Title   string  `json:"title"`
	Body    string  `json:"body"`
}

type citationDTO struct {
	EntryID   string    `json:"entry_id"`
	ChunkID   string    `json:"chunk_id"`
	Label     string    `json:"label"`
	Title     string    `json:"title"`
	Score     float64   `json:"score"`
	Cited     bool      `json:"cited"`
	CreatedAt time.Time `json:"created_at"`
}

type citationsResponse struct {
	Citations []citationDTO `json:"citations"`
}

type issuePatchRequest struct {
	KnowledgeDisabled *bool   `json:"knowledge_disabled"`
	RepositoryID      *string `json:"repository_id"`
	ProjectID         *string `json:"project_id"`
}

func toKnowledgeEntryDTO(entry domain.KnowledgeEntry) knowledgeEntryDTO {
	return knowledgeEntryDTO{
		ID: entry.ID, Title: entry.Title, Body: entry.Body,
		SourceKind: entry.SourceKind, SourceIssueID: entry.SourceIssueID,
		SourceRunID: entry.SourceRunID, CreatedBy: entry.CreatedBy,
		CreatedByName: entry.CreatedByName, CitationCount: entry.CitationCount,
		ArchivedAt: entry.ArchivedAt, CreatedAt: entry.CreatedAt, UpdatedAt: entry.UpdatedAt,
	}
}

func (s *Server) handleListKnowledge(w http.ResponseWriter, r *http.Request) {
	workspace, _, ok := s.agentContext(w, r)
	if !ok {
		return
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	result, err := s.knowledge.List(
		r.Context(), workspace.ID, r.URL.Query().Get("query"), limit,
		r.URL.Query().Get("mode"),
	)
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	items := make([]knowledgeEntryDTO, 0, len(result.Entries))
	for _, entry := range result.Entries {
		items = append(items, toKnowledgeEntryDTO(entry))
	}
	writeData(w, http.StatusOK, knowledgeResponse{
		Entries: items, RetrievalMode: result.RetrievalMode,
		EmbeddingStatus: result.EmbeddingStatus,
	})
}

type embeddingStatusDTO struct {
	Indexed int    `json:"indexed"`
	Pending int    `json:"pending"`
	Failed  int    `json:"failed"`
	Model   string `json:"model"`
	Dims    int    `json:"dims"`
}

type reindexJobDTO struct {
	ID          string     `json:"id"`
	WorkspaceID string     `json:"workspace_id"`
	Status      string     `json:"status"`
	Total       int        `json:"total"`
	Processed   int        `json:"processed"`
	Failed      int        `json:"failed"`
	Model       string     `json:"model"`
	Error       string     `json:"error"`
	CreatedAt   time.Time  `json:"created_at"`
	FinishedAt  *time.Time `json:"finished_at"`
}

func toReindexJobDTO(job domain.ReindexJob) reindexJobDTO {
	return reindexJobDTO{
		ID: job.ID, WorkspaceID: job.WorkspaceID, Status: job.Status,
		Total: job.Total, Processed: job.Processed, Failed: job.Failed,
		Model: job.Model, Error: job.Error,
		CreatedAt: job.CreatedAt, FinishedAt: job.FinishedAt,
	}
}

func (s *Server) handleKnowledgeIndexStatus(w http.ResponseWriter, r *http.Request) {
	workspace, _, ok := s.agentContext(w, r)
	if !ok {
		return
	}
	if s.knowledge.Memory == nil {
		writeData(w, http.StatusOK, embeddingStatusDTO{Model: "disabled"})
		return
	}
	status, err := s.knowledge.Memory.Status(r.Context(), workspace.ID)
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, embeddingStatusDTO{
		Indexed: status.Indexed, Pending: status.Pending,
		Failed: status.Failed, Model: status.Model, Dims: status.Dims,
	})
}

func (s *Server) handleKnowledgeReindex(w http.ResponseWriter, r *http.Request) {
	workspace, membership, ok := s.agentContext(w, r)
	if !ok {
		return
	}
	if !requireManage(membership) {
		s.writeServiceError(w, r, apperr.Forbidden("forbidden", "只有工作区所有者和管理员可以重建索引。"))
		return
	}
	if s.knowledge.Memory == nil {
		s.writeServiceError(w, r, apperr.New(503, "semantic_memory_disabled", "语义索引未启用。"))
		return
	}
	var req struct {
		EntryIDs []string `json:"entry_ids"`
		Confirm  bool     `json:"confirm"`
	}
	if err := decodeOptionalJSON(w, r, &req); err != nil {
		s.writeServiceError(w, r, apperr.BadRequest("invalid_json", "请发送合法的 JSON 对象。"))
		return
	}
	if len(req.EntryIDs) == 0 && !req.Confirm {
		s.writeServiceError(w, r, apperr.Validation(map[string]string{
			"confirm": "全量重建需要 confirm=true。",
		}))
		return
	}
	job, err := s.knowledge.Memory.StartReindex(
		r.Context(), workspace.ID, membership.UserID, req.EntryIDs,
	)
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusAccepted, toReindexJobDTO(job))
}

func (s *Server) handleKnowledgeReindexStatus(w http.ResponseWriter, r *http.Request) {
	workspace, membership, ok := s.agentContext(w, r)
	if !ok {
		return
	}
	if !requireManage(membership) {
		s.writeServiceError(w, r, apperr.Forbidden("forbidden", "只有工作区所有者和管理员可以查看重建任务。"))
		return
	}
	if s.knowledge.Memory == nil {
		s.writeServiceError(w, r, apperr.New(503, "semantic_memory_disabled", "语义索引未启用。"))
		return
	}
	job, err := s.knowledge.Memory.GetJob(r.Context(), workspace.ID, r.PathValue("jobID"))
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, toReindexJobDTO(job))
}

func (s *Server) handleCreateKnowledge(w http.ResponseWriter, r *http.Request) {
	workspace, membership, ok := s.agentContext(w, r)
	if !ok {
		return
	}
	var req knowledgeRequest
	if err := decodeJSON(w, r, &req); err != nil {
		s.writeServiceError(w, r, apperr.BadRequest("invalid_json", "请发送合法的 JSON 对象。"))
		return
	}
	entry, err := s.knowledge.Create(
		r.Context(), workspace.ID, membership.UserID,
		service.KnowledgeInput{Title: req.Title, Body: req.Body},
	)
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusCreated, toKnowledgeEntryDTO(entry))
}

func (s *Server) handleGetKnowledge(w http.ResponseWriter, r *http.Request) {
	workspace, _, ok := s.agentContext(w, r)
	if !ok {
		return
	}
	entry, err := s.knowledge.Get(r.Context(), workspace.ID, r.PathValue("id"))
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, toKnowledgeEntryDTO(entry))
}

func (s *Server) handleUpdateKnowledge(w http.ResponseWriter, r *http.Request) {
	workspace, membership, ok := s.agentContext(w, r)
	if !ok {
		return
	}
	entry, err := s.knowledge.Get(r.Context(), workspace.ID, r.PathValue("id"))
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	if !membership.CanManage() &&
		(entry.CreatedBy == nil || *entry.CreatedBy != membership.UserID) {
		s.writeServiceError(w, r, apperr.Forbidden("forbidden", "只有创建者或工作区管理者可以修改这条记忆。"))
		return
	}
	var req knowledgeRequest
	if err := decodeJSON(w, r, &req); err != nil {
		s.writeServiceError(w, r, apperr.BadRequest("invalid_json", "请发送合法的 JSON 对象。"))
		return
	}
	updated, err := s.knowledge.Update(
		r.Context(), workspace.ID, entry.ID,
		service.KnowledgeInput{Title: req.Title, Body: req.Body},
	)
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, toKnowledgeEntryDTO(updated))
}

func (s *Server) handleArchiveKnowledge(w http.ResponseWriter, r *http.Request) {
	workspace, membership, ok := s.agentContext(w, r)
	if !ok {
		return
	}
	entry, err := s.knowledge.Get(r.Context(), workspace.ID, r.PathValue("id"))
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	if !membership.CanManage() &&
		(entry.CreatedBy == nil || *entry.CreatedBy != membership.UserID) {
		s.writeServiceError(w, r, apperr.Forbidden("forbidden", "只有创建者或工作区管理者可以归档这条记忆。"))
		return
	}
	if err := s.knowledge.Archive(r.Context(), workspace.ID, entry.ID); err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, map[string]bool{"archived": true})
}

func (s *Server) handleDepositKnowledge(w http.ResponseWriter, r *http.Request) {
	workspace, membership, ok := s.agentContext(w, r)
	if !ok {
		return
	}
	var req knowledgeDepositRequest
	if err := decodeJSON(w, r, &req); err != nil {
		s.writeServiceError(w, r, apperr.BadRequest("invalid_json", "请发送合法的 JSON 对象。"))
		return
	}
	entry, err := s.knowledge.Deposit(r.Context(), workspace.ID, membership.UserID,
		service.DepositInput{
			IssueID: req.IssueID, RunID: req.RunID, Title: req.Title, Body: req.Body,
		})
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusCreated, toKnowledgeEntryDTO(entry))
}

func (s *Server) handleRunCitations(w http.ResponseWriter, r *http.Request) {
	workspace, _, ok := s.agentContext(w, r)
	if !ok {
		return
	}
	citations, err := s.knowledge.Citations(r.Context(), workspace.ID, r.PathValue("runID"))
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	items := make([]citationDTO, 0, len(citations))
	for _, citation := range citations {
		items = append(items, citationDTO{
			EntryID: citation.EntryID, ChunkID: citation.ChunkID,
			Label: citation.Label, Title: citation.Title, Score: citation.Score,
			Cited: citation.Cited, CreatedAt: citation.CreatedAt,
		})
	}
	writeData(w, http.StatusOK, citationsResponse{Citations: items})
}

func (s *Server) handlePatchIssue(w http.ResponseWriter, r *http.Request) {
	workspace, membership, ok := s.agentContext(w, r)
	if !ok {
		return
	}
	if !membership.CanManage() {
		s.writeServiceError(w, r, apperr.Forbidden("forbidden", "只有工作区所有者和管理员可以修改记忆开关。"))
		return
	}
	var req issuePatchRequest
	if err := decodeJSON(w, r, &req); err != nil {
		s.writeServiceError(w, r, apperr.BadRequest("invalid_json", "请发送合法的 JSON 对象。"))
		return
	}
	if req.KnowledgeDisabled == nil && req.RepositoryID == nil && req.ProjectID == nil {
		s.writeServiceError(w, r, apperr.Validation(map[string]string{
			"knowledge_disabled": "请指定要修改的字段。",
		}))
		return
	}
	if req.KnowledgeDisabled != nil {
		if err := s.issues.SetKnowledgeDisabled(
			r.Context(), workspace.ID, r.PathValue("id"), *req.KnowledgeDisabled,
		); err != nil {
			s.writeServiceError(w, r, err)
			return
		}
	}
	if req.RepositoryID != nil {
		if err := s.issues.SetRepository(
			r.Context(), workspace.ID, r.PathValue("id"), *req.RepositoryID,
		); err != nil {
			s.writeServiceError(w, r, err)
			return
		}
	}
	if req.ProjectID != nil {
		if err := s.issues.SetProject(
			r.Context(), workspace.ID, r.PathValue("id"), *req.ProjectID,
		); err != nil {
			s.writeServiceError(w, r, err)
			return
		}
	}
	detail, err := s.issues.Get(r.Context(), workspace.ID, r.PathValue("id"))
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, toIssueDetailDTO(detail))
}

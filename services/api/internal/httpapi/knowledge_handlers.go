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
	ID             string     `json:"id"`
	Title          string     `json:"title"`
	Body           string     `json:"body"`
	Kind           string     `json:"kind"`
	SourceKind     string     `json:"source_kind"`
	SourceIssueID  *string    `json:"source_issue_id"`
	SourceRunID    *string    `json:"source_run_id"`
	CreatedBy      *string    `json:"created_by"`
	CreatedByName  string     `json:"created_by_name"`
	CitationCount  int        `json:"citation_count"`
	PublishedAt    *time.Time `json:"published_at"`
	ArchivedAt     *time.Time `json:"archived_at"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`
	IndexStatus    string     `json:"index_status"`
	IndexError     string     `json:"index_error"`
	IndexModel     string     `json:"index_model"`
	IndexDims      int        `json:"index_dims"`
	IndexChunks    int        `json:"index_chunks"`
	EmbeddedChunks int        `json:"embedded_chunks"`
	IndexedAt      *time.Time `json:"indexed_at"`
}

type knowledgeResponse struct {
	Entries         []knowledgeEntryDTO        `json:"entries"`
	Counts          domain.KnowledgeCounts     `json:"counts"`
	RetrievalMode   string                     `json:"retrieval_mode"`
	EmbeddingStatus string                     `json:"embedding_status"`
	Retrieval       *domain.KnowledgeRetrieval `json:"retrieval,omitempty"`
}

type knowledgeRequest struct {
	Title     string `json:"title"`
	Body      string `json:"body"`
	Kind      string `json:"kind"`
	Published *bool  `json:"published"`
}

type knowledgeDepositRequest struct {
	IssueID string  `json:"issue_id"`
	RunID   *string `json:"run_id"`
	Title   string  `json:"title"`
	Body    string  `json:"body"`
	Kind    string  `json:"kind"`
}

type citationDTO struct {
	EntryID         string     `json:"entry_id"`
	ChunkID         string     `json:"chunk_id"`
	Label           string     `json:"label"`
	Title           string     `json:"title"`
	Score           float64    `json:"score"`
	SemanticScore   *float64   `json:"semantic_score"`
	KeywordScore    *float64   `json:"keyword_score"`
	RRFScore        float64    `json:"rrf_score"`
	Cited           bool       `json:"cited"`
	EffectiveCited  bool       `json:"effective_cited"`
	ReviewState     string     `json:"review_state"`
	ReviewedBy      *string    `json:"reviewed_by"`
	ReviewedByName  string     `json:"reviewed_by_name"`
	ReviewedAt      *time.Time `json:"reviewed_at"`
	MentionCount    int        `json:"mention_count"`
	MentionExcerpts []string   `json:"mention_excerpts"`
	NeedsReview     bool       `json:"needs_review"`
	CreatedAt       time.Time  `json:"created_at"`
}

type citationsResponse struct {
	Citations           []citationDTO             `json:"citations"`
	Retrieval           domain.KnowledgeRetrieval `json:"retrieval"`
	StructuredCitations []string                  `json:"structured_citations"`
}

type issuePatchRequest struct {
	KnowledgeDisabled *bool   `json:"knowledge_disabled"`
	RepositoryID      *string `json:"repository_id"`
	ProjectID         *string `json:"project_id"`
}

func toKnowledgeEntryDTO(entry domain.KnowledgeEntry) knowledgeEntryDTO {
	return knowledgeEntryDTO{
		ID: entry.ID, Title: entry.Title, Body: entry.Body, Kind: entry.Kind,
		SourceKind: entry.SourceKind, SourceIssueID: entry.SourceIssueID,
		SourceRunID: entry.SourceRunID, CreatedBy: entry.CreatedBy,
		CreatedByName: entry.CreatedByName, CitationCount: entry.CitationCount,
		PublishedAt: entry.PublishedAt, ArchivedAt: entry.ArchivedAt,
		CreatedAt: entry.CreatedAt, UpdatedAt: entry.UpdatedAt,
		IndexStatus: entry.IndexStatus, IndexError: entry.IndexError,
		IndexModel: entry.IndexModel, IndexDims: entry.IndexDims,
		IndexChunks: entry.IndexChunks, EmbeddedChunks: entry.EmbeddedChunks,
		IndexedAt: entry.IndexedAt,
	}
}

func (s *Server) handleRetryKnowledgeIndex(w http.ResponseWriter, r *http.Request) {
	workspace, membership, ok := s.agentContext(w, r)
	if !ok {
		return
	}
	entry, err := s.knowledge.Get(r.Context(), workspace.ID, r.PathValue("id"))
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	if !canEditKnowledge(membership, entry) {
		s.writeServiceError(w, r, apperr.Forbidden("forbidden", "只有创建者或工作区管理者可以重建这条知识的索引。"))
		return
	}
	indexed, err := s.knowledge.RetryIndex(r.Context(), workspace.ID, entry.ID)
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, toKnowledgeEntryDTO(indexed))
}

func (s *Server) handleListKnowledge(w http.ResponseWriter, r *http.Request) {
	workspace, _, ok := s.agentContext(w, r)
	if !ok {
		return
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	result, err := s.knowledge.List(
		r.Context(), workspace.ID, r.URL.Query().Get("query"), limit,
		r.URL.Query().Get("mode"), r.URL.Query().Get("status"),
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
		Entries: items, Counts: result.Counts, RetrievalMode: result.RetrievalMode,
		EmbeddingStatus: result.EmbeddingStatus, Retrieval: result.Retrieval,
	})
}

type embeddingStatusDTO struct {
	Indexed   int            `json:"indexed"`
	Pending   int            `json:"pending"`
	Failed    int            `json:"failed"`
	Model     string         `json:"model"`
	Dims      int            `json:"dims"`
	Source    string         `json:"source"`
	LatestJob *reindexJobDTO `json:"latest_job,omitempty"`
}

type reindexJobDTO struct {
	ID                 string     `json:"id"`
	WorkspaceID        string     `json:"workspace_id"`
	ProfileID          *string    `json:"profile_id,omitempty"`
	Status             string     `json:"status"`
	Total              int        `json:"total"`
	Processed          int        `json:"processed"`
	Failed             int        `json:"failed"`
	Model              string     `json:"model"`
	ActivateOnComplete bool       `json:"activate_on_complete"`
	Error              string     `json:"error"`
	CreatedAt          time.Time  `json:"created_at"`
	FinishedAt         *time.Time `json:"finished_at"`
}

func toReindexJobDTO(job domain.ReindexJob) reindexJobDTO {
	return reindexJobDTO{
		ID: job.ID, WorkspaceID: job.WorkspaceID, ProfileID: job.ProfileID, Status: job.Status,
		Total: job.Total, Processed: job.Processed, Failed: job.Failed,
		Model: job.Model, ActivateOnComplete: job.ActivateOnComplete, Error: job.Error,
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
	response := embeddingStatusDTO{
		Indexed: status.Indexed, Pending: status.Pending,
		Failed: status.Failed, Model: status.Model, Dims: status.Dims, Source: status.Source,
	}
	latest, err := s.knowledge.Memory.LatestJob(r.Context(), workspace.ID)
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	if latest != nil {
		job := toReindexJobDTO(*latest)
		response.LatestJob = &job
	}
	writeData(w, http.StatusOK, response)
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
	published := true
	if req.Published != nil {
		published = *req.Published
	}
	entry, err := s.knowledge.Create(
		r.Context(), workspace.ID, membership.UserID,
		service.KnowledgeInput{Title: req.Title, Body: req.Body, Kind: req.Kind, Published: published},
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

func canEditKnowledge(membership domain.Membership, entry domain.KnowledgeEntry) bool {
	return membership.CanManage() || entry.CreatedBy != nil && *entry.CreatedBy == membership.UserID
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
	if !canEditKnowledge(membership, entry) {
		s.writeServiceError(w, r, apperr.Forbidden("forbidden", "只有创建者或工作区管理者可以修改这条知识。"))
		return
	}
	var req knowledgeRequest
	if err := decodeJSON(w, r, &req); err != nil {
		s.writeServiceError(w, r, apperr.BadRequest("invalid_json", "请发送合法的 JSON 对象。"))
		return
	}
	updated, err := s.knowledge.Update(
		r.Context(), workspace.ID, entry.ID,
		service.KnowledgeInput{Title: req.Title, Body: req.Body, Kind: req.Kind},
	)
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, toKnowledgeEntryDTO(updated))
}

func (s *Server) handlePublishKnowledge(w http.ResponseWriter, r *http.Request) {
	workspace, membership, ok := s.agentContext(w, r)
	if !ok {
		return
	}
	entry, err := s.knowledge.Get(r.Context(), workspace.ID, r.PathValue("id"))
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	if !canEditKnowledge(membership, entry) {
		s.writeServiceError(w, r, apperr.Forbidden("forbidden", "只有创建者或工作区管理者可以发布这条知识。"))
		return
	}
	published, err := s.knowledge.Publish(r.Context(), workspace.ID, entry.ID)
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, toKnowledgeEntryDTO(published))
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
	if !canEditKnowledge(membership, entry) {
		s.writeServiceError(w, r, apperr.Forbidden("forbidden", "只有创建者或工作区管理者可以归档这条知识。"))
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
			IssueID: req.IssueID, RunID: req.RunID, Title: req.Title, Body: req.Body, Kind: req.Kind,
		})
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusCreated, toKnowledgeEntryDTO(entry))
}

type knowledgeCitationDTO struct {
	RunID      string    `json:"run_id"`
	IssueID    string    `json:"issue_id"`
	IssueTitle string    `json:"issue_title"`
	Label      string    `json:"label"`
	Score      float64   `json:"score"`
	Cited      bool      `json:"cited"`
	CreatedAt  time.Time `json:"created_at"`
}

func (s *Server) handleKnowledgeCitations(w http.ResponseWriter, r *http.Request) {
	workspace, _, ok := s.agentContext(w, r)
	if !ok {
		return
	}
	citations, err := s.knowledge.EntryCitations(r.Context(), workspace.ID, r.PathValue("id"))
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	items := make([]knowledgeCitationDTO, 0, len(citations))
	for _, citation := range citations {
		items = append(items, knowledgeCitationDTO{
			RunID: citation.RunID, IssueID: citation.IssueID, IssueTitle: citation.IssueTitle,
			Label: citation.Label, Score: citation.Score, Cited: citation.Cited,
			CreatedAt: citation.CreatedAt,
		})
	}
	writeData(w, http.StatusOK, map[string]any{"citations": items})
}

func (s *Server) handleRunCitations(w http.ResponseWriter, r *http.Request) {
	workspace, _, ok := s.agentContext(w, r)
	if !ok {
		return
	}
	details, err := s.knowledge.CitationDetails(r.Context(), workspace.ID, r.PathValue("runID"))
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, toRunCitationsResponse(details))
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

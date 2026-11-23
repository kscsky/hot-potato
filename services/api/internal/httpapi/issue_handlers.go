package httpapi

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"hotpotato/api/internal/apperr"
	"hotpotato/api/internal/domain"
	"hotpotato/api/internal/service"
	"hotpotato/api/internal/store"
)

var uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

type issueDTO struct {
	ID                  string     `json:"id"`
	WorkspaceID         string     `json:"workspace_id"`
	Title               string     `json:"title"`
	Description         string     `json:"description"`
	Status              string     `json:"status"`
	CreatedBy           string     `json:"created_by"`
	SquadID             *string    `json:"squad_id,omitempty"`
	PlaybookID          *string    `json:"playbook_id,omitempty"`
	PlaybookVersion     int        `json:"playbook_version,omitempty"`
	SquadName           string     `json:"squad_name,omitempty"`
	PlaybookName        string     `json:"playbook_name,omitempty"`
	ProjectID           *string    `json:"project_id,omitempty"`
	ProjectName         string     `json:"project_name,omitempty"`
	RepositoryID        *string    `json:"repository_id,omitempty"`
	RepositoryBranch    string     `json:"repository_branch,omitempty"`
	RepositoryBaseline  string     `json:"repository_baseline,omitempty"`
	KnowledgeDisabled   bool       `json:"knowledge_disabled"`
	KnowledgeInjectedAt *time.Time `json:"knowledge_injected_at,omitempty"`
	CreatedAt           time.Time  `json:"created_at"`
	UpdatedAt           time.Time  `json:"updated_at"`
}

type handoffDTO struct {
	ID             string                   `json:"id"`
	TurnID         string                   `json:"turn_id"`
	AuthorKind     string                   `json:"author_kind"`
	AuthorID       string                   `json:"author_id"`
	Summary        string                   `json:"summary"`
	NextBrief      string                   `json:"next_brief"`
	OpenQuestions  []string                 `json:"open_questions"`
	Contract       *service.HandoffContract `json:"contract,omitempty"`
	AcceptedAt     *time.Time               `json:"accepted_at"`
	AcceptedBy     *string                  `json:"accepted_by"`
	CodeAcceptedAt *time.Time               `json:"code_accepted_at"`
	CodeAcceptedBy *string                  `json:"code_accepted_by"`
	ReturnedReason string                   `json:"returned_reason"`
	ReturnedAt     *time.Time               `json:"returned_at"`
	ReturnedBy     *string                  `json:"returned_by"`
	CreatedAt      time.Time                `json:"created_at"`
}

type turnDTO struct {
	ID            string      `json:"id"`
	Position      int         `json:"position"`
	Title         string      `json:"title"`
	Brief         string      `json:"brief"`
	HolderKind    string      `json:"holder_kind"`
	HolderID      string      `json:"holder_id"`
	HolderLabel   string      `json:"holder_label"`
	HolderColor   string      `json:"holder_color"`
	State         string      `json:"state"`
	WaitingReason *string     `json:"waiting_reason"`
	StartedAt     *time.Time  `json:"started_at"`
	CompletedAt   *time.Time  `json:"completed_at"`
	Handoff       *handoffDTO `json:"handoff"`
}

type activityDTO struct {
	ID         string         `json:"id"`
	ActorKind  string         `json:"actor_kind"`
	ActorLabel string         `json:"actor_label"`
	Verb       string         `json:"verb"`
	Payload    map[string]any `json:"payload"`
	CreatedAt  time.Time      `json:"created_at"`
}

type issueDetailDTO struct {
	Issue         issueDTO      `json:"issue"`
	Turns         []turnDTO     `json:"turns"`
	CurrentTurnID *string       `json:"current_turn_id"`
	LatestHandoff *handoffDTO   `json:"latest_handoff"`
	LatestRun     *runDTO       `json:"latest_run"`
	Activities    []activityDTO `json:"activities"`
}

type turnSummaryDTO struct {
	ID            string  `json:"id"`
	Position      int     `json:"position"`
	Title         string  `json:"title"`
	HolderKind    string  `json:"holder_kind"`
	HolderID      string  `json:"holder_id"`
	HolderLabel   string  `json:"holder_label"`
	HolderColor   string  `json:"holder_color"`
	State         string  `json:"state"`
	WaitingReason *string `json:"waiting_reason"`
}

type issueSummaryDTO struct {
	ID          string          `json:"id"`
	Title       string          `json:"title"`
	Status      string          `json:"status"`
	ProjectID   *string         `json:"project_id,omitempty"`
	ProjectName string          `json:"project_name,omitempty"`
	CreatedAt   time.Time       `json:"created_at"`
	UpdatedAt   time.Time       `json:"updated_at"`
	TurnCount   int             `json:"turn_count"`
	DoneCount   int             `json:"done_count"`
	CurrentTurn *turnSummaryDTO `json:"current_turn"`
}

type issueListResponse struct {
	Issues     []issueSummaryDTO `json:"issues"`
	NextCursor *string           `json:"next_cursor"`
}

type createTurnRequest struct {
	HolderKind string `json:"holder_kind"`
	HolderID   string `json:"holder_id"`
	Title      string `json:"title"`
	Brief      string `json:"brief"`
}

type createIssueRequest struct {
	Title        string              `json:"title"`
	Description  string              `json:"description"`
	ProjectID    string              `json:"project_id"`
	RepositoryID string              `json:"repository_id"`
	AutoStart    *bool               `json:"auto_start"`
	Turns        []createTurnRequest `json:"turns"`
}

type passRequest struct {
	Summary       string   `json:"summary"`
	NextBrief     string   `json:"next_brief"`
	OpenQuestions []string `json:"open_questions"`
}

type assignRequest struct {
	HolderKind string `json:"holder_kind"`
	HolderID   string `json:"holder_id"`
}

type promoteArtifactRequest struct {
	Path string `json:"path"`
}

type startTurnRequest struct {
	RuntimeID string `json:"runtime_id"`
}

type skipRequest struct {
	Reason string `json:"reason"`
}

type returnTurnRequest struct {
	Reason string `json:"reason"`
	Resume bool   `json:"resume"`
}

type retryTurnRequest struct {
	Resume bool   `json:"resume"`
	Note   string `json:"note"`
}

func (s *Server) handleReturnTurn(w http.ResponseWriter, r *http.Request) {
	workspace, actor, ok := s.issueCommandContext(w, r)
	if !ok {
		return
	}
	var req returnTurnRequest
	if err := decodeJSON(w, r, &req); err != nil {
		s.writeServiceError(w, r, apperr.BadRequest("invalid_json", "请发送合法的 JSON 对象。"))
		return
	}
	err := s.issues.ReturnTurn(
		r.Context(), workspace.ID, r.PathValue("id"), r.PathValue("turn"), actor,
		req.Reason, req.Resume,
	)
	if err == nil {
		s.clarifications.MaybeAutoPreflight(r.Context(), workspace.ID, r.PathValue("id"), actor)
	}
	s.respondWithIssueDetail(w, r, workspace.ID, err)
}

func (s *Server) handleRetryTurn(w http.ResponseWriter, r *http.Request) {
	workspace, actor, ok := s.issueCommandContext(w, r)
	if !ok {
		return
	}
	var req retryTurnRequest
	if err := decodeJSON(w, r, &req); err != nil {
		s.writeServiceError(w, r, apperr.BadRequest("invalid_json", "请发送合法的 JSON 对象。"))
		return
	}
	err := s.issues.RetryTurn(
		r.Context(), workspace.ID, r.PathValue("id"), r.PathValue("turn"), actor,
		req.Resume, req.Note,
	)
	s.respondWithIssueDetail(w, r, workspace.ID, err)
}

func (s *Server) issueActor(r *http.Request) (service.Actor, bool) {
	user, ok := userFrom(r.Context())
	if !ok {
		return service.Actor{}, false
	}
	membership, ok := membershipFrom(r.Context())
	if !ok {
		return service.Actor{}, false
	}
	return service.Actor{
		UserID:      user.ID,
		DisplayName: user.DisplayName,
		CanManage:   membership.CanManage(),
	}, true
}

func toIssueDTO(issue domain.Issue) issueDTO {
	return issueDTO{
		ID:                  issue.ID,
		WorkspaceID:         issue.WorkspaceID,
		Title:               issue.Title,
		Description:         issue.Description,
		Status:              issue.Status,
		CreatedBy:           issue.CreatedBy,
		SquadID:             issue.SquadID,
		PlaybookID:          issue.PlaybookID,
		PlaybookVersion:     issue.PlaybookVersion,
		SquadName:           issue.SquadName,
		PlaybookName:        issue.PlaybookName,
		ProjectID:           issue.ProjectID,
		ProjectName:         issue.ProjectName,
		RepositoryID:        issue.RepositoryID,
		RepositoryBranch:    issue.RepositoryBranch,
		RepositoryBaseline:  issue.RepositoryBaseline,
		KnowledgeDisabled:   issue.KnowledgeDisabled,
		KnowledgeInjectedAt: issue.KnowledgeInjectedAt,
		CreatedAt:           issue.CreatedAt,
		UpdatedAt:           issue.UpdatedAt,
	}
}

func toHandoffDTO(handoff domain.Handoff) handoffDTO {
	questions := handoff.OpenQuestions
	if questions == nil {
		questions = []string{}
	}
	var contract *service.HandoffContract
	if len(handoff.Contract) > 0 {
		var parsed service.HandoffContract
		if err := json.Unmarshal(handoff.Contract, &parsed); err == nil && !parsed.IsZero() {
			contract = &parsed
		}
	}
	if contract != nil {
		// 人工验收写入契约（DTO 层从审核列推导，存储列仍是事实源）：
		// 「提交」与「验收」分开，形成血缘。
		switch {
		case handoff.AcceptedAt != nil:
			review := &service.HandoffReview{
				Decision: "approved", DecidedAt: handoff.AcceptedAt,
			}
			if handoff.AcceptedBy != nil {
				review.Reviewer = *handoff.AcceptedBy
			}
			contract.Review = review
		case handoff.ReturnedAt != nil:
			review := &service.HandoffReview{
				Decision: "returned", DecidedAt: handoff.ReturnedAt,
				Note: handoff.ReturnedReason,
			}
			if handoff.ReturnedBy != nil {
				review.Reviewer = *handoff.ReturnedBy
			}
			contract.Review = review
		}
	}
	return handoffDTO{
		ID:             handoff.ID,
		TurnID:         handoff.TurnID,
		AuthorKind:     handoff.AuthorKind,
		AuthorID:       handoff.AuthorID,
		Summary:        handoff.Summary,
		NextBrief:      handoff.NextBrief,
		OpenQuestions:  questions,
		Contract:       contract,
		AcceptedAt:     handoff.AcceptedAt,
		AcceptedBy:     handoff.AcceptedBy,
		CodeAcceptedAt: handoff.CodeAcceptedAt,
		CodeAcceptedBy: handoff.CodeAcceptedBy,
		ReturnedReason: handoff.ReturnedReason,
		ReturnedAt:     handoff.ReturnedAt,
		ReturnedBy:     handoff.ReturnedBy,
		CreatedAt:      handoff.CreatedAt,
	}
}

func toTurnDTO(turn domain.Turn, handoff *domain.Handoff) turnDTO {
	var handoffView *handoffDTO
	if handoff != nil {
		view := toHandoffDTO(*handoff)
		handoffView = &view
	}
	return turnDTO{
		ID:            turn.ID,
		Position:      turn.Position,
		Title:         turn.Title,
		Brief:         turn.Brief,
		HolderKind:    turn.HolderKind,
		HolderID:      turn.HolderID,
		HolderLabel:   turn.HolderLabelSnapshot,
		HolderColor:   turn.HolderColorSnapshot,
		State:         turn.State,
		WaitingReason: turn.WaitingReason,
		StartedAt:     turn.StartedAt,
		CompletedAt:   turn.CompletedAt,
		Handoff:       handoffView,
	}
}

func toActivityDTO(activity domain.Activity) activityDTO {
	actorLabel, _ := activity.Payload["actor_label"].(string)
	payload := activity.Payload
	if payload == nil {
		payload = map[string]any{}
	}
	return activityDTO{
		ID:         activity.ID,
		ActorKind:  activity.ActorKind,
		ActorLabel: actorLabel,
		Verb:       activity.Verb,
		Payload:    payload,
		CreatedAt:  activity.CreatedAt,
	}
}

func toIssueDetailDTO(detail service.IssueDetail) issueDetailDTO {
	turns := make([]turnDTO, 0, len(detail.Turns))
	var currentTurnID *string
	for _, view := range detail.Turns {
		turns = append(turns, toTurnDTO(view.Turn, view.Handoff))
		switch view.Turn.State {
		case "ready", "running", "review", "waiting":
			id := view.Turn.ID
			currentTurnID = &id
		}
	}

	// 注入 hotpotato.handoff/2 信封：身份与血缘只认数据库列，parents 指向
	// 上一张已验收的交接，形成跨棒血缘链。
	type envelopeInfo struct {
		holder  string
		parents []string
	}
	envelopeByHandoff := map[string]envelopeInfo{}
	lastAccepted := ""
	for index := range turns {
		handoff := turns[index].Handoff
		if handoff == nil || handoff.Contract == nil {
			continue
		}
		parents := []string{}
		if lastAccepted != "" {
			parents = []string{lastAccepted}
		}
		holder := ""
		if index < len(detail.Turns) {
			holder = detail.Turns[index].Turn.HolderLabelSnapshot
		}
		handoff.Contract.HydrateEnvelope(
			handoff.ID, detail.Issue.ID, handoff.TurnID,
			service.HandoffParty{Kind: handoff.AuthorKind, ID: handoff.AuthorID, Name: holder},
			parents, handoff.CreatedAt,
		)
		envelopeByHandoff[handoff.ID] = envelopeInfo{holder: holder, parents: parents}
		if handoff.AcceptedAt != nil {
			lastAccepted = handoff.ID
		}
	}

	activities := make([]activityDTO, 0, len(detail.Activities))
	for _, activity := range detail.Activities {
		activities = append(activities, toActivityDTO(activity))
	}

	var latest *handoffDTO
	if detail.LatestHandoff != nil {
		view := toHandoffDTO(*detail.LatestHandoff)
		if view.Contract != nil {
			info := envelopeByHandoff[view.ID]
			view.Contract.HydrateEnvelope(
				view.ID, detail.Issue.ID, view.TurnID,
				service.HandoffParty{Kind: view.AuthorKind, ID: view.AuthorID, Name: info.holder},
				info.parents, view.CreatedAt,
			)
		}
		latest = &view
	}

	var latestRun *runDTO
	if detail.LatestRun != nil {
		view := toRunDTO(*detail.LatestRun)
		latestRun = &view
	}

	return issueDetailDTO{
		Issue:         toIssueDTO(detail.Issue),
		Turns:         turns,
		CurrentTurnID: currentTurnID,
		LatestHandoff: latest,
		LatestRun:     latestRun,
		Activities:    activities,
	}
}

func toIssueSummaryDTO(summary domain.IssueSummary) issueSummaryDTO {
	var current *turnSummaryDTO
	if summary.Current != nil {
		current = &turnSummaryDTO{
			ID:            summary.Current.ID,
			Position:      summary.Current.Position,
			Title:         summary.Current.Title,
			HolderKind:    summary.Current.HolderKind,
			HolderID:      summary.Current.HolderID,
			HolderLabel:   summary.Current.HolderLabel,
			HolderColor:   summary.Current.HolderColor,
			State:         summary.Current.State,
			WaitingReason: summary.Current.WaitingReason,
		}
	}
	return issueSummaryDTO{
		ID:          summary.ID,
		Title:       summary.Title,
		Status:      summary.Status,
		ProjectID:   summary.ProjectID,
		ProjectName: summary.ProjectName,
		CreatedAt:   summary.CreatedAt,
		UpdatedAt:   summary.UpdatedAt,
		TurnCount:   summary.TurnCount,
		DoneCount:   summary.DoneCount,
		CurrentTurn: current,
	}
}

func encodeIssueCursor(createdAt time.Time, id string) string {
	raw := createdAt.UTC().Format(time.RFC3339Nano) + "|" + id
	return base64.RawURLEncoding.EncodeToString([]byte(raw))
}

func decodeIssueCursor(raw string) (*store.IssueCursor, error) {
	decoded, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil {
		return nil, fmt.Errorf("invalid cursor encoding")
	}
	parts := strings.SplitN(string(decoded), "|", 2)
	if len(parts) != 2 {
		return nil, fmt.Errorf("invalid cursor shape")
	}
	createdAt, err := time.Parse(time.RFC3339Nano, parts[0])
	if err != nil {
		return nil, fmt.Errorf("invalid cursor timestamp")
	}
	if !uuidPattern.MatchString(parts[1]) {
		return nil, fmt.Errorf("invalid cursor id")
	}
	return &store.IssueCursor{CreatedAt: createdAt, ID: parts[1]}, nil
}

func (s *Server) handleCreateIssue(w http.ResponseWriter, r *http.Request) {
	workspace, ok := workspaceFrom(r.Context())
	if !ok {
		s.writeServiceError(w, r, apperr.WorkspaceNotFound())
		return
	}
	actor, ok := s.issueActor(r)
	if !ok {
		s.writeServiceError(w, r, unauthorizedError())
		return
	}

	var req createIssueRequest
	if err := decodeJSON(w, r, &req); err != nil {
		s.writeServiceError(w, r, apperr.BadRequest("invalid_json", "请发送合法的 JSON 对象。"))
		return
	}
	turns := make([]service.CreateTurnInput, 0, len(req.Turns))
	for _, turn := range req.Turns {
		turns = append(turns, service.CreateTurnInput{
			HolderKind: turn.HolderKind,
			HolderID:   turn.HolderID,
			Title:      turn.Title,
			Brief:      turn.Brief,
		})
	}

	autoStart := false
	if req.AutoStart != nil {
		autoStart = *req.AutoStart
	}
	issueID, err := s.issues.Create(r.Context(), workspace.ID, actor, service.CreateIssueInput{
		Title:        req.Title,
		Description:  req.Description,
		ProjectID:    req.ProjectID,
		RepositoryID: req.RepositoryID,
		AutoStart:    autoStart,
		Turns:        turns,
	})
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	s.clarifications.MaybeAutoPreflight(r.Context(), workspace.ID, issueID, actor)
	detail, err := s.issues.Get(r.Context(), workspace.ID, issueID)
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusCreated, toIssueDetailDTO(detail))
}

func (s *Server) handleListIssues(w http.ResponseWriter, r *http.Request) {
	workspace, ok := workspaceFrom(r.Context())
	if !ok {
		s.writeServiceError(w, r, apperr.WorkspaceNotFound())
		return
	}

	limit := 20
	if raw := r.URL.Query().Get("limit"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 1 || parsed > 50 {
			s.writeServiceError(w, r, apperr.BadRequest("invalid_limit", "limit 必须在 1 到 50 之间。"))
			return
		}
		limit = parsed
	}

	var before *store.IssueCursor
	if raw := r.URL.Query().Get("cursor"); raw != "" {
		cursor, err := decodeIssueCursor(raw)
		if err != nil {
			s.writeServiceError(w, r, apperr.BadRequest("invalid_cursor", "分页游标无效。"))
			return
		}
		before = cursor
	}

	issues, hasMore, err := s.issues.List(
		r.Context(), workspace.ID, r.URL.Query().Get("project_id"), limit, before,
	)
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}

	items := make([]issueSummaryDTO, 0, len(issues))
	for _, issue := range issues {
		items = append(items, toIssueSummaryDTO(issue))
	}
	response := issueListResponse{Issues: items}
	if hasMore && len(issues) > 0 {
		last := issues[len(issues)-1]
		cursor := encodeIssueCursor(last.CreatedAt, last.ID)
		response.NextCursor = &cursor
	}
	writeData(w, http.StatusOK, response)
}

func (s *Server) handleGetIssue(w http.ResponseWriter, r *http.Request) {
	workspace, ok := workspaceFrom(r.Context())
	if !ok {
		s.writeServiceError(w, r, apperr.WorkspaceNotFound())
		return
	}
	detail, err := s.issues.Get(r.Context(), workspace.ID, r.PathValue("id"))
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, toIssueDetailDTO(detail))
}

func (s *Server) handlePassTurn(w http.ResponseWriter, r *http.Request) {
	workspace, actor, ok := s.issueCommandContext(w, r)
	if !ok {
		return
	}
	var req passRequest
	if err := decodeJSON(w, r, &req); err != nil {
		s.writeServiceError(w, r, apperr.BadRequest("invalid_json", "请发送合法的 JSON 对象。"))
		return
	}
	err := s.issues.Pass(
		r.Context(), workspace.ID, r.PathValue("id"), r.PathValue("turn"), actor,
		service.PassInput{
			Summary:       req.Summary,
			NextBrief:     req.NextBrief,
			OpenQuestions: req.OpenQuestions,
		},
	)
	if err == nil {
		s.clarifications.MaybeAutoPreflight(r.Context(), workspace.ID, r.PathValue("id"), actor)
	}
	s.respondWithIssueDetail(w, r, workspace.ID, err)
}

func (s *Server) handleApproveTurn(w http.ResponseWriter, r *http.Request) {
	workspace, actor, ok := s.issueCommandContext(w, r)
	if !ok {
		return
	}
	err := s.issues.Approve(r.Context(), workspace.ID, r.PathValue("id"), r.PathValue("turn"), actor)
	if err == nil {
		s.clarifications.MaybeAutoPreflight(r.Context(), workspace.ID, r.PathValue("id"), actor)
	}
	s.respondWithIssueDetail(w, r, workspace.ID, err)
}

func (s *Server) handleAcceptCode(w http.ResponseWriter, r *http.Request) {
	workspace, actor, ok := s.issueCommandContext(w, r)
	if !ok {
		return
	}
	err := s.issues.AcceptCode(r.Context(), workspace.ID, r.PathValue("id"), r.PathValue("turn"), actor)
	s.respondWithIssueDetail(w, r, workspace.ID, err)
}

// handlePromoteArtifact 把过程文件人工提升为交付物（归类有误时的人工覆盖）。
func (s *Server) handlePromoteArtifact(w http.ResponseWriter, r *http.Request) {
	workspace, actor, ok := s.issueCommandContext(w, r)
	if !ok {
		return
	}
	var req promoteArtifactRequest
	if err := decodeJSON(w, r, &req); err != nil {
		s.writeServiceError(w, r, apperr.BadRequest("invalid_json", "请发送合法的 JSON 对象。"))
		return
	}
	err := s.issues.PromoteProcessFile(
		r.Context(), workspace.ID, r.PathValue("id"), r.PathValue("turn"), actor, req.Path,
	)
	s.respondWithIssueDetail(w, r, workspace.ID, err)
}

func (s *Server) handleAssignTurn(w http.ResponseWriter, r *http.Request) {
	workspace, actor, ok := s.issueCommandContext(w, r)
	if !ok {
		return
	}
	var req assignRequest
	if err := decodeJSON(w, r, &req); err != nil {
		s.writeServiceError(w, r, apperr.BadRequest("invalid_json", "请发送合法的 JSON 对象。"))
		return
	}
	err := s.issues.Assign(
		r.Context(), workspace.ID, r.PathValue("id"), r.PathValue("turn"), actor,
		service.AssignInput{HolderKind: req.HolderKind, HolderID: req.HolderID},
	)
	if err == nil {
		s.clarifications.MaybeAutoPreflight(r.Context(), workspace.ID, r.PathValue("id"), actor)
	}
	s.respondWithIssueDetail(w, r, workspace.ID, err)
}

func (s *Server) handleStartTurn(w http.ResponseWriter, r *http.Request) {
	workspace, actor, ok := s.issueCommandContext(w, r)
	if !ok {
		return
	}
	var req startTurnRequest
	if err := decodeJSON(w, r, &req); err != nil {
		s.writeServiceError(w, r, apperr.BadRequest("invalid_json", "请发送合法的 JSON 对象。"))
		return
	}
	err := s.issues.StartWithRuntime(
		r.Context(), workspace.ID, r.PathValue("id"), r.PathValue("turn"), req.RuntimeID, actor,
	)
	s.respondWithIssueDetail(w, r, workspace.ID, err)
}

func (s *Server) handleSkipTurn(w http.ResponseWriter, r *http.Request) {
	workspace, actor, ok := s.issueCommandContext(w, r)
	if !ok {
		return
	}
	var req skipRequest
	if err := decodeJSON(w, r, &req); err != nil {
		s.writeServiceError(w, r, apperr.BadRequest("invalid_json", "请发送合法的 JSON 对象。"))
		return
	}
	err := s.issues.Skip(r.Context(), workspace.ID, r.PathValue("id"), r.PathValue("turn"), actor, req.Reason)
	s.respondWithIssueDetail(w, r, workspace.ID, err)
}

func (s *Server) issueCommandContext(w http.ResponseWriter, r *http.Request) (domain.Workspace, service.Actor, bool) {
	workspace, ok := workspaceFrom(r.Context())
	if !ok {
		s.writeServiceError(w, r, apperr.WorkspaceNotFound())
		return domain.Workspace{}, service.Actor{}, false
	}
	actor, ok := s.issueActor(r)
	if !ok {
		s.writeServiceError(w, r, unauthorizedError())
		return domain.Workspace{}, service.Actor{}, false
	}
	return workspace, actor, true
}

func (s *Server) respondWithIssueDetail(w http.ResponseWriter, r *http.Request, workspaceID string, err error) {
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	detail, err := s.issues.Get(r.Context(), workspaceID, r.PathValue("id"))
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, toIssueDetailDTO(detail))
}

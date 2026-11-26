package httpapi

import (
	"net/http"

	"hotpotato/api/internal/apperr"
	"hotpotato/api/internal/service"
	"hotpotato/api/internal/store"
)

func toRunCitationsResponse(details service.RunCitationDetails) citationsResponse {
	items := make([]citationDTO, 0, len(details.Citations))
	for _, citation := range details.Citations {
		mention := details.Mentions[citation.EntryID]
		items = append(items, citationDTO{
			EntryID: citation.EntryID, ChunkID: citation.ChunkID,
			Label: citation.Label, Title: citation.Title, Score: citation.Score,
			SemanticScore: citation.SemanticScore, KeywordScore: citation.KeywordScore,
			RRFScore: citation.RRFScore, Cited: citation.Cited,
			EffectiveCited: citation.Cited || citation.ReviewState == "aligned",
			ReviewState:    citation.ReviewState, ReviewedBy: citation.ReviewedBy,
			ReviewedByName: citation.ReviewedByName, ReviewedAt: citation.ReviewedAt,
			MentionCount: mention.Count, MentionExcerpts: mention.Excerpts,
			NeedsReview: mention.Count > 0 && !citation.Cited && citation.ReviewState == "unreviewed",
			CreatedAt:   citation.CreatedAt,
		})
	}
	return citationsResponse{
		Citations: items, Retrieval: details.Retrieval,
		StructuredCitations: details.StructuredCitations,
	}
}

func (s *Server) handleReviewRunCitation(w http.ResponseWriter, r *http.Request) {
	workspace, membership, ok := s.agentContext(w, r)
	if !ok {
		return
	}
	run, err := s.store.RunByID(r.Context(), s.store.Pool, workspace.ID, r.PathValue("runID"))
	if err != nil {
		if store.IsNotFound(err) {
			s.writeServiceError(w, r, apperr.NotFound("run_not_found", "找不到这次运行"))
		} else {
			s.writeServiceError(w, r, apperr.Internal())
		}
		return
	}
	issue, err := s.store.IssueByID(r.Context(), s.store.Pool, workspace.ID, run.IssueID)
	if err != nil {
		s.writeServiceError(w, r, apperr.Cause(err))
		return
	}
	if issue.CreatedBy != membership.UserID && !membership.CanManage() {
		s.writeServiceError(w, r, apperr.Forbidden("forbidden", "只有任务创建者或工作区管理者可以核验引用。"))
		return
	}
	var req struct {
		Decision  string `json:"decision"`
		Confirmed bool   `json:"confirmed"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		s.writeServiceError(w, r, apperr.BadRequest("invalid_json", "请发送合法的 JSON 对象。"))
		return
	}
	details, err := s.knowledge.ReviewCitation(
		r.Context(), workspace.ID, run.ID, r.PathValue("entryID"), membership.UserID,
		req.Decision, req.Confirmed,
	)
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, toRunCitationsResponse(details))
}

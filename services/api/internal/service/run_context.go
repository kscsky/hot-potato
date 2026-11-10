package service

import (
	"context"
	"strings"
	"unicode/utf8"

	"hotpotato/api/internal/apperr"
	"hotpotato/api/internal/domain"
	"hotpotato/api/internal/store"
)

const (
	maxRunContextComments     = 10
	maxRunContextCommentRunes = 2000
	maxRunContextCommentTotal = 8000
)

type RunContextView struct {
	IssueID          string
	IssueTitle       string
	IssueDescription string
	TurnID           string
	TurnTitle        string
	TurnBrief        string
	TurnPosition     int
	PreviousSummary  string
	Comments         []domain.Comment
}

// ContextForRun gives a lease holder a late view of the issue: comments can
// arrive while a long run is executing, so they are read here rather than
// snapshotted into the claim payload.
func (e *Execution) ContextForRun(
	ctx context.Context, runtime domain.Runtime, runID, leaseID string,
) (RunContextView, error) {
	run, err := e.Store.RunByID(ctx, e.Store.Pool, runtime.WorkspaceID, runID)
	if err != nil {
		if store.IsNotFound(err) {
			return RunContextView{}, runNotFound()
		}
		return RunContextView{}, apperr.Cause(err)
	}
	if run.RuntimeID == nil || *run.RuntimeID != runtime.ID {
		return RunContextView{}, runNotFound()
	}
	if err := e.checkLease(run, leaseID); err != nil {
		return RunContextView{}, err
	}

	issue, err := e.Store.IssueByID(ctx, e.Store.Pool, runtime.WorkspaceID, run.IssueID)
	if err != nil {
		return RunContextView{}, apperr.Cause(err)
	}
	turns, err := e.Store.TurnsForIssue(ctx, e.Store.Pool, run.IssueID)
	if err != nil {
		return RunContextView{}, apperr.Cause(err)
	}
	var turn domain.Turn
	found := false
	for _, candidate := range turns {
		if candidate.ID == run.TurnID {
			turn = candidate
			found = true
			break
		}
	}
	if !found {
		return RunContextView{}, runNotFound()
	}

	previous, err := e.Store.LatestAcceptedHandoffBeforePosition(
		ctx, e.Store.Pool, run.IssueID, turn.Position,
	)
	if err != nil {
		return RunContextView{}, apperr.Cause(err)
	}
	view := RunContextView{
		IssueID: issue.ID, IssueTitle: issue.Title, IssueDescription: issue.Description,
		TurnID: turn.ID, TurnTitle: turn.Title, TurnBrief: turn.Brief,
		TurnPosition: turn.Position,
	}
	if previous != nil {
		view.PreviousSummary = previous.Summary
	}

	comments, err := e.Store.ListComments(
		ctx, e.Store.Pool, run.IssueID, nil, maxRunContextComments,
	)
	if err != nil {
		return RunContextView{}, apperr.Cause(err)
	}
	view.Comments = trimContextComments(comments)
	return view, nil
}

func trimContextComments(comments []domain.Comment) []domain.Comment {
	total := 0
	kept := make([]domain.Comment, 0, len(comments))
	for _, comment := range comments {
		body := truncateContextRunes(strings.TrimSpace(comment.Body), maxRunContextCommentRunes)
		if body == "" {
			continue
		}
		size := utf8.RuneCountInString(body)
		if total+size > maxRunContextCommentTotal {
			break
		}
		comment.Body = body
		kept = append(kept, comment)
		total += size
	}
	for left, right := 0, len(kept)-1; left < right; left, right = left+1, right-1 {
		kept[left], kept[right] = kept[right], kept[left]
	}
	return kept
}

func truncateContextRunes(value string, limit int) string {
	runes := []rune(value)
	if len(runes) <= limit {
		return value
	}
	return string(runes[:limit]) + "…"
}

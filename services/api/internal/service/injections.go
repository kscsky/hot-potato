package service

import (
	"context"

	"hotpotato/api/internal/apperr"
	"hotpotato/api/internal/domain"
	"hotpotato/api/internal/store"
)

// Injections is the single entry point for creating a run and attaching the
// team memory and skills that the executor must see.
type Injections struct {
	Store     *store.Store
	Knowledge *Knowledge
}

func NewInjections(st *store.Store) *Injections {
	return &Injections{Store: st, Knowledge: NewKnowledge(st)}
}

func (i *Injections) EnqueueRun(
	ctx context.Context,
	db store.DB,
	workspaceID, issueID, turnID, agentID string,
	runtimeID *string,
	attempt, maxAttempts int,
) error {
	return i.EnqueueRunWithRetry(
		ctx, db, workspaceID, issueID, turnID, agentID, runtimeID,
		attempt, maxAttempts, store.RunRetry{},
	)
}

func (i *Injections) EnqueueRunWithRetry(
	ctx context.Context,
	db store.DB,
	workspaceID, issueID, turnID, agentID string,
	runtimeID *string,
	attempt, maxAttempts int,
	retry store.RunRetry,
) error {
	issue, err := i.Store.IssueByID(ctx, db, workspaceID, issueID)
	if err != nil {
		return apperr.Cause(err)
	}
	turn, err := i.Store.TurnByIDForUpdateLoose(ctx, db, turnID)
	if err != nil {
		return apperr.Cause(err)
	}
	var previous *domain.Handoff
	handoff, err := i.Store.LatestAcceptedHandoffBeforePosition(ctx, db, issueID, turn.Position)
	if err != nil {
		return apperr.Cause(err)
	}
	previous = handoff

	skills, err := i.Store.AgentSkills(ctx, db, workspaceID, agentID)
	if err != nil {
		return apperr.Cause(err)
	}
	skillsNote, skillsSize := SkillsNote(skills, knowledgeBudget)
	note, citations, retrieval := i.Knowledge.RetrieveForRun(
		ctx, issue, turn, previous, knowledgeBudget-skillsSize,
	)
	runID, err := i.Store.CreateInjectedRun(
		ctx, db, workspaceID, issueID, turnID, agentID, runtimeID,
		attempt, maxAttempts, note, skillsNote, retry,
	)
	if err != nil {
		return apperr.Cause(err)
	}
	if err := i.Store.SetRunKnowledgeRetrieval(ctx, db, runID, retrieval); err != nil {
		return apperr.Cause(err)
	}
	if len(citations) > 0 {
		if err := i.Store.InsertRunCitations(ctx, db, runID, citations); err != nil {
			return apperr.Cause(err)
		}
	}
	if note != "" {
		if err := i.Store.SetIssueKnowledgeInjected(ctx, db, issueID); err != nil {
			return apperr.Cause(err)
		}
	}
	return nil
}

// CompleteCitations marks the labels the executor says it used and returns the
// labels that did not exist. Unknown labels are ignored by callers.
func (i *Injections) CompleteCitations(
	ctx context.Context, db store.DB, runID string, labels []string,
) ([]string, error) {
	found, err := i.Store.MarkRunCitationsCited(ctx, db, runID, labels)
	if err != nil {
		return nil, apperr.Cause(err)
	}
	known := map[string]bool{}
	for _, label := range found {
		known[label] = true
	}
	unknown := []string{}
	for _, label := range labels {
		if !known[label] {
			unknown = append(unknown, label)
		}
	}
	return unknown, nil
}
